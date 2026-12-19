//go:build darwin

package xasr

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	sampleRate = 16000
	// pcmChunkBytes is 100 ms of 16 kHz 16-bit mono PCM (3200 bytes = 1600 samples).
	pcmChunkBytes = 3200
	// queueChunks buffers up to 60 seconds of incoming audio chunks.
	queueChunks = 600
	// finalTailSamples pads 1.5 s of silence at session end so the last
	// Zipformer2 chunk (up to 960 ms) flushes trailing soft syllables cleanly.
	finalTailSamples = sampleRate * 3 / 2
	// rotationTailSamples pads 0.8 s when rotating streams inside an already
	// detected natural silence pause.
	rotationTailSamples = sampleRate * 4 / 5
	// Long-recording stream rotation thresholds (supports 30-min sessions
	// without unbounded transducer context drift):
	// - Below 45 s: never split (single unbroken stream for 99% of PTT speech).
	// - >= 45 s: rotate once >= 700 ms of continuous silence is observed.
	// - >= 120 s: rotate on any >= 200 ms micro-pause.
	// - >= 180 s: hard safety cap even under continuous noise.
	rotateSoftSamples    = 45 * sampleRate
	rotateSoftSilence    = sampleRate * 7 / 10 // 700 ms
	rotateMediumSamples  = 120 * sampleRate
	rotateMediumSilence  = sampleRate / 5 // 200 ms
	rotateHardCapSamples = 180 * sampleRate
	silenceRMSThreshold  = 0.008
)

// Event mirrors asr.Event ("ready", "partial", "final", "error").
type Event struct {
	Type string
	Text string
	Err  error
}

// SessionOptions starts one local X-ASR streaming session.
type SessionOptions struct {
	Tier     string
	Hotwords []string
	OnEvent  func(Event)
}

// Session runs one push-to-talk or badge dictation stream against the resident
// X-ASR Engine. PCM, Finish, and Close follow the same non-blocking contract as
// asr.Session.
type Session struct {
	engine   *Engine
	opts     SessionOptions
	ctx      context.Context
	cancel   context.CancelFunc
	out      chan []byte
	pending  []byte
	finished bool
	closed   atomic.Bool
	failure  error
	failOnce sync.Once
}

var finishMarker = []byte{}

// StartSession begins a streaming recognition session on engine.
func (e *Engine) StartSession(ctx context.Context, opts SessionOptions) *Session {
	ctx, cancel := context.WithCancel(ctx)
	s := &Session{
		engine: e,
		opts:   opts,
		ctx:    ctx,
		cancel: cancel,
		out:    make(chan []byte, queueChunks+1),
	}
	go s.run()
	return s
}

// PCM queues 16 kHz signed 16-bit little-endian mono PCM bytes.
func (s *Session) PCM(b []byte) {
	if s.finished || len(b) == 0 {
		return
	}
	s.pending = append(s.pending, b...)
	for len(s.pending) >= pcmChunkBytes {
		chunk := append([]byte(nil), s.pending[:pcmChunkBytes]...)
		s.pending = s.pending[pcmChunkBytes:]
		s.enqueue(chunk)
	}
}

// Finish flushes remaining PCM bytes and requests finalization.
func (s *Session) Finish() {
	if s.finished {
		return
	}
	// Drop any trailing odd byte so samples stay 16-bit aligned.
	if n := len(s.pending) &^ 1; n > 0 {
		s.enqueue(append([]byte(nil), s.pending[:n]...))
	}
	s.pending = nil
	s.finished = true
	s.enqueue(finishMarker)
}

// Close cancels the session immediately; no further events are emitted.
func (s *Session) Close() {
	s.closed.Store(true)
	s.cancel()
}

func (s *Session) enqueue(b []byte) {
	select {
	case s.out <- b:
	default:
		s.fail(errors.New("xasr: audio queue overflow"))
	}
}

func (s *Session) fail(err error) {
	s.failOnce.Do(func() { s.failure = err })
	s.cancel()
}

func (s *Session) emit(ev Event) {
	if !s.closed.Load() && s.opts.OnEvent != nil {
		s.opts.OnEvent(ev)
	}
}

func (s *Session) run() {
	defer s.cancel()
	text, err := s.recognize()
	if err == nil {
		s.emit(Event{Type: "final", Text: text})
		return
	}
	s.failOnce.Do(func() { s.failure = err })
	s.emit(Event{Type: "error", Err: s.failure})
}

func (s *Session) recognize() (string, error) {
	handle, err := s.engine.acquireOrLoad(s.opts.Tier)
	if err != nil {
		return "", err
	}
	defer handle.release()

	if s.ctx.Err() != nil {
		return "", s.ctx.Err()
	}

	hotwords := FormatHotwords(s.opts.Hotwords, 30)
	stream, err := handle.backend.NewStream(hotwords)
	if err != nil {
		return "", err
	}
	defer func() {
		if stream != nil {
			stream.Close()
		}
	}()

	s.emit(Event{Type: "ready"})

	var (
		committed      string
		lastPartial    string
		streamSamples  int
		silenceSamples int
		floatBuf       []float32
	)

	for {
		select {
		case <-s.ctx.Done():
			return "", s.ctx.Err()
		case raw := <-s.out:
			if len(raw) == 0 {
				seg := EnsureFinalPunct(NormalizeCJK(stream.Finalize(finalTailSamples)))
				return joinTranscriptSegments(committed, seg), nil
			}
			numSamples := len(raw) / 2
			if numSamples == 0 {
				continue
			}
			if cap(floatBuf) < numSamples {
				floatBuf = make([]float32, numSamples)
			} else {
				floatBuf = floatBuf[:numSamples]
			}

			var sumSq float64
			for i := 0; i < numSamples; i++ {
				sample := int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
				f := float32(sample) / 32768.0
				floatBuf[i] = f
				sumSq += float64(f) * float64(f)
			}
			rms := math.Sqrt(sumSq / float64(numSamples))

			streamSamples += numSamples
			if rms < silenceRMSThreshold {
				silenceSamples += numSamples
			} else {
				silenceSamples = 0
			}

			curRaw := stream.AcceptAndDecode(floatBuf)
			curNorm := NormalizeCJK(curRaw)
			combined := joinTranscriptSegments(committed, curNorm)
			if combined != lastPartial && combined != "" {
				lastPartial = combined
				s.emit(Event{Type: "partial", Text: combined})
			}

			if shouldRotateStream(streamSamples, silenceSamples) {
				seg := EnsureFinalPunct(NormalizeCJK(stream.Finalize(rotationTailSamples)))
				if seg != "" {
					committed = joinTranscriptSegments(committed, seg)
					if committed != lastPartial {
						lastPartial = committed
						s.emit(Event{Type: "partial", Text: committed})
					}
				}
				stream.Close()
				stream = nil
				nextStream, sErr := handle.backend.NewStream(hotwords)
				if sErr != nil {
					return "", sErr
				}
				stream = nextStream
				streamSamples = 0
				silenceSamples = 0
			}
		}
	}
}

func shouldRotateStream(streamSamples, silenceSamples int) bool {
	if streamSamples >= rotateHardCapSamples {
		return true
	}
	if streamSamples >= rotateMediumSamples && silenceSamples >= rotateMediumSilence {
		return true
	}
	if streamSamples >= rotateSoftSamples && silenceSamples >= rotateSoftSilence {
		return true
	}
	return false
}

func joinTranscriptSegments(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	lastA := []rune(a)
	firstB := []rune(b)
	if len(lastA) > 0 && len(firstB) > 0 && !isCJKish(lastA[len(lastA)-1]) && !isCJKish(firstB[0]) {
		return a + " " + b
	}
	return a + b
}
