package app

import (
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
	"time"
)

func (a *application) initXASR() {
	root := xasr.ModelsRoot(a.directory)
	a.xasrEngine = xasr.NewEngine(xasr.EngineOptions{
		ModelsRoot: root,
		OnChange: func(st xasr.EngineStatus) {
			a.post(func() {
				a.xasrEngineSnap = st
				a.mark(paintSession)
			})
		},
	})
	a.xasrDownloader = xasr.NewDownloader(xasr.DownloaderOptions{
		ModelsRoot: root,
		OnChange: func(snap xasr.DownloadSnapshot) {
			a.post(func() {
				a.xasrDownloadSnap = snap
				a.mark(paintSession)
			})
		},
		OnReady: func(tier string) {
			a.post(func() {
				if a.xasrDownloader != nil {
					a.xasrDownloadSnap = a.xasrDownloader.Snapshot()
				}
				if a.config.ASR.IsXASR() && xasr.NormalizeTier(a.config.ASR.Model) == tier && a.xasrEngine != nil {
					a.xasrEngine.PreloadAsync(tier)
				}
				a.setASRFeedback(a.config.ASR, "X-ASR 离线模型已下载就绪，已加载并保持常驻内存。", true)
				a.mark(paintSession)
			})
		},
	})
	a.xasrDownloadSnap = a.xasrDownloader.Snapshot()
	a.xasrEngineSnap = a.xasrEngine.Status()
	if a.config.ASR.IsXASR() {
		a.xasrEngine.PreloadAsync(a.config.ASR.Model)
	}
}

func (a *application) downloadXASR(tier string) {
	if a.xasrDownloader == nil {
		return
	}
	norm := xasr.NormalizeTier(tier)
	if a.xasrDownloader.Start(ctxOrBackground(a.ctx), norm, a.config.XASRMirror) {
		a.xasrDownloadSnap = a.xasrDownloader.Snapshot()
		a.refresh()
	}
}

func (a *application) deleteXASRModel(tier string) {
	if a.coordinator.Active {
		a.setStatus("语音进行中，请先完成或取消。")
		a.refresh()
		return
	}
	norm := xasr.NormalizeTier(tier)
	if a.xasrEngine != nil {
		a.xasrEngine.Unload(norm)
		a.xasrEngineSnap = a.xasrEngine.Status()
	}
	if a.xasrDownloader != nil {
		if err := a.xasrDownloader.Delete(norm); err != nil {
			a.setASRFeedback(a.config.ASR, "删除模型失败："+err.Error(), false)
		} else {
			a.xasrDownloadSnap = a.xasrDownloader.Snapshot()
			a.setASRFeedback(a.config.ASR, "已删除本地 X-ASR 模型文件（"+xasr.TierInfo(norm).Short+"）。", true)
		}
	}
	a.refresh()
}

// startXASR runs local offline streaming recognition in-process with X-ASR.
// SpeechBridge only claims the session and target app ("begin") so local/remote
// refinement, text insertion, and 10-second edit learning work identically,
// without needing the macOS Speech Recognition permission.
func (a *application) startXASR(id uint32, prewarmFlag string) {
	a.closeOnline()
	a.closeXASR()
	if a.xasrEngine == nil {
		a.initXASR()
	}
	beginCmd := map[string]any{"type": "begin", "sessionId": id}
	if prewarmFlag != "" {
		beginCmd["text"] = prewarmFlag
	}
	a.sendSpeech(beginCmd)
	a.xasrID = id

	var hotwords []string
	if !a.config.XASRHotwordsOff && len(a.terms) > 0 {
		hotwords = append([]string(nil), a.terms[:min(len(a.terms), 30)]...)
	}
	a.xasrSession = a.xasrEngine.StartSession(ctxOrBackground(a.ctx), xasr.SessionOptions{
		Tier:     a.config.ASR.Model,
		Hotwords: hotwords,
		OnEvent:  func(ev xasr.Event) { a.post(func() { a.onXASR(id, ev) }) },
	})
}

func (a *application) closeXASR() {
	if a.xasrSession != nil {
		a.xasrSession.Close()
		a.xasrSession = nil
	}
}

func (a *application) onXASR(id uint32, e xasr.Event) {
	if a.xasrSession == nil || a.xasrID != id {
		return
	}
	switch e.Type {
	case "error":
		a.closeXASR()
		if a.coordinator.Active && a.coordinator.Generation == id {
			a.effects(a.coordinator.Cancel(xasr.Message(e.Err)))
		}
		return
	case "final":
		a.closeXASR()
		e.Text = a.store.Correct(e.Text)
	case "partial":
		e.Text = a.store.Correct(e.Text)
	}
	a.effects(a.coordinator.Speech(e.Type, id, e.Text, time.Now()))
}
