package asr

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// openAITranscriptionURL resolves an OpenAI-compatible base or full endpoint
// to its /audio/transcriptions URL.
func openAITranscriptionURL(endpoint string) string {
	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if strings.HasSuffix(base, "/audio/transcriptions") {
		return base
	}
	u, err := url.Parse(base)
	if err == nil && (u.Path == "" || u.Path == "/") {
		return base + "/v1/audio/transcriptions"
	}
	return base + "/audio/transcriptions"
}

// transcribeOpenAI sends encoded 16 kHz mono MP3 audio to an OpenAI-compatible
// /audio/transcriptions endpoint.
func transcribeOpenAI(ctx context.Context, c Config, key string, mp3Audio []byte, hotwords ...[]string) (string, error) {
	var body bytes.Buffer
	body.Grow(len(mp3Audio) + 512)
	w := multipart.NewWriter(&body)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="audio.mp3"`)
	h.Set("Content-Type", "audio/mpeg")
	part, err := w.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(mp3Audio); err != nil {
		return "", err
	}
	if err := w.WriteField("model", c.Model); err != nil {
		return "", err
	}
	if err := w.WriteField("response_format", "json"); err != nil {
		return "", err
	}
	if len(hotwords) > 0 {
		if hw := sanitizeHotwords(hotwords[0]); len(hw) > 0 {
			if err := w.WriteField("prompt", strings.Join(hw, ", ")); err != nil {
				return "", err
			}
		}
	}
	if err := w.Close(); err != nil {
		return "", err
	}

	target := openAITranscriptionURL(c.ServerURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	defer resp.Body.Close()
	noteWarm(target)
	if resp.StatusCode != http.StatusOK {
		return "", &StatusError{Code: resp.StatusCode, Reason: errorCode(io.LimitReader(resp.Body, 4096))}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage))
	if err != nil {
		return "", err
	}
	return openAIText(b)
}

// openAIRealtimeURL resolves an OpenAI-compatible HTTPS endpoint to its
// WebSocket /realtime URL with the model query parameter.
func openAIRealtimeURL(endpoint, model string) string {
	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if strings.HasPrefix(base, "https://") {
		base = "wss://" + strings.TrimPrefix(base, "https://")
	} else if strings.HasPrefix(base, "http://") {
		base = "ws://" + strings.TrimPrefix(base, "http://")
	}
	switch {
	case strings.HasSuffix(base, "/audio/transcriptions"):
		base = strings.TrimSuffix(base, "/audio/transcriptions") + "/realtime"
	case strings.HasSuffix(base, "/realtime"):
		// already resolved
	default:
		u, err := url.Parse(base)
		if err == nil && (u.Path == "" || u.Path == "/") {
			base += "/v1/realtime"
		} else {
			base += "/realtime"
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	if strings.TrimSpace(model) != "" {
		q := u.Query()
		q.Set("model", strings.TrimSpace(model))
		u.RawQuery = q.Encode()
	}
	return u.String()
}

type openAIStreamEvent struct {
	Type  string  `json:"type"`
	Text  *string `json:"text"`
	Stash string  `json:"stash"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func openAIUpdate(model string, hotwords ...string) []byte {
	trans := map[string]any{"model": model}
	if words := sanitizeHotwords(hotwords); len(words) > 0 {
		trans["prompt"] = strings.Join(words, ", ")
	}
	b, _ := json.Marshal(map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"model":                     model,
			"input_audio_format":        "pcm16",
			"input_audio_transcription": trans,
		},
	})
	return b
}

func joinOpenAISegments(a, b string) string {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	last := a[len(a)-1]
	first := b[0]
	isASCIIAlnum := func(c byte) bool {
		return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	if isASCIIAlnum(last) && isASCIIAlnum(first) {
		return a + " " + b
	}
	return a + b
}

// recognizeOpenAIStream streams 16 kHz mono PCM binary frames to an
// OpenAI-compatible realtime gateway (/v1/realtime) and receives partial and
// completed transcripts.
func (s *Session) recognizeOpenAIStream(key string, start *time.Timer) (string, error) {
	c := s.opts.Config
	ws, err := dial(s.ctx, openAIRealtimeURL(c.ServerURL(), c.Model), bearer(key))
	if err != nil {
		return "", err
	}
	go func() { <-s.ctx.Done(); ws.Close() }()

	created, ready := false, false
	var submitted atomic.Bool
	lastPartial := ""

	for {
		op, b, err := ws.ReadMessage()
		if err != nil {
			if s.ctx.Err() != nil {
				return "", s.ctx.Err()
			}
			return "", err
		}
		if op != opText {
			continue
		}
		var e openAIStreamEvent
		if json.Unmarshal(b, &e) != nil || e.Type == "" {
			return "", ErrProtocol
		}
		switch e.Type {
		case "session.created":
			if created {
				return "", ErrProtocol
			}
			created = true
			if err := ws.WriteText(openAIUpdate(c.Model, s.opts.Hotwords...)); err != nil {
				return "", err
			}
		case "session.updated":
			if !created || ready {
				return "", ErrProtocol
			}
			if !start.Stop() {
				return "", context.DeadlineExceeded
			}
			ready = true
			go s.sendOpenAIStream(ws, &submitted)
			s.emit(Event{Type: "ready"})
		case "transcription.partial":
			if !ready || (e.Text == nil && e.Stash == "") {
				return "", ErrProtocol
			}
			base := ""
			if e.Text != nil {
				base = *e.Text
			}
			combined := strings.TrimSpace(tags.ReplaceAllString(joinOpenAISegments(base, e.Stash), ""))
			if len(combined) > maxMessage {
				return "", ErrProtocol
			}
			if combined != lastPartial {
				lastPartial = combined
				s.emit(Event{Type: "partial", Text: combined})
			}
		case "transcription.completed":
			if !ready || !submitted.Load() || e.Text == nil {
				return "", ErrProtocol
			}
			return strings.TrimSpace(tags.ReplaceAllString(*e.Text, "")), nil
		case "error":
			return "", &TaskError{Code: e.Error.Code, Message: e.Error.Message}
		}
	}
}

// sendOpenAIStream sends raw 16 kHz PCM binary frames, then commits the turn.
func (s *Session) sendOpenAIStream(ws *conn, submitted *atomic.Bool) {
	sent := 0
	for {
		select {
		case <-s.ctx.Done():
			return
		case b := <-s.out:
			if len(b) != 0 {
				if err := ws.WriteBinary(b); err != nil {
					s.fail(err)
					return
				}
				sent += len(b)
				continue
			}
			if sent < chunk {
				if err := ws.WriteBinary(make([]byte, chunk-sent)); err != nil {
					s.fail(err)
					return
				}
			}
			finalTimer := time.AfterFunc(20*time.Second, func() { s.fail(context.DeadlineExceeded) })
			go func() { <-s.ctx.Done(); finalTimer.Stop() }()
			submitted.Store(true)
			if err := ws.WriteText([]byte(`{"type":"input_audio_buffer.commit"}`)); err != nil {
				s.fail(err)
			}
			return
		}
	}
}

// openAIText extracts the transcript from an OpenAI transcription JSON reply.
func openAIText(b []byte) (string, error) {
	var r struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(b, &r) != nil || r.Text == nil {
		return "", ErrProtocol
	}
	return strings.TrimSpace(tags.ReplaceAllString(*r.Text, "")), nil
}
