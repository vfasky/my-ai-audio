//go:build darwin

package xasr

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
#include "bridge_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

var (
	ErrModelNotInstalled  = errors.New("xasr: model not installed")
	ErrRuntimeUnavailable = errors.New("xasr: sherpa-onnx runtime unavailable")
	ErrRecognizerCreate   = errors.New("xasr: failed to load ONNX recognizer")
)

// Message converts an X-ASR runtime or session error into concise Chinese.
func Message(err error) string {
	switch {
	case errors.Is(err, ErrModelNotInstalled):
		return "X-ASR 离线模型尚未下载：请到“配置 → AI 引擎”下载模型后再试。"
	case errors.Is(err, ErrRuntimeUnavailable):
		return "X-ASR 本地推理组件不可用，请重新安装应用。"
	case errors.Is(err, ErrRecognizerCreate):
		return "X-ASR 离线模型加载失败：模型文件可能已损坏，请删除后重新下载。"
	}
	return "X-ASR 本地离线识别出错，请重试。"
}

type streamBackend interface {
	AcceptAndDecode(samples []float32) string
	Finalize(tailSamples int) string
	Close()
}

type recognizerBackend interface {
	NewStream(hotwords string) (streamBackend, error)
	Close()
}

type cgoStream struct {
	rec    unsafe.Pointer
	stream unsafe.Pointer
	mu     *sync.Mutex
}

func (s *cgoStream) AcceptAndDecode(samples []float32) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stream == nil || s.rec == nil {
		return ""
	}
	var ptr *C.float
	if len(samples) > 0 {
		ptr = (*C.float)(unsafe.Pointer(&samples[0]))
	}
	cStr := C.xasr_accept_and_decode(s.rec, s.stream, 16000, ptr, C.int32_t(len(samples)))
	if cStr == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cStr))
	return C.GoString(cStr)
}

func (s *cgoStream) Finalize(tailSamples int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stream == nil || s.rec == nil {
		return ""
	}
	cStr := C.xasr_finalize_stream(s.rec, s.stream, 16000, C.int32_t(tailSamples))
	if cStr == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cStr))
	return C.GoString(cStr)
}

func (s *cgoStream) Close() {
	s.mu.Lock()
	st := s.stream
	s.stream = nil
	s.mu.Unlock()
	if st != nil {
		C.xasr_destroy_stream(st)
	}
}

type cgoRecognizer struct {
	ptr unsafe.Pointer
	mu  sync.Mutex
}

func (r *cgoRecognizer) NewStream(hotwords string) (streamBackend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ptr == nil {
		return nil, ErrRecognizerCreate
	}
	var cHW *C.char
	if hotwords != "" {
		cHW = C.CString(hotwords)
		defer C.free(unsafe.Pointer(cHW))
	}
	st := C.xasr_create_stream(r.ptr, cHW)
	if st == nil {
		return nil, errors.New("xasr: failed to create online stream")
	}
	return &cgoStream{rec: r.ptr, stream: st, mu: &r.mu}, nil
}

func (r *cgoRecognizer) Close() {
	r.mu.Lock()
	ptr := r.ptr
	r.ptr = nil
	r.mu.Unlock()
	if ptr != nil {
		C.xasr_destroy_recognizer(ptr)
	}
}

// LoadRuntime dynamically opens libonnxruntime.dylib and libsherpa-onnx-c-api.dylib
// once and resolves all required C API symbols.
func LoadRuntime(libDir string) error {
	if strings.TrimSpace(libDir) == "" {
		var err error
		libDir, err = RuntimeLibraryDir()
		if err != nil {
			return err
		}
	}
	cDir := C.CString(libDir)
	defer C.free(unsafe.Pointer(cDir))

	var errBuf [512]C.char
	rc := C.xasr_bridge_load(cDir, &errBuf[0], C.size_t(len(errBuf)))
	if rc != 0 {
		return fmt.Errorf("%w: %s", ErrRuntimeUnavailable, C.GoString(&errBuf[0]))
	}
	return nil
}

func loadCGORecognizer(paths ModelPaths) (recognizerBackend, error) {
	if err := LoadRuntime(""); err != nil {
		return nil, err
	}
	bpePath, _ := EnsureBPEVocab(paths.Dir)

	cEnc := C.CString(paths.Encoder)
	defer C.free(unsafe.Pointer(cEnc))
	cDec := C.CString(paths.Decoder)
	defer C.free(unsafe.Pointer(cDec))
	cJoin := C.CString(paths.Joiner)
	defer C.free(unsafe.Pointer(cJoin))
	cTok := C.CString(paths.Tokens)
	defer C.free(unsafe.Pointer(cTok))
	cBPE := C.CString(bpePath)
	defer C.free(unsafe.Pointer(cBPE))

	ptr := C.xasr_create_recognizer(cEnc, cDec, cJoin, cTok, cBPE, 2, 3.0)
	if ptr == nil {
		return nil, ErrRecognizerCreate
	}
	return &cgoRecognizer{ptr: ptr}, nil
}

type recognizerHandle struct {
	tier    string
	backend recognizerBackend
	mu      sync.Mutex
	refs    int
}

func (h *recognizerHandle) retain() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refs <= 0 {
		return false
	}
	h.refs++
	return true
}

func (h *recognizerHandle) release() {
	h.mu.Lock()
	h.refs--
	done := h.refs == 0
	backend := h.backend
	if done {
		h.backend = nil
	}
	h.mu.Unlock()
	if done && backend != nil {
		backend.Close()
	}
}

// EngineStatus reports the resident recognizer lifecycle for the UI.
type EngineStatus struct {
	LoadedTier  string
	LoadingTier string
	Error       string
}

// Engine owns the resident in-memory X-ASR recognizer ("保持常驻"), keeping the
// active tier warm across dictation sessions and reference-counting active
// streams so tier switches or shutdowns never race decoding.
type Engine struct {
	mu         sync.Mutex
	modelsRoot string
	loader     func(ModelPaths) (recognizerBackend, error)
	onChange   func(EngineStatus)

	resident    *recognizerHandle
	loadingTier string
	loadGen     uint64
	lastErr     string
	loadWaiters map[string][]chan error
}

// EngineOptions configures an Engine.
type EngineOptions struct {
	ModelsRoot string
	OnChange   func(EngineStatus)
	loader     func(ModelPaths) (recognizerBackend, error)
}

// NewEngine creates a resident X-ASR recognizer manager.
func NewEngine(opts EngineOptions) *Engine {
	loader := opts.loader
	if loader == nil {
		loader = loadCGORecognizer
	}
	return &Engine{
		modelsRoot:  opts.ModelsRoot,
		loader:      loader,
		onChange:    opts.OnChange,
		loadWaiters: make(map[string][]chan error),
	}
}

// Status returns a snapshot of the resident recognizer state.
func (e *Engine) Status() EngineStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	var loaded string
	if e.resident != nil {
		loaded = e.resident.tier
	}
	return EngineStatus{
		LoadedTier:  loaded,
		LoadingTier: e.loadingTier,
		Error:       e.lastErr,
	}
}

func (e *Engine) emitChange() {
	if e.onChange != nil {
		e.onChange(e.Status())
	}
}

// PreloadAsync loads tier into memory in the background if installed on disk,
// keeping it resident for zero-latency session start.
func (e *Engine) PreloadAsync(tier string) {
	norm := NormalizeTier(tier)
	e.mu.Lock()
	if (e.resident != nil && e.resident.tier == norm) || e.loadingTier == norm {
		e.mu.Unlock()
		return
	}
	root := e.modelsRoot
	e.mu.Unlock()

	if !InspectTier(root, norm).Installed {
		return
	}
	go func() {
		h, err := e.acquireOrLoad(norm)
		if err == nil && h != nil {
			h.release()
		}
	}()
}

// Unload releases the resident recognizer (for example before deleting model
// files or when quitting). Any active session finishes safely before C memory
// is freed.
func (e *Engine) Unload(onlyTier string) {
	e.mu.Lock()
	if onlyTier != "" {
		norm := NormalizeTier(onlyTier)
		if e.resident != nil && e.resident.tier != norm && e.loadingTier != norm {
			e.mu.Unlock()
			return
		}
	}
	e.loadGen++
	old := e.resident
	e.resident = nil
	e.loadingTier = ""
	e.lastErr = ""
	e.mu.Unlock()

	if old != nil {
		old.release()
	}
	e.emitChange()
}

func (e *Engine) acquireOrLoad(tier string) (*recognizerHandle, error) {
	norm := NormalizeTier(tier)

	e.mu.Lock()
	if e.resident != nil && e.resident.tier == norm {
		if e.resident.retain() {
			h := e.resident
			e.mu.Unlock()
			return h, nil
		}
	}
	if !InspectTier(e.modelsRoot, norm).Installed {
		e.mu.Unlock()
		return nil, ErrModelNotInstalled
	}
	if e.loadingTier == norm {
		ch := make(chan error, 1)
		e.loadWaiters[norm] = append(e.loadWaiters[norm], ch)
		e.mu.Unlock()
		if err := <-ch; err != nil {
			return nil, err
		}
		e.mu.Lock()
		if e.resident != nil && e.resident.tier == norm && e.resident.retain() {
			h := e.resident
			e.mu.Unlock()
			return h, nil
		}
		e.mu.Unlock()
		return nil, ErrRecognizerCreate
	}

	e.loadGen++
	gen := e.loadGen
	e.loadingTier = norm
	e.lastErr = ""
	paths := PathsFor(e.modelsRoot, norm)
	loader := e.loader
	e.mu.Unlock()
	e.emitChange()

	backend, err := loader(paths)

	e.mu.Lock()
	waiters := e.loadWaiters[norm]
	delete(e.loadWaiters, norm)
	if e.loadingTier == norm && e.loadGen == gen {
		e.loadingTier = ""
	}
	if err != nil {
		if e.loadGen == gen {
			e.lastErr = Message(err)
		}
		e.mu.Unlock()
		for _, w := range waiters {
			w <- err
		}
		e.emitChange()
		return nil, err
	}

	// Unload was called while loading: discard immediately.
	if e.loadGen != gen {
		e.mu.Unlock()
		backend.Close()
		for _, w := range waiters {
			w <- ErrRecognizerCreate
		}
		return nil, ErrRecognizerCreate
	}

	// refs = 2: one for e.resident ("保持常驻"), one returned to the caller.
	handle := &recognizerHandle{
		tier:    norm,
		backend: backend,
		refs:    2,
	}
	old := e.resident
	e.resident = handle
	e.lastErr = ""
	e.mu.Unlock()

	if old != nil {
		old.release()
	}
	for _, w := range waiters {
		w <- nil
	}
	e.emitChange()
	return handle, nil
}
