//go:build darwin

package xasr

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func withSmallValidationLimits(t *testing.T) {
	t.Helper()
	orig := validateModelFileMin
	validateModelFileMin = func(base string) int64 {
		if base == "tokens.txt" {
			return 16
		}
		return 32
	}
	t.Cleanup(func() { validateModelFileMin = orig })
}

const sampleTokensTxt = `<blk> 0
<sos/eos> 1
▁, 2
▁. 3
▁， 4
▁。 5
▁我 6
▁用 7
▁好 8
▁Open 9
AI 10
▁Py 11
Torch 12
▁py 13
torch 14
`

func writeFakeInstalledTier(t *testing.T, root, tier string) ModelPaths {
	t.Helper()
	p := PathsFor(root, tier)
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	onnxDummy := bytes.Repeat([]byte("ONNXMODEL"), 16)
	for _, f := range []string{p.Encoder, p.Decoder, p.Joiner} {
		if err := os.WriteFile(f, onnxDummy, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(p.Tokens, []byte(sampleTokensTxt), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRuntimeLoadsRealSherpaDylibs(t *testing.T) {
	dir, err := RuntimeLibraryDir()
	if err != nil {
		t.Fatalf("RuntimeLibraryDir failed: %v", err)
	}
	if err := LoadRuntime(dir); err != nil {
		t.Fatalf("LoadRuntime(%s) failed: %v", dir, err)
	}
}

func TestNormalizeCJKAndFinalPunct(t *testing.T) {
	cases := []struct {
		in   string
		norm string
		fin  string
	}{
		{" 你 好 世 界 ", "你好世界", "你好世界。"},
		{"今 天 用 OpenAI 和 PyTorch 跑 测 试", "今天用 OpenAI 和 PyTorch 跑测试", "今天用 OpenAI 和 PyTorch 跑测试。"},
		{"hello world , how are you ?", "hello world, how are you?", "hello world, how are you?"},
		{"这 是 第一 句 ， 这 是 第二 句", "这是第一句，这是第二句", "这是第一句，这是第二句。"},
		{"deploy to cloudflare workers", "deploy to cloudflare workers", "deploy to cloudflare workers."},
		{"已经带标点啦！", "已经带标点啦！", "已经带标点啦！"},
		{"", "", ""},
	}
	for _, tc := range cases {
		gotNorm := NormalizeCJK(tc.in)
		if gotNorm != tc.norm {
			t.Errorf("NormalizeCJK(%q) = %q, want %q", tc.in, gotNorm, tc.norm)
		}
		gotFin := EnsureFinalPunct(gotNorm)
		if gotFin != tc.fin {
			t.Errorf("EnsureFinalPunct(%q) = %q, want %q", gotNorm, gotFin, tc.fin)
		}
	}
}

func TestGenerateBPEVocabAndHotwords(t *testing.T) {
	vocab, err := GenerateBPEVocab(sampleTokensTxt)
	if err != nil {
		t.Fatalf("GenerateBPEVocab: %v", err)
	}
	for _, expected := range []string{
		"<blk>\t0",
		"▁我\t-6",
		"▁Open\t-9",
		"▁\t-1",
		"我\t-999999",
		"好\t-999999",
	} {
		if !strings.Contains(vocab, expected) {
			t.Errorf("bpe.vocab missing %q:\n%s", expected, vocab)
		}
	}

	hw := FormatHotwords([]string{
		"伊言",
		"我用OpenAI",
		"pytorch",
		"Go/Voice",
		"ab", // too short pure ASCII -> skipped
		"单",  // single CJK -> skipped
	}, 30)
	for _, want := range []string{
		"伊 言 :3",
		"我 用 OpenAI :3",
		"pytorch :2.2",
		"Pytorch :2.2",
		"Go Voice :2.2",
	} {
		if !strings.Contains(hw, want) {
			t.Errorf("FormatHotwords missing %q in:\n%s", want, hw)
		}
	}
	if strings.Contains(hw, "/") || strings.Contains(hw, "ab ") || strings.Contains(hw, "单") {
		t.Errorf("FormatHotwords kept unexpected entries:\n%s", hw)
	}
}

func buildTarGz(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range entries {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDownloaderArchiveAndAutoMirrorFallback(t *testing.T) {
	withSmallValidationLimits(t)

	onnxBytes := bytes.Repeat([]byte("QUANTIZED_ONNX_PAYLOAD_"), 8)
	archive := buildTarGz(t, map[string][]byte{
		"./._encoder-960ms.onnx": []byte("macos-junk"),
		"./.DS_Store":            []byte("junk"),
		"./encoder-960ms.onnx":   onnxBytes,
		"./decoder-960ms.onnx":   onnxBytes,
		"./joiner-960ms.onnx":    onnxBytes,
		"./tokens.txt":           []byte(sampleTokensTxt),
	})

	var officialFail atomic.Bool
	var msHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/official/"):
			if officialFail.Load() {
				http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
			_, _ = w.Write(archive)

		case strings.HasPrefix(r.URL.Path, "/ms/"):
			msHits.Add(1)
			var payload []byte
			if strings.HasSuffix(r.URL.Path, "/tokens.txt") {
				payload = []byte(sampleTokensTxt)
			} else {
				payload = onnxBytes
			}
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				var off int
				_, _ = fmt.Sscanf(rng, "bytes=%d-", &off)
				if off > 0 && off < len(payload) {
					w.Header().Set("Content-Length", fmt.Sprint(len(payload)-off))
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(payload[off:])
					return
				}
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			_, _ = w.Write(payload)

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origOfficial, origMS, origHFM, origHF := OfficialArchiveBase, ModelScopeBase, HFMirrorBase, HuggingFaceBase
	OfficialArchiveBase = srv.URL + "/official"
	ModelScopeBase = srv.URL + "/ms"
	HFMirrorBase = srv.URL + "/missing"
	HuggingFaceBase = srv.URL + "/missing"
	t.Cleanup(func() {
		OfficialArchiveBase, ModelScopeBase, HFMirrorBase, HuggingFaceBase = origOfficial, origMS, origHFM, origHF
	})

	// Case 1: Official quantized archive succeeds directly.
	root1 := t.TempDir()
	readyCh := make(chan string, 2)
	dl1 := NewDownloader(DownloaderOptions{
		ModelsRoot: root1,
		Client:     srv.Client(),
		OnReady:    func(tier string) { readyCh <- tier },
	})
	if !dl1.Start(context.Background(), Tier960, MirrorAuto) {
		t.Fatal("expected Start to launch")
	}
	select {
	case got := <-readyCh:
		if got != Tier960 {
			t.Fatalf("got tier %s, want %s", got, Tier960)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("archive download timed out")
	}
	st := InspectTier(root1, Tier960)
	if !st.Installed || !st.Quantized {
		t.Fatalf("expected installed quantized tier, got %+v", st)
	}
	if _, err := os.Stat(PathsFor(root1, Tier960).BPEVocab); err != nil {
		t.Fatalf("expected auto-generated bpe.vocab: %v", err)
	}

	// Case 2: Official fails -> MirrorAuto seamlessly falls back to ModelScope China mirror + resumes .part!
	officialFail.Store(true)
	root2 := t.TempDir()
	p480 := PathsFor(root2, Tier480)
	if err := os.MkdirAll(p480.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-seed half of encoder-480ms.onnx.part to test HTTP 206 Range resume.
	if err := os.WriteFile(p480.Encoder+".part", onnxBytes[:20], 0o644); err != nil {
		t.Fatal(err)
	}

	dl2 := NewDownloader(DownloaderOptions{
		ModelsRoot: root2,
		Client:     srv.Client(),
		OnReady:    func(tier string) { readyCh <- tier },
	})
	if !dl2.Start(context.Background(), Tier480, MirrorAuto) {
		t.Fatal("expected fallback Start to launch")
	}
	select {
	case got := <-readyCh:
		if got != Tier480 {
			t.Fatalf("got tier %s, want %s", got, Tier480)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ModelScope fallback download timed out")
	}
	if msHits.Load() < 4 {
		t.Fatalf("expected ModelScope mirror hits >= 4, got %d", msHits.Load())
	}
	gotEnc, err := os.ReadFile(p480.Encoder)
	if err != nil || !bytes.Equal(gotEnc, onnxBytes) {
		t.Fatalf("resumed encoder content mismatch: err=%v len=%d", err, len(gotEnc))
	}

	// Delete removes tier cleanly.
	if err := dl2.Delete(Tier480); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if InspectTier(root2, Tier480).Installed {
		t.Fatal("expected Tier480 to be deleted")
	}
}

type fakeStream struct {
	id        int
	hotwords  string
	samples   int
	finalTail int
	closed    bool
}

func (f *fakeStream) AcceptAndDecode(samples []float32) string {
	f.samples += len(samples)
	return fmt.Sprintf("第 %d 段 OpenAI 测 试", f.id)
}

func (f *fakeStream) Finalize(tailSamples int) string {
	f.finalTail = tailSamples
	return fmt.Sprintf("第 %d 段 OpenAI 测 试", f.id)
}

func (f *fakeStream) Close() { f.closed = true }

type fakeRecognizer struct {
	mu      sync.Mutex
	tier    string
	streams []*fakeStream
	closed  atomic.Bool
}

func (r *fakeRecognizer) NewStream(hotwords string) (streamBackend, error) {
	if r.closed.Load() {
		return nil, errors.New("use of closed recognizer")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st := &fakeStream{id: len(r.streams) + 1, hotwords: hotwords}
	r.streams = append(r.streams, st)
	return st, nil
}

func (r *fakeRecognizer) Close() { r.closed.Store(true) }

func makePCM16(samples int, amplitude int16) []byte {
	buf := make([]byte, samples*2)
	for i := 0; i < samples; i++ {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(amplitude))
	}
	return buf
}

func TestResidentEngineLifecycleAndLongAudioRotation(t *testing.T) {
	withSmallValidationLimits(t)
	root := t.TempDir()
	writeFakeInstalledTier(t, root, Tier960)
	writeFakeInstalledTier(t, root, Tier480)

	var (
		mu      sync.Mutex
		created []*fakeRecognizer
		loads   int
	)
	eng := NewEngine(EngineOptions{
		ModelsRoot: root,
		loader: func(p ModelPaths) (recognizerBackend, error) {
			mu.Lock()
			defer mu.Unlock()
			loads++
			rec := &fakeRecognizer{tier: p.Tier}
			created = append(created, rec)
			return rec, nil
		},
	})

	// Missing tier returns ErrModelNotInstalled when pointed at an empty dir.
	emptyEng := NewEngine(EngineOptions{ModelsRoot: t.TempDir()})
	errCh := make(chan error, 1)
	sMissing := emptyEng.StartSession(context.Background(), SessionOptions{
		Tier: Tier960,
		OnEvent: func(ev Event) {
			if ev.Type == "error" {
				errCh <- ev.Err
			}
		},
	})
	defer sMissing.Close()
	if err := <-errCh; !errors.Is(err, ErrModelNotInstalled) {
		t.Fatalf("expected ErrModelNotInstalled, got %v", err)
	}

	// Resident preload keeps model in memory across multiple sessions (loads == 1).
	var events []Event
	var evMu sync.Mutex
	done := make(chan string, 1)
	sess := eng.StartSession(context.Background(), SessionOptions{
		Tier:     Tier960,
		Hotwords: []string{"OpenAI", "伊言"},
		OnEvent: func(ev Event) {
			evMu.Lock()
			events = append(events, ev)
			evMu.Unlock()
			if ev.Type == "final" {
				done <- ev.Text
			} else if ev.Type == "error" {
				t.Errorf("unexpected error: %v", ev.Err)
				done <- ""
			}
		},
	})

	// Feed 45 seconds of speech (amplitude 4000 -> RMS ~0.12) + 1 second of silence
	// to trigger long-recording silence rotation into stream #2, then 1s more speech.
	sess.PCM(makePCM16(45*sampleRate, 4000))
	sess.PCM(makePCM16(1*sampleRate, 0))
	sess.PCM(makePCM16(1*sampleRate, 4000))
	sess.Finish()

	finalText := <-done
	wantFinal := "第 1 段 OpenAI 测试。第 2 段 OpenAI 测试。"
	if finalText != wantFinal {
		t.Fatalf("final transcript = %q, want %q", finalText, wantFinal)
	}

	// Second session reuses the resident recognizer without reloading.
	done2 := make(chan string, 1)
	sess2 := eng.StartSession(context.Background(), SessionOptions{
		Tier: Tier960,
		OnEvent: func(ev Event) {
			if ev.Type == "final" {
				done2 <- ev.Text
			}
		},
	})
	sess2.PCM(makePCM16(sampleRate/2, 3000))
	sess2.Finish()
	<-done2

	mu.Lock()
	gotLoads := loads
	rec0 := created[0]
	mu.Unlock()
	if gotLoads != 1 {
		t.Fatalf("expected resident recognizer loaded once, got %d loads", gotLoads)
	}
	if rec0.closed.Load() {
		t.Fatal("resident recognizer should remain open while active")
	}
	if len(rec0.streams) != 3 {
		t.Fatalf("expected 3 streams (2 rotated + 1 second session), got %d", len(rec0.streams))
	}
	if !strings.Contains(rec0.streams[0].hotwords, "伊 言 :3") {
		t.Fatalf("hotwords not passed to stream: %q", rec0.streams[0].hotwords)
	}
	if rec0.streams[2].finalTail != finalTailSamples {
		t.Fatalf("expected 1.5s tail padding (%d), got %d", finalTailSamples, rec0.streams[2].finalTail)
	}

	// Unload releases the resident recognizer cleanly.
	eng.Unload("")
	if !rec0.closed.Load() {
		t.Fatal("expected Unload to destroy resident recognizer")
	}
}
