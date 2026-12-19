// Package xasr implements on-device offline bilingual (Chinese-English)
// streaming speech recognition using Gilgamesh-J/X-ASR and sherpa-onnx,
// including on-demand model downloads with China mirror fallback and a
// resident in-memory recognizer.
package xasr

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Supported X-ASR streaming latency tiers.
const (
	Tier960     = "chunk-960ms"
	Tier480     = "chunk-480ms"
	DefaultTier = Tier960
)

// TierOption describes one selectable streaming latency tier.
type TierOption struct {
	ID    string
	MS    int
	Label string
	Short string
	Desc  string
}

// Tiers lists the offered X-ASR models, recommended default first.
var Tiers = []TierOption{
	{
		ID:    Tier960,
		MS:    960,
		Label: "960ms（均衡推荐）",
		Short: "960ms",
		Desc:  "官方默认档位，中英混说、标点与大小写准确率最高",
	},
	{
		ID:    Tier480,
		MS:    480,
		Label: "480ms（低延迟）",
		Short: "480ms",
		Desc:  "首字上屏更快，适合短句高频实时口述",
	},
}

// NormalizeTier canonicalizes a tier identifier to a supported tier.
func NormalizeTier(tier string) string {
	switch strings.TrimSpace(strings.ToLower(tier)) {
	case Tier480, "480", "480ms":
		return Tier480
	default:
		return Tier960
	}
}

// TierMS returns the chunk duration in milliseconds (960 or 480).
func TierMS(tier string) int {
	if NormalizeTier(tier) == Tier480 {
		return 480
	}
	return 960
}

// TierInfo returns the metadata for tier.
func TierInfo(tier string) TierOption {
	norm := NormalizeTier(tier)
	for _, t := range Tiers {
		if t.ID == norm {
			return t
		}
	}
	return Tiers[0]
}

// Download mirror identifiers.
const (
	MirrorAuto        = "auto"
	MirrorOfficial    = "official"
	MirrorModelScope  = "modelscope"
	MirrorHFMirror    = "hf-mirror"
	MirrorHuggingFace = "huggingface"
)

// MirrorOption describes a model download source.
type MirrorOption struct {
	ID       string
	Label    string
	SizeHint string
}

// Mirrors lists the selectable download sources, China-friendly auto first.
var Mirrors = []MirrorOption{
	{MirrorAuto, "自动优选（国内加速 + 自动回退）", "~130 MB"},
	{MirrorOfficial, "官方加速 CDN（INT8 量化 ~130 MB）", "~130 MB"},
	{MirrorModelScope, "ModelScope 魔搭（国内镜像 ~615 MB）", "~615 MB"},
	{MirrorHFMirror, "HF-Mirror（国内镜像 ~615 MB）", "~615 MB"},
	{MirrorHuggingFace, "Hugging Face 官方源（~615 MB）", "~615 MB"},
}

// NormalizeMirror canonicalizes a mirror ID, defaulting to MirrorAuto.
func NormalizeMirror(mirror string) string {
	switch strings.TrimSpace(strings.ToLower(mirror)) {
	case MirrorOfficial:
		return MirrorOfficial
	case MirrorModelScope:
		return MirrorModelScope
	case MirrorHFMirror:
		return MirrorHFMirror
	case MirrorHuggingFace:
		return MirrorHuggingFace
	default:
		return MirrorAuto
	}
}

// MirrorLabel returns the user-facing Chinese name of mirror.
func MirrorLabel(mirror string) string {
	norm := NormalizeMirror(mirror)
	for _, m := range Mirrors {
		if m.ID == norm {
			return m.Label
		}
	}
	return Mirrors[0].Label
}

// ModelsRoot returns the X-ASR models directory inside appSupportDir
// (~/Library/Application Support/MyGo-GoVoice/models/x-asr).
func ModelsRoot(appSupportDir string) string {
	if strings.TrimSpace(appSupportDir) == "" {
		return ""
	}
	return filepath.Join(appSupportDir, "models", "x-asr")
}

// TierDir returns the on-disk directory holding the files for tier.
func TierDir(modelsRoot, tier string) string {
	if strings.TrimSpace(modelsRoot) == "" {
		return ""
	}
	return filepath.Join(modelsRoot, NormalizeTier(tier))
}

// ModelPaths holds the resolved file paths for one X-ASR tier.
type ModelPaths struct {
	Tier     string
	Dir      string
	Encoder  string
	Decoder  string
	Joiner   string
	Tokens   string
	BPEVocab string
}

// PathsFor returns the expected file paths for tier inside modelsRoot.
func PathsFor(modelsRoot, tier string) ModelPaths {
	norm := NormalizeTier(tier)
	ms := TierMS(norm)
	dir := TierDir(modelsRoot, norm)
	return ModelPaths{
		Tier:     norm,
		Dir:      dir,
		Encoder:  filepath.Join(dir, fmt.Sprintf("encoder-%dms.onnx", ms)),
		Decoder:  filepath.Join(dir, fmt.Sprintf("decoder-%dms.onnx", ms)),
		Joiner:   filepath.Join(dir, fmt.Sprintf("joiner-%dms.onnx", ms)),
		Tokens:   filepath.Join(dir, "tokens.txt"),
		BPEVocab: filepath.Join(dir, "bpe.vocab"),
	}
}

// RequiredFiles returns the 4 mandatory model artifact filenames for tier.
func RequiredFiles(tier string) []string {
	ms := TierMS(tier)
	return []string{
		fmt.Sprintf("encoder-%dms.onnx", ms),
		fmt.Sprintf("decoder-%dms.onnx", ms),
		fmt.Sprintf("joiner-%dms.onnx", ms),
		"tokens.txt",
	}
}

// TierStatus describes the local installation status of a tier on disk.
type TierStatus struct {
	Tier       string
	Installed  bool
	TotalBytes int64
	Quantized  bool
}

// InspectTier checks whether all required model files for tier exist and pass
// basic integrity checks so truncated downloads or HTML error pages never count
// as installed models.
func InspectTier(modelsRoot, tier string) TierStatus {
	norm := NormalizeTier(tier)
	st := TierStatus{Tier: norm}
	if strings.TrimSpace(modelsRoot) == "" {
		return st
	}
	p := PathsFor(modelsRoot, norm)
	var total int64
	for _, file := range []string{p.Encoder, p.Decoder, p.Joiner, p.Tokens} {
		n, err := validateModelFile(file)
		if err != nil {
			return st
		}
		total += n
	}
	st.Installed = true
	st.TotalBytes = total
	// Quantized INT8 tier totals ~190 MB uncompressed vs ~615 MB for FP32.
	st.Quantized = total < 360*1024*1024
	return st
}

// MinModelFileSizes enforces minimum byte sizes for real model files; tests may
// override it through validateModelFileMin.
var validateModelFileMin = func(base string) int64 {
	switch {
	case strings.HasPrefix(base, "encoder-") && strings.HasSuffix(base, ".onnx"):
		return 10 * 1024 * 1024 // real encoder is ~120 MB (int8) or ~580 MB (fp32)
	case strings.HasPrefix(base, "decoder-") && strings.HasSuffix(base, ".onnx"):
		return 256 * 1024
	case strings.HasPrefix(base, "joiner-") && strings.HasSuffix(base, ".onnx"):
		return 256 * 1024
	case base == "tokens.txt":
		return 4 * 1024
	default:
		return 1
	}
}

func validateModelFile(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("xasr: not a regular file")
	}
	base := filepath.Base(path)
	minBytes := validateModelFileMin(base)
	if info.Size() < minBytes {
		return 0, fmt.Errorf("xasr: %s truncated (%d < %d bytes)", base, info.Size(), minBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var head [256]byte
	n, _ := f.Read(head[:])
	prefix := bytes.TrimSpace(head[:n])
	lower := bytes.ToLower(prefix)
	if bytes.HasPrefix(lower, []byte("<!doctype")) || bytes.HasPrefix(lower, []byte("<html")) {
		return 0, fmt.Errorf("xasr: %s contains HTML error response", base)
	}
	if base == "tokens.txt" && !bytes.Contains(prefix, []byte("<blk>")) {
		return 0, errors.New("xasr: invalid tokens.txt header")
	}
	return info.Size(), nil
}
