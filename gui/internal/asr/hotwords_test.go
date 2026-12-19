package asr

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOnlineHotwordPayloadsAcrossProviders(t *testing.T) {
	hotwords := []string{"伊言", "Go Voice", "Claude"}

	// 1. Doubao binary full-client frame embeds corpus.context hotwords JSON.
	frame := doubaoRequest(hotwords...)
	if len(frame) < 8 {
		t.Fatalf("short doubao frame: %d", len(frame))
	}
	n := binary.BigEndian.Uint32(frame[4:8])
	var doubaoPayload struct {
		Request struct {
			Corpus struct {
				Context string `json:"context"`
			} `json:"corpus"`
		} `json:"request"`
	}
	if err := json.Unmarshal(frame[8:8+n], &doubaoPayload); err != nil {
		t.Fatal(err)
	}
	for _, w := range hotwords {
		if !strings.Contains(doubaoPayload.Request.Corpus.Context, `"word":"`+w+`"`) {
			t.Errorf("doubao hotwords missing %s in %s", w, doubaoPayload.Request.Corpus.Context)
		}
	}
	// Empty hotwords send no corpus key.
	emptyFrame := doubaoRequest()
	en := binary.BigEndian.Uint32(emptyFrame[4:8])
	if strings.Contains(string(emptyFrame[8:8+en]), "corpus") {
		t.Fatalf("unexpected corpus when hotwords disabled: %s", emptyFrame[8:8+en])
	}

	// 2. Omni Realtime session.update embeds input_audio_transcription.corpus.text.
	omniBytes := omniUpdate(hotwords...)
	if !strings.Contains(string(omniBytes), `"text":"伊言 Go Voice Claude"`) {
		t.Fatalf("omni hotwords missing: %s", omniBytes)
	}
	if strings.Contains(string(omniUpdate()), `"corpus"`) {
		t.Fatal("unexpected omni corpus when hotwords disabled")
	}

	// 3. Qwen3-ASR-Flash prepends system context message when hotwords provided.
	var flashBody string
	flashSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		flashBody = string(b)
		_, _ = w.Write([]byte(`{"output":{"choices":[{"message":{"content":[{"text":"伊言测试"}]}}]}}`))
	}))
	defer flashSrv.Close()
	prevFlash := flashEndpoint
	flashEndpoint = flashSrv.URL
	defer func() { flashEndpoint = prevFlash }()

	got, err := flash(context.Background(), modelFlash, "k", []byte("mp3"), hotwords)
	if err != nil || got != "伊言测试" || !strings.Contains(flashBody, `"role":"system"`) || !strings.Contains(flashBody, "伊言, Go Voice, Claude") {
		t.Fatalf("flash hotwords failed: got=%q err=%v body=%s", got, err, flashBody)
	}

	// 4. OpenAI-compatible transcription writes multipart "prompt" field.
	var openAIPrompt string
	oaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		openAIPrompt = r.FormValue("prompt")
		_, _ = w.Write([]byte(`{"text":"Go Voice"}`))
	}))
	defer oaSrv.Close()
	got, err = transcribeOpenAI(context.Background(), Config{Engine: EngineOpenAI, Endpoint: oaSrv.URL, Model: "whisper-1"}, "k", []byte("mp3"), hotwords)
	if err != nil || got != "Go Voice" || openAIPrompt != "伊言, Go Voice, Claude" {
		t.Fatalf("openai hotwords failed: got=%q err=%v prompt=%q", got, err, openAIPrompt)
	}
}
