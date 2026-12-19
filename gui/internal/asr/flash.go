package asr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The whole-recording model: the session encodes incoming PCM incrementally
// into 48 kbps MP3 frames and, once recording ends, sends the MP3 in one
// HTTP request.

// maxWhole bounds the kept audio: ten seconds past WholeMaxDuration, at
// which the coordinator ends the recording.
const maxWhole = int((WholeMaxDuration+10*time.Second)/time.Second) * 32000

// wholeTimeout bounds the request, under the coordinator's 60-second
// processing timeout so that its reason ends the session.
const wholeTimeout = 45 * time.Second

// recognizeWhole is ready at once, encodes PCM into MP3 as it arrives until
// Finish, then recognizes all of it.
func (s *Session) recognizeWhole(key string) (string, error) {
	s.emit(Event{Type: "ready"})
	enc := newMP3Encoder()
	totalPCM := 0
	for {
		select {
		case <-s.ctx.Done():
			return "", s.ctx.Err()
		case b := <-s.out:
			if len(b) == 0 {
				audio := enc.Close()
				ctx, cancel := context.WithTimeout(s.ctx, wholeTimeout)
				defer cancel()
				if s.opts.Config.Engine == EngineOpenAI {
					return transcribeOpenAI(ctx, s.opts.Config, key, audio, s.opts.Hotwords)
				}
				return flash(ctx, s.opts.Config.Model, key, audio, s.opts.Hotwords)
			}
			if totalPCM+len(b) > maxWhole {
				return "", errors.New("asr: recording too long")
			}
			totalPCM += len(b)
			enc.WritePCM(b)
		}
	}
}

func flash(ctx context.Context, model, key string, mp3Audio []byte, hotwords ...[]string) (string, error) {
	var hw []string
	if len(hotwords) > 0 {
		hw = sanitizeHotwords(hotwords[0])
	}
	messages := make([]any, 0, 2)
	if len(hw) > 0 {
		messages = append(messages, map[string]any{
			"role":    "system",
			"content": []any{map[string]any{"text": strings.Join(hw, ", ")}},
		})
	}
	messages = append(messages, map[string]any{
		"role":    "user",
		"content": []any{map[string]any{"audio": "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(mp3Audio)}},
	})
	body, _ := json.Marshal(map[string]any{
		"model": model,
		"input": map[string]any{"messages": messages},
		"parameters": map[string]any{
			"result_format": "message",
			"asr_options":   map[string]any{"enable_lid": true, "enable_itn": false},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, flashEndpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	defer resp.Body.Close()
	noteWarm(flashEndpoint)
	if resp.StatusCode != http.StatusOK {
		return "", &StatusError{Code: resp.StatusCode, Reason: errorCode(io.LimitReader(resp.Body, 4096))}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage))
	if err != nil {
		return "", err
	}
	return flashText(b)
}

// tags are the markers, such as <|zh|>, the model may write into its text.
var tags = regexp.MustCompile(`<\|[^|]*\|>`)

// flashText is the transcript of a reply; empty when nothing was heard.
func flashText(b []byte) (string, error) {
	var r struct {
		Output struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
	}
	if json.Unmarshal(b, &r) != nil || len(r.Output.Choices) == 0 {
		return "", ErrProtocol
	}
	var text strings.Builder
	for _, c := range r.Output.Choices[0].Message.Content {
		text.WriteString(c.Text)
	}
	return strings.TrimSpace(tags.ReplaceAllString(text.String(), "")), nil
}
