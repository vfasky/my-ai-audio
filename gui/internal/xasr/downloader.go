package xasr

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Download endpoints; overridable in tests.
var (
	OfficialArchiveBase = "https://models.speech.wiki/asr"
	ModelScopeBase      = "https://www.modelscope.ai/models/Gilgamesh-J/X-ASR-zh-en/resolve/master"
	HFMirrorBase        = "https://hf-mirror.com/GilgameshWind/X-ASR-zh-en/resolve/main"
	HuggingFaceBase     = "https://huggingface.co/GilgameshWind/X-ASR-zh-en/resolve/main"
)

const (
	userAgent          = "MyGo-GoVoice/0.11 (macOS; arm64)"
	maxExtractedFile   = 900 * 1024 * 1024 // guard against malformed archives
	defaultStallWindow = 25 * time.Second
)

// DownloadSnapshot captures the live state of the model manager for the UI.
type DownloadSnapshot struct {
	ActiveTier    string
	Phase         string // "", "downloading", "extracting"
	Progress      float64
	ReceivedBytes int64
	TotalBytes    int64
	ActiveMirror  string
	Error         string
	ErrorTier     string
	Tiers         map[string]TierStatus
}

// Downloader manages on-demand model downloads, cancellation, and removal.
type Downloader struct {
	mu         sync.Mutex
	modelsRoot string
	client     *http.Client
	stallLimit time.Duration
	onChange   func(DownloadSnapshot)
	onReady    func(tier string)

	activeTier   string
	cancelActive context.CancelFunc
	phase        string
	progress     float64
	received     int64
	total        int64
	activeMirror string
	lastErr      string
	lastErrTier  string
}

// DownloaderOptions configures a Downloader.
type DownloaderOptions struct {
	ModelsRoot string
	Client     *http.Client
	StallLimit time.Duration
	OnChange   func(DownloadSnapshot)
	OnReady    func(tier string)
}

// NewDownloader constructs a Downloader rooted at opts.ModelsRoot.
func NewDownloader(opts DownloaderOptions) *Downloader {
	stall := opts.StallLimit
	if stall <= 0 {
		stall = defaultStallWindow
	}
	client := opts.Client
	if client == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.ResponseHeaderTimeout = 15 * time.Second
		tr.TLSHandshakeTimeout = 12 * time.Second
		client = &http.Client{Transport: tr}
	}
	return &Downloader{
		modelsRoot: opts.ModelsRoot,
		client:     client,
		stallLimit: stall,
		onChange:   opts.OnChange,
		onReady:    opts.OnReady,
	}
}

// Snapshot returns the current download progress and installed status of all tiers.
func (d *Downloader) Snapshot() DownloadSnapshot {
	d.mu.Lock()
	root := d.modelsRoot
	snap := DownloadSnapshot{
		ActiveTier:    d.activeTier,
		Phase:         d.phase,
		Progress:      d.progress,
		ReceivedBytes: d.received,
		TotalBytes:    d.total,
		ActiveMirror:  d.activeMirror,
		Error:         d.lastErr,
		ErrorTier:     d.lastErrTier,
		Tiers:         make(map[string]TierStatus, len(Tiers)),
	}
	d.mu.Unlock()

	for _, t := range Tiers {
		snap.Tiers[t.ID] = InspectTier(root, t.ID)
	}
	return snap
}

func (d *Downloader) notify() {
	if d.onChange != nil {
		d.onChange(d.Snapshot())
	}
}

// Start begins downloading tier from mirror (or auto-fallback across mirrors).
// Calling Start while a download is already running is a no-op.
func (d *Downloader) Start(ctx context.Context, tier, mirror string) bool {
	normTier := NormalizeTier(tier)
	normMirror := NormalizeMirror(mirror)

	d.mu.Lock()
	if d.activeTier != "" || strings.TrimSpace(d.modelsRoot) == "" {
		d.mu.Unlock()
		return false
	}
	if InspectTier(d.modelsRoot, normTier).Installed {
		d.lastErr, d.lastErrTier = "", ""
		d.mu.Unlock()
		d.notify()
		if d.onReady != nil {
			d.onReady(normTier)
		}
		return false
	}
	runCtx, cancel := context.WithCancel(ctx)
	d.activeTier = normTier
	d.cancelActive = cancel
	d.phase = "downloading"
	d.progress = 0
	d.received = 0
	d.total = 0
	d.activeMirror = ""
	d.lastErr = ""
	d.lastErrTier = ""
	d.mu.Unlock()

	d.notify()
	go d.runDownload(runCtx, normTier, normMirror)
	return true
}

// Cancel aborts any in-flight download.
func (d *Downloader) Cancel() {
	d.mu.Lock()
	cancel := d.cancelActive
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Delete removes a downloaded tier from disk (cancelling an active download of
// that tier first). Callers holding an open recognizer for tier must unload it
// before calling Delete.
func (d *Downloader) Delete(tier string) error {
	normTier := NormalizeTier(tier)
	d.mu.Lock()
	if d.activeTier == normTier && d.cancelActive != nil {
		d.cancelActive()
	}
	root := d.modelsRoot
	if d.lastErrTier == normTier {
		d.lastErr, d.lastErrTier = "", ""
	}
	d.mu.Unlock()

	if strings.TrimSpace(root) == "" {
		return errors.New("xasr: models root unavailable")
	}
	err := os.RemoveAll(TierDir(root, normTier))
	d.notify()
	return err
}

func mirrorCandidates(mirror string) []string {
	switch NormalizeMirror(mirror) {
	case MirrorOfficial:
		return []string{MirrorOfficial}
	case MirrorModelScope:
		return []string{MirrorModelScope}
	case MirrorHFMirror:
		return []string{MirrorHFMirror}
	case MirrorHuggingFace:
		return []string{MirrorHuggingFace}
	default:
		return []string{MirrorOfficial, MirrorModelScope, MirrorHFMirror, MirrorHuggingFace}
	}
}

func mirrorShortName(mirror string) string {
	switch mirror {
	case MirrorOfficial:
		return "官方加速 CDN"
	case MirrorModelScope:
		return "ModelScope 魔搭"
	case MirrorHFMirror:
		return "HF-Mirror"
	case MirrorHuggingFace:
		return "Hugging Face"
	default:
		return mirror
	}
}

func (d *Downloader) updateProgress(phase, mirror string, received, total int64, frac float64) {
	d.mu.Lock()
	if d.activeTier == "" {
		d.mu.Unlock()
		return
	}
	d.phase = phase
	d.activeMirror = mirrorShortName(mirror)
	d.received = received
	d.total = total
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	d.progress = frac
	d.mu.Unlock()
	d.notify()
}

func (d *Downloader) runDownload(ctx context.Context, tier, mirror string) {
	candidates := mirrorCandidates(mirror)
	dir := TierDir(d.modelsRoot, tier)
	var lastErr error

	if err := os.MkdirAll(dir, 0o755); err != nil {
		d.finishDownload(tier, fmt.Errorf("无法创建模型目录：%w", err))
		return
	}

	for _, candidate := range candidates {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		d.updateProgress("downloading", candidate, 0, 0, 0)
		var err error
		if candidate == MirrorOfficial {
			err = d.downloadArchiveTier(ctx, tier, dir, candidate)
		} else {
			err = d.downloadLooseTier(ctx, tier, dir, candidate)
		}
		if err == nil {
			if _, bpeErr := EnsureBPEVocab(dir); bpeErr != nil {
				err = fmt.Errorf("生成热词分词表失败：%w", bpeErr)
			}
		}
		if err == nil && InspectTier(d.modelsRoot, tier).Installed {
			d.finishDownload(tier, nil)
			return
		}
		lastErr = err
		if errors.Is(err, context.Canceled) {
			break
		}
	}

	d.finishDownload(tier, lastErr)
}

func (d *Downloader) finishDownload(tier string, err error) {
	d.mu.Lock()
	d.activeTier = ""
	d.cancelActive = nil
	d.phase = ""
	d.progress = 0
	d.received = 0
	d.total = 0
	d.activeMirror = ""
	if err != nil && !errors.Is(err, context.Canceled) {
		d.lastErr = formatDownloadError(err)
		d.lastErrTier = tier
	} else {
		d.lastErr = ""
		d.lastErrTier = ""
	}
	d.mu.Unlock()

	d.notify()
	if err == nil && d.onReady != nil {
		d.onReady(tier)
	}
}

func formatDownloadError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "HTTP 404"):
		return "下载失败：镜像源未找到对应模型文件（HTTP 404），请切换镜像后重试。"
	case strings.Contains(msg, "HTTP 429"):
		return "下载失败：镜像源请求受限（HTTP 429），请切换其他国内镜像重试。"
	case strings.Contains(msg, "stalled") || errors.Is(err, context.DeadlineExceeded):
		return "下载超时：网络连接中断或速度过慢，请检查网络或切换镜像重试。"
	default:
		return "模型下载失败：" + msg
	}
}

func (d *Downloader) downloadArchiveTier(ctx context.Context, tier, dir, mirror string) error {
	ms := TierMS(tier)
	url := fmt.Sprintf("%s/chunk-%dms.tar.gz", strings.TrimRight(OfficialArchiveBase, "/"), ms)
	partPath := filepath.Join(dir, fmt.Sprintf("_archive-%dms.tar.gz.part", ms))

	err := d.fetchFileWithResume(ctx, url, partPath, func(received, total int64) {
		var frac float64
		if total > 0 {
			frac = float64(received) / float64(total) * 0.92
		}
		d.updateProgress("downloading", mirror, received, total, frac)
	})
	if err != nil {
		return err
	}
	d.updateProgress("extracting", mirror, 0, 0, 0.95)
	if err := extractTierArchive(ctx, partPath, dir, tier); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	_ = os.Remove(partPath)
	return nil
}

func extractTierArchive(ctx context.Context, archivePath, destDir, tier string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("解压归档失败：%w", err)
	}
	defer gz.Close()

	want := make(map[string]bool, 4)
	for _, name := range RequiredFiles(tier) {
		want[name] = false
	}

	staged := make(map[string]string, 4)
	cleanupStaged := func() {
		for _, p := range staged {
			_ = os.Remove(p)
		}
	}

	tr := tar.NewReader(gz)
	for {
		if ctx.Err() != nil {
			cleanupStaged()
			return ctx.Err()
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanupStaged()
			return fmt.Errorf("读取归档条目失败：%w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		cleanName := filepath.Base(strings.ReplaceAll(strings.TrimRight(hdr.Name, "/"), "\\", "/"))
		if cleanName == "" || strings.HasPrefix(cleanName, "._") || cleanName == ".DS_Store" {
			continue
		}
		if _, needed := want[cleanName]; !needed {
			continue
		}
		if hdr.Size <= 0 || hdr.Size > maxExtractedFile {
			cleanupStaged()
			return fmt.Errorf("归档文件体积异常：%s (%d bytes)", cleanName, hdr.Size)
		}
		tmpPath := filepath.Join(destDir, ".extract."+cleanName+".tmp")
		out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			cleanupStaged()
			return err
		}
		_, copyErr := io.CopyN(out, tr, hdr.Size)
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(tmpPath)
			cleanupStaged()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		}
		if _, valErr := validateModelFile(tmpPath); valErr != nil {
			_ = os.Remove(tmpPath)
			cleanupStaged()
			return valErr
		}
		staged[cleanName] = tmpPath
		want[cleanName] = true
	}

	for name, ok := range want {
		if !ok {
			cleanupStaged()
			return fmt.Errorf("归档缺少模型文件：%s", name)
		}
	}
	for name, tmpPath := range staged {
		finalPath := filepath.Join(destDir, name)
		if err := os.Rename(tmpPath, finalPath); err != nil {
			cleanupStaged()
			return err
		}
	}
	return nil
}

func looseFileURL(mirror, tier, file string) string {
	ms := TierMS(tier)
	rel := fmt.Sprintf("deployment/models/chunk-%dms-model/%s", ms, file)
	switch mirror {
	case MirrorModelScope:
		return strings.TrimRight(ModelScopeBase, "/") + "/" + rel
	case MirrorHFMirror:
		return strings.TrimRight(HFMirrorBase, "/") + "/" + rel
	default:
		return strings.TrimRight(HuggingFaceBase, "/") + "/" + rel
	}
}

// approximateFP32Weights weights multi-file progress realistically: encoder is
// ~595 MB out of ~615 MB total, decoder/joiner ~10 MB each, tokens ~58 KB.
func approximateFileWeight(file string) float64 {
	switch {
	case strings.HasPrefix(file, "encoder-"):
		return 0.94
	case strings.HasPrefix(file, "decoder-"):
		return 0.028
	case strings.HasPrefix(file, "joiner-"):
		return 0.028
	default:
		return 0.004
	}
}

func (d *Downloader) downloadLooseTier(ctx context.Context, tier, dir, mirror string) error {
	files := RequiredFiles(tier)
	var completedBytes int64
	var completedWeight float64

	for _, name := range files {
		destPath := filepath.Join(dir, name)
		w := approximateFileWeight(name)
		if sz, err := validateModelFile(destPath); err == nil {
			completedBytes += sz
			completedWeight += w
			d.updateProgress("downloading", mirror, completedBytes, 0, completedWeight)
			continue
		}
		partPath := destPath + ".part"
		url := looseFileURL(mirror, tier, name)
		baseWeight := completedWeight
		baseBytes := completedBytes
		var lastSize int64
		err := d.fetchFileWithResume(ctx, url, partPath, func(received, total int64) {
			lastSize = received
			var fileFrac float64
			if total > 0 {
				fileFrac = float64(received) / float64(total)
			}
			var totalHint int64
			if total > 0 && w > 0.5 {
				totalHint = baseBytes + total
			}
			d.updateProgress("downloading", mirror, baseBytes+received, totalHint, baseWeight+w*fileFrac)
		})
		if err != nil {
			return err
		}
		if sz, valErr := validateModelFile(partPath); valErr != nil {
			_ = os.Remove(partPath)
			return valErr
		} else {
			lastSize = sz
		}
		if err := os.Rename(partPath, destPath); err != nil {
			return err
		}
		completedBytes += lastSize
		completedWeight += w
	}
	return nil
}

func (d *Downloader) fetchFileWithResume(ctx context.Context, url, partPath string, onProgress func(received, total int64)) error {
	var offset int64
	if info, err := os.Stat(partPath); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		offset = info.Size()
	}

	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// If existing .part was already complete, some servers reply 416.
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 {
		_ = os.Remove(partPath)
		return d.fetchFileWithResume(ctx, url, partPath, onProgress)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var total int64
	flag := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && offset > 0 {
		flag |= os.O_APPEND
		if resp.ContentLength > 0 {
			total = offset + resp.ContentLength
		}
	} else {
		offset = 0
		flag |= os.O_TRUNC
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
	}

	out, err := os.OpenFile(partPath, flag, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	var stalled sync.Mutex
	var timedOut bool
	watchdog := time.AfterFunc(d.stallLimit, func() {
		stalled.Lock()
		timedOut = true
		stalled.Unlock()
		cancelReq()
	})
	defer watchdog.Stop()

	buf := make([]byte, 64*1024)
	received := offset
	lastEmit := time.Time{}
	if onProgress != nil {
		onProgress(received, total)
	}

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(d.stallLimit)
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				return wErr
			}
			received += int64(n)
			now := time.Now()
			if onProgress != nil && (now.Sub(lastEmit) >= 60*time.Millisecond || readErr == io.EOF) {
				lastEmit = now
				onProgress(received, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			stalled.Lock()
			wasStall := timedOut
			stalled.Unlock()
			if wasStall && ctx.Err() == nil {
				return errors.New("download stalled")
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return readErr
		}
	}
	return out.Sync()
}
