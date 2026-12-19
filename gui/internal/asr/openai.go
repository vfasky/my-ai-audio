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
