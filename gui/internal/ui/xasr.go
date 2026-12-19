package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
)

func formatModelBytes(b int64) string {
	const mb = 1024 * 1024
	if b <= 0 {
		return "0 MB"
	}
	if b < 10*mb {
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	}
	return fmt.Sprintf("%.0f MB", float64(b)/float64(mb))
}

func (v *View) xasrFields(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	tier := xasr.NormalizeTier(v.ASR.Model)
	tierMeta := xasr.TierInfo(tier)
	dl := s.XASRDownload
	tierSt := dl.Tiers[tier]
	downloadingThis := dl.ActiveTier == tier
	downloadingOther := dl.ActiveTier != "" && dl.ActiveTier != tier

	row(c, "xasr-mirror", func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "下载源（支持中国镜像）").FontSize(14).FontWeight(550).SingleLine()
			ui.Text(c, "自动优选优先使用 ~130 MB 量化加速包，异常时自动回退 ModelScope 魔搭与 HF-Mirror").FontSize(12).TextColor(pal.muted)
		})
		v.xasrMirrorSelect(c, dl.ActiveTier != "")
	})

	row(c, "xasr-model-status", func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "离线模型 · "+tierMeta.Short).FontSize(14).FontWeight(550).SingleLine()
				switch {
				case downloadingThis:
					badgeTxt := "下载中"
					if dl.Phase == "extracting" {
						badgeTxt = "解压校验中"
					}
					ui.Badge(c, badgeTxt).Background(pal.blueSoft).TextColor(pal.blue)
				case s.XASREngine.LoadingTier == tier:
					ui.Badge(c, "加载内存中…").Background(pal.orangeSoft).TextColor(pal.orange)
				case s.XASREngine.LoadedTier == tier:
					ui.Badge(c, "常驻就绪").Background(pal.greenSoft).TextColor(pal.green)
				case tierSt.Installed:
					ui.Badge(c, "已下载").Background(pal.badgeBlue).TextColor(pal.badgeBlueFg)
				default:
					ui.Badge(c, "未下载").Background(pal.orangeSoft).TextColor(pal.orange)
				}
			})

			switch {
			case downloadingThis:
				sub := fmt.Sprintf("%.0f%%", dl.Progress*100)
				if dl.ActiveMirror != "" {
					sub = dl.ActiveMirror + " · " + sub
				}
				if dl.TotalBytes > 0 {
					sub += fmt.Sprintf("（%s / %s）", formatModelBytes(dl.ReceivedBytes), formatModelBytes(dl.TotalBytes))
				} else if dl.ReceivedBytes > 0 {
					sub += fmt.Sprintf("（已下载 %s）", formatModelBytes(dl.ReceivedBytes))
				}
				ui.Text(c, sub).FontSize(12).TextColor(pal.muted).FontFeatures("tnum").SingleLine()
				ui.Progress(c, dl.Progress).Label("X-ASR 模型下载进度")
			case tierSt.Installed:
				kind := "FP32 全精度"
				if tierSt.Quantized {
					kind = "INT8 量化加速"
				}
				desc := fmt.Sprintf("占用 %s（%s）· %s", formatModelBytes(tierSt.TotalBytes), kind, tierMeta.Desc)
				if s.XASREngine.LoadedTier == tier {
					desc += " · 已常驻内存零冷启动"
				}
				ui.Text(c, desc).FontSize(12).TextColor(pal.muted)
			default:
				ui.Text(c, tierMeta.Desc+"；原生支持中英自由混说、标点与大小写，无需系统语音识别权限。").FontSize(12).TextColor(pal.muted)
			}
		})

		switch {
		case downloadingThis:
			if smallPill(c, "xasr-cancel-dl", "取消下载", pillSecondary, iconClose, false) && v.Actions.CancelXASR != nil {
				v.Actions.CancelXASR()
			}
		case tierSt.Installed:
			if smallPill(c, "xasr-delete-model", "删除模型", pillDanger, nil, s.SpeechActive) && v.Actions.DeleteXASR != nil {
				v.Actions.DeleteXASR(tier)
			}
		default:
			if smallPill(c, "xasr-download-model", "下载模型", pillPrimary, iconDownload, downloadingOther) && v.Actions.DownloadXASR != nil {
				v.Actions.DownloadXASR(tier)
			}
		}
	})

	row(c, "xasr-hotwords", func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "本地动态热词增强").FontSize(14).FontWeight(550).SingleLine()
			ui.Text(c, "将当前目标应用关联词与个人高频词（最多 30 个）注入离线流式解码器，全程在 Mac 本机运行不联网。").FontSize(12).TextColor(pal.muted)
		})
		hw := s.XASRHotwords
		if ui.Switch(c, &hw).Label("开启 X-ASR 本地动态热词增强").Changed() && v.Actions.SetXASRHotwords != nil {
			v.Actions.SetXASRHotwords(hw)
		}
	})

	if dl.Error != "" && dl.ErrorTier == tier && !downloadingThis {
		row(c, "xasr-dl-err", func() {
			ui.Text(c, dl.Error).FontSize(12.5).TextColor(pal.dangerText)
		})
	} else if s.XASREngine.Error != "" && tierSt.Installed {
		row(c, "xasr-eng-err", func() {
			ui.Text(c, s.XASREngine.Error).FontSize(12.5).TextColor(pal.dangerText)
		})
	}
}

func (v *View) xasrMirrorSelect(c *ui.Context, disabled bool) {
	pal := palOf(c)
	curID := xasr.NormalizeMirror(v.Snapshot.XASRMirror)
	current := xasr.Mirrors[0]
	for _, m := range xasr.Mirrors {
		if m.ID == curID {
			current = m
		}
	}
	id := current.ID
	sel := ui.SelectBase(c.Key("xasr-mirror-select"), &id)
	sel.Trigger.Height(34).PaddingX(14).Gap(10).Radius(999).Shrink(0).Border(1, pal.pillBorder).Label("选择模型下载镜像").
		Disabled(disabled).
		Background(pick(sel.Trigger.Hovered() && !disabled, pal.pillHover, pal.tile)).Children(func() {
		ui.Text(c, current.Label).FontSize(12.5).FontWeight(550).SingleLine()
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(pal.muted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(5).Gap(2).Radius(18).Background(pal.tile).Border(1, pal.cardBorder).Shadow(0, 10, 28, 0, pal.popoverShadow)
		for _, m := range xasr.Mirrors {
			item := sel.Item(m.ID).Height(32).PaddingX(12).Gap(8).Radius(12)
			if item.Highlighted() {
				item.Background(pal.segTrack)
			}
			item.Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(pick(m.ID == current.ID, pal.text, ui.Transparent))
				ui.Text(c, m.Label).FontSize(12.5).FontWeight(500).SingleLine()
			})
		}
	})
	if sel.Trigger.Changed() && v.Actions.SetXASRMirror != nil {
		v.Actions.SetXASRMirror(id)
	}
}
