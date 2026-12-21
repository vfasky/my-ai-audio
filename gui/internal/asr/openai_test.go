package asr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func serveOpenAI(t *testing.T, h http.HandlerFunc) Config {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	old := transport
	transport = srv.Client().Transport
	t.Cleanup(func() { transport = old })
	return Config{Engine: EngineOpenAI, Model: "qwen3-asr-1.7b", Endpoint: srv.URL + "/v1"}
}

func TestOpenAITranscribe(t *testing.T) {
	var gotPath, gotAuth, gotModel, gotFormat, gotContentType string
	var gotMP3 []byte
	c := serveOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotModel = r.FormValue("model")
		gotFormat = r.FormValue("response_format")
		f, hdr, err := r.FormFile("file")
		if err != nil {
			t.Errorf("form file: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer f.Close()
		if hdr.Filename != "audio.mp3" {
			t.Errorf("filename = %q", hdr.Filename)
		}
		gotContentType = hdr.Header.Get("Content-Type")
		gotMP3, _ = io.ReadAll(f)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"<|zh|> 你好，世界。"}`))
	})

	// 1 second of 16 kHz mono 16-bit PCM (32,000 bytes).
	pcm := bytes.Repeat([]byte{0x12, 0x34}, 16000)
	var got []Event
	ready := make(chan struct{}, 1)
	done := make(chan struct{}, 1)
	s := Start(context.Background(), Options{
		Config: c,
		Key:    func(context.Context) (string, error) { return "test-key", nil },
		OnEvent: func(e Event) {
			got = append(got, e)
			if e.Type == "ready" {
				ready <- struct{}{}
			}
			if e.Type == "final" || e.Type == "error" {
				done <- struct{}{}
			}
		},
	})
	defer s.Close()
	<-ready
	s.PCM(pcm)
	s.Finish()
	<-done
	if len(got) != 2 || got[0].Type != "ready" || got[1].Type != "final" || got[1].Text != "你好，世界。" {
		t.Fatalf("events = %+v", got)
	}
	if gotPath != "/v1/audio/transcriptions" || gotAuth != "Bearer test-key" || gotModel != "qwen3-asr-1.7b" || gotFormat != "json" || gotContentType != "audio/mpeg" {
		t.Fatalf("req: path=%q auth=%q model=%q format=%q ct=%q", gotPath, gotAuth, gotModel, gotFormat, gotContentType)
	}
	// MPEG-2 Layer III 48 kbps 16 kHz mono, no CRC, no padding: 0xFF 0xF3 0x68.
	if len(gotMP3) < 432 || gotMP3[0] != 0xFF || gotMP3[1] != 0xF3 || gotMP3[2] != 0x68 ||
		gotMP3[216] != 0xFF || gotMP3[217] != 0xF3 || gotMP3[218] != 0x68 {
		t.Fatalf("unexpected mp3 header: len=%d frame0=%x frame1=%x", len(gotMP3), gotMP3[:min(4, len(gotMP3))], gotMP3[min(216, len(gotMP3)):min(220, len(gotMP3))])
	}
	if len(gotMP3) >= len(pcm)/4 {
		t.Fatalf("mp3 not compressed as expected: mp3=%d pcm=%d", len(gotMP3), len(pcm))
	}
}

func TestEncodeMP3(t *testing.T) {
	// Empty PCM produces one valid silent frame (216 bytes, no padding bit).
	empty, err := encodeMP3(nil)
	if err != nil {
		t.Fatalf("encodeMP3(nil): %v", err)
	}
	if len(empty) != 216 || empty[0] != 0xFF || empty[1] != 0xF3 || empty[2] != 0x68 {
		t.Fatalf("empty mp3: len=%d prefix=%x", len(empty), empty[:min(4, len(empty))])
	}

	// Non-frame-aligned 5 seconds of PCM (160,000 bytes) compresses by >5x.
	pcm := make([]byte, 5*32000+100)
	out, err := encodeMP3(pcm)
	if err != nil {
		t.Fatalf("encodeMP3(5s): %v", err)
	}
	if len(out) == 0 || out[0] != 0xFF || out[1] != 0xF3 || out[2] != 0x68 || len(out) >= len(pcm)/5 {
		t.Fatalf("5s mp3: len=%d pcm=%d", len(out), len(pcm))
	}
}

func TestOpenAIURLResolution(t *testing.T) {
	cases := [][2]string{
		{"https://nvssh.catke.com", "https://nvssh.catke.com/v1/audio/transcriptions"},
		{"https://nvssh.catke.com/", "https://nvssh.catke.com/v1/audio/transcriptions"},
		{"https://nvssh.catke.com/v1", "https://nvssh.catke.com/v1/audio/transcriptions"},
		{"https://nvssh.catke.com/v1/", "https://nvssh.catke.com/v1/audio/transcriptions"},
		{"https://nvssh.catke.com/v1/audio/transcriptions", "https://nvssh.catke.com/v1/audio/transcriptions"},
		{"https://example.com/proxy/v1", "https://example.com/proxy/v1/audio/transcriptions"},
	}
	for _, tc := range cases {
		if got := openAITranscriptionURL(tc[0]); got != tc[1] {
			t.Errorf("openAITranscriptionURL(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}
}

func TestOpenAIErrorsAndTestCall(t *testing.T) {
	t.Run("unauthorized", func(t *testing.T) {
		c := serveOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"invalid_api_key"}}`))
		})
		_, err := Test(context.Background(), c, "bad-key")
		var status *StatusError
		if !errors.As(err, &status) || status.Code != http.StatusUnauthorized {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(Message(err), "401") {
			t.Fatalf("message = %q", Message(err))
		}
	})

	t.Run("protocol error", func(t *testing.T) {
		c := serveOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"ok":true}`))
		})
		_, err := Test(context.Background(), c, "test-key")
		if !errors.Is(err, ErrProtocol) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("test success with root endpoint", func(t *testing.T) {
		var gotPath string
		c := serveOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			_, _ = w.Write([]byte(`{"text":""}`))
		})
		c.Endpoint = strings.TrimSuffix(c.Endpoint, "/v1")
		res, err := Test(context.Background(), c, "test-key")
		if err != nil || res.Elapsed <= 0 || gotPath != "/v1/audio/transcriptions" {
			t.Fatalf("res=%+v err=%v path=%q", res, err, gotPath)
		}
	})
}

func TestOpenAIConfigValidation(t *testing.T) {
	valid := Normalize(Config{Engine: EngineOpenAI, Endpoint: " https://nvssh.catke.com/v1/ ", Model: " qwen3-asr-1.7b "})
	if valid.Endpoint != "https://nvssh.catke.com/v1" || valid.Model != "qwen3-asr-1.7b" {
		t.Fatalf("normalized = %+v", valid)
	}
	if !valid.Online() || valid.Streaming() || valid.MaxDuration() != WholeMaxDuration || valid.Host() != "nvssh.catke.com" {
		t.Fatalf("props: online=%v streaming=%v max=%v host=%q", valid.Online(), valid.Streaming(), valid.MaxDuration(), valid.Host())
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid.Validate() = %v", err)
	}
	if KeyAccount(valid) != "asr:openai:https://nvssh.catke.com/v1" {
		t.Fatalf("account = %q", KeyAccount(valid))
	}
	if ChoiceOf(valid).Config != valid || ChoiceOf(valid).Label != "OpenAI 兼容接口（非流式）" {
		t.Fatalf("choice = %+v", ChoiceOf(valid))
	}

	streamCfg := Normalize(Config{Engine: EngineOpenAI, Endpoint: " https://nvssh.catke.com/v1/ ", Model: " qwen3-asr-1.7b ", Stream: true})
	if !streamCfg.Online() || !streamCfg.Streaming() || streamCfg.MaxDuration() != 0 || KeyAccount(streamCfg) != KeyAccount(valid) {
		t.Fatalf("stream props: online=%v streaming=%v max=%v account=%q", streamCfg.Online(), streamCfg.Streaming(), streamCfg.MaxDuration(), KeyAccount(streamCfg))
	}
	if err := streamCfg.Validate(); err != nil {
		t.Fatalf("streamCfg.Validate() = %v", err)
	}
	if ChoiceOf(streamCfg).Config != streamCfg || ChoiceOf(streamCfg).Label != "OpenAI 兼容接口（流式）" {
		t.Fatalf("stream choice = %+v", ChoiceOf(streamCfg))
	}
	// Non-OpenAI engines must clear Stream on Normalize.
	if Normalize(Config{Engine: EngineLocal, Stream: true}).Stream {
		t.Fatal("non-OpenAI config kept Stream=true")
	}

	for _, bad := range []string{
		"",
		"http://nvssh.catke.com/v1",
		"wss://nvssh.catke.com/v1",
		"https://user:pass@nvssh.catke.com/v1",
		"https://nvssh.catke.com/v1?k=1",
		"https://nvssh.catke.com/v1#frag",
		"https:///missing-host",
	} {
		c := Normalize(Config{Engine: EngineOpenAI, Endpoint: bad, Model: "qwen3-asr-1.7b"})
		if err := c.Validate(); !errors.Is(err, ErrHTTPEndpoint) {
			t.Errorf("endpoint %q: err = %v, want ErrHTTPEndpoint", bad, err)
		}
	}

	for _, badModel := range []string{"", "bad model", "a/b", "a?b", "a#b"} {
		c := Normalize(Config{Engine: EngineOpenAI, Endpoint: "https://nvssh.catke.com/v1", Model: badModel})
		if err := c.Validate(); !errors.Is(err, ErrConfig) {
			t.Errorf("model %q: err = %v, want ErrConfig", badModel, err)
		}
	}
}

func TestMP3EncoderStreamingMatchesBatch(t *testing.T) {
	// Non-frame-aligned PCM with varying amplitude across multiple frames.
	pcm := make([]byte, 32000+777)
	for i := range pcm {
		pcm[i] = byte((i*37 + 13) & 0xFF)
	}
	want, err := encodeMP3(pcm)
	if err != nil {
		t.Fatalf("encodeMP3: %v", err)
	}
	// Feed in irregular chunks including odd byte lengths and >1 frame chunks.
	splits := []int{1, 13, 640, 1151, 3200, 17, 5000}
	enc := newMP3Encoder()
	pos := 0
	for i := 0; pos < len(pcm); i++ {
		step := splits[i%len(splits)]
		if pos+step > len(pcm) {
			step = len(pcm) - pos
		}
		enc.WritePCM(pcm[pos : pos+step])
		pos += step
	}
	got := enc.Close()
	if !bytes.Equal(got, want) {
		t.Fatalf("streaming mp3 differs from batch: got %d bytes, want %d bytes", len(got), len(want))
	}
}

func TestWarmupReusesConnectionAndRespectsCooldown(t *testing.T) {
	resetWarmup()
	t.Cleanup(resetWarmup)

	var headCount, postCount, newConns atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			if r.Header.Get("Authorization") != "" {
				t.Errorf("warmup leaked Authorization header")
			}
			headCount.Add(1)
			w.WriteHeader(http.StatusMethodNotAllowed)
		case http.MethodPost:
			postCount.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"ok"}`))
		}
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	old := transport
	transport = srv.Client().Transport
	t.Cleanup(func() { transport = old })

	c := Config{Engine: EngineOpenAI, Model: "qwen3-asr-1.7b", Endpoint: srv.URL + "/v1"}
	Warmup(context.Background(), c)
	// Second warmup within cooldown should be a no-op.
	Warmup(context.Background(), c)
	if headCount.Load() != 1 {
		t.Fatalf("headCount = %d, want 1", headCount.Load())
	}
	if _, err := Test(context.Background(), c, "test-key"); err != nil {
		t.Fatalf("Test: %v", err)
	}
	if postCount.Load() != 1 {
		t.Fatalf("postCount = %d, want 1", postCount.Load())
	}
	if newConns.Load() != 1 {
		t.Fatalf("newConns = %d, want 1 (warm connection should be reused)", newConns.Load())
	}
}

func TestOpenAIRealtimeURLResolution(t *testing.T) {
	cases := [][3]string{
		{"https://nvssh.catke.com", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://nvssh.catke.com/", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://nvssh.catke.com/v1", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://nvssh.catke.com/v1/", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://nvssh.catke.com/v1/audio/transcriptions", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://nvssh.catke.com/v1/realtime", "qwen3-asr-1.7b", "wss://nvssh.catke.com/v1/realtime?model=qwen3-asr-1.7b"},
		{"https://example.com/proxy/v1", "m1", "wss://example.com/proxy/v1/realtime?model=m1"},
	}
	for _, tc := range cases {
		if got := openAIRealtimeURL(tc[0], tc[1]); got != tc[2] {
			t.Errorf("openAIRealtimeURL(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

func serveOpenAIStream(t *testing.T, peer func(*conn, *http.Request)) Config {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"invalid_api_key"}}`))
			return
		}
		nc, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer nc.Close()
		fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept(r.Header.Get("Sec-WebSocket-Key")))
		_ = rw.Flush()
		peer(&conn{rw: nc, r: rw.Reader}, r)
	}))
	t.Cleanup(srv.Close)
	old := transport
	transport = srv.Client().Transport
	t.Cleanup(func() { transport = old })
	return Config{Engine: EngineOpenAI, Model: "qwen3-asr-1.7b", Endpoint: srv.URL + "/v1", Stream: true}
}

func TestOpenAIStreamTranscribe(t *testing.T) {
	var gotPath, gotModel, gotPrompt string
	var gotPCM []byte
	c := serveOpenAIStream(t, func(ws *conn, r *http.Request) {
		gotPath = r.URL.Path
		gotModel = r.URL.Query().Get("model")
		_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.created","session":{"model":"qwen3-asr-1.7b"}}`), false)
		op, b, err := ws.ReadMessage()
		if err != nil || op != opText {
			t.Errorf("read session.update: op=%d err=%v", op, err)
			return
		}
		var upd struct {
			Type    string `json:"type"`
			Session struct {
				InputAudioTranscription struct {
					Model  string `json:"model"`
					Prompt string `json:"prompt"`
				} `json:"input_audio_transcription"`
			} `json:"session"`
		}
		if json.Unmarshal(b, &upd) != nil || upd.Type != "session.update" {
			t.Errorf("unexpected update: %s", b)
			return
		}
		gotPrompt = upd.Session.InputAudioTranscription.Prompt
		_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.updated"}`), false)

		for {
			op, payload, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if op == opBinary {
				gotPCM = append(gotPCM, payload...)
				if len(gotPCM) == chunk*2 {
					_ = writeFrame(ws.rw, opText, []byte(`{"type":"transcription.partial","text":"Hello","stash":"world"}`), false)
				}
				continue
			}
			var ev struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(payload, &ev) == nil && ev.Type == "input_audio_buffer.commit" {
				_ = writeFrame(ws.rw, opText, []byte(`{"type":"transcription.completed","text":"<|zh|> Hello world 你好"}`), false)
				return
			}
		}
	})

	pcm := bytes.Repeat([]byte{0x12, 0x34}, chunk) // 2 * chunk bytes
	var got []Event
	ready := make(chan struct{}, 1)
	done := make(chan struct{}, 1)
	s := Start(context.Background(), Options{
		Config:   c,
		Hotwords: []string{"Qwen3-ASR", "Jetson"},
		Key:      func(context.Context) (string, error) { return "test-key", nil },
		OnEvent: func(e Event) {
			got = append(got, e)
			if e.Type == "ready" {
				ready <- struct{}{}
			}
			if e.Type == "final" || e.Type == "error" {
				done <- struct{}{}
			}
		},
	})
	defer s.Close()
	<-ready
	s.PCM(pcm)
	s.Finish()
	<-done

	if len(got) != 3 || got[0].Type != "ready" || got[1].Type != "partial" || got[1].Text != "Hello world" || got[2].Type != "final" || got[2].Text != "Hello world 你好" {
		t.Fatalf("events = %+v", got)
	}
	if gotPath != "/v1/realtime" || gotModel != "qwen3-asr-1.7b" || gotPrompt != "Qwen3-ASR, Jetson" || !bytes.Equal(gotPCM, pcm) {
		t.Fatalf("wire: path=%q model=%q prompt=%q pcm=%d", gotPath, gotModel, gotPrompt, len(gotPCM))
	}
}

func TestOpenAIStreamErrorsAndTestCall(t *testing.T) {
	t.Run("unauthorized", func(t *testing.T) {
		c := serveOpenAIStream(t, func(*conn, *http.Request) {})
		_, err := Test(context.Background(), c, "bad-key")
		var status *StatusError
		if !errors.As(err, &status) || status.Code != http.StatusUnauthorized {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("server error event", func(t *testing.T) {
		c := serveOpenAIStream(t, func(ws *conn, _ *http.Request) {
			_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.created"}`), false)
			_, _, _ = ws.ReadMessage()
			_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.updated"}`), false)
			for {
				op, _, err := ws.ReadMessage()
				if err != nil {
					return
				}
				if op == opText {
					_ = writeFrame(ws.rw, opText, []byte(`{"type":"error","error":{"code":"404","message":"model not found"}}`), false)
					return
				}
			}
		})
		_, err := Test(context.Background(), c, "test-key")
		var taskErr *TaskError
		if !errors.As(err, &taskErr) || taskErr.Code != "404" {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("test success", func(t *testing.T) {
		c := serveOpenAIStream(t, func(ws *conn, _ *http.Request) {
			_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.created"}`), false)
			_, _, _ = ws.ReadMessage()
			_ = writeFrame(ws.rw, opText, []byte(`{"type":"session.updated"}`), false)
			for {
				op, _, err := ws.ReadMessage()
				if err != nil {
					return
				}
				if op == opText {
					_ = writeFrame(ws.rw, opText, []byte(`{"type":"transcription.completed","text":""}`), false)
					return
				}
			}
		})
		res, err := Test(context.Background(), c, "test-key")
		if err != nil || res.Elapsed <= 0 {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})
}
