package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/firmware"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
	"github.com/vfasky/my-ai-audio/gui/internal/hotkey"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
)

const (
	rangeWeek = iota
	rangeToday
)

// dayBucket is one day of the 7-day dictation output chart.
type dayBucket struct {
	Label    string
	Chars    int
	Sessions int
	IsToday  bool
}

type recentEntryKey struct {
	id          uint64
	duration    int64
	updatedNano int64
	state       string
	text        string
}

type overviewCacheKey struct {
	period   int
	dayUnix  int64
	termsPtr *vocabulary.Term
	termsLen int
	histPtr  *history.Entry
	histLen  int
	recent   [3]recentEntryKey
}

type overviewCache struct {
	valid bool
	key   overviewCacheKey
	stats overviewStats
}

func (v *View) cachedOverviewStats(s Snapshot, period int, now time.Time) overviewStats {
	dayUnix := startOfDay(now.Local()).Unix()
	key := overviewCacheKey{
		period:   period,
		dayUnix:  dayUnix,
		termsPtr: unsafe.SliceData(s.Terms),
		termsLen: len(s.Terms),
		histPtr:  unsafe.SliceData(s.History),
		histLen:  len(s.History),
	}
	n := 0
	for i := range s.History {
		e := &s.History[i]
		if e.Empty() {
			continue
		}
		key.recent[n] = recentEntryKey{
			id:          e.ID,
			duration:    e.Duration,
			updatedNano: e.Updated.UnixNano(),
			state:       e.State,
			text:        e.Text(),
		}
		n++
		if n == len(key.recent) {
			break
		}
	}
	if v.overviewMemo.valid && v.overviewMemo.key == key {
		return v.overviewMemo.stats
	}
	stats := computeOverviewStats(s, period, now)
	v.overviewMemo = overviewCache{valid: true, key: key, stats: stats}
	return stats
}

// overviewStats summarizes real dictation results for the Overview screen.
type overviewStats struct {
	Days          [7]dayBucket
	PeakDay       int
	MaxDayChars   int
	Chars         int
	Sessions      int
	SpeakDuration time.Duration
	SavedDuration time.Duration
	DirectRate    int // -1 when Sessions == 0
	SpeedRatio    float64
	TermsTotal    int
	TermsAuto     int
	Recent        []history.Entry
}

// computeOverviewStats derives honest, verifiable results from real history
// entries and the current vocabulary. Only delivered (Inserted) entries count
// toward output volume and time saved.
func computeOverviewStats(s Snapshot, period int, now time.Time) overviewStats {
	if now.IsZero() {
		now = time.Now()
	}
	now = now.Local()
	todayStart := startOfDay(now)

	out := overviewStats{
		PeakDay:    -1,
		DirectRate: -1,
		TermsTotal: len(s.Terms),
	}
	for _, t := range s.Terms {
		if t.Source == "auto" || t.Source == "edit" {
			out.TermsAuto++
		}
	}

	for i := 0; i < 7; i++ {
		day := todayStart.AddDate(0, 0, i-6)
		lbl := weekdayShort(day.Weekday())
		if i == 6 {
			lbl = "今天"
		}
		out.Days[i] = dayBucket{Label: lbl, IsToday: i == 6}
	}

	directCount := 0
	for _, e := range s.History {
		if len(out.Recent) < 3 && !e.Empty() {
			out.Recent = append(out.Recent, e)
		}
		if e.State != history.Inserted {
			continue
		}
		chars := utf8.RuneCountInString(strings.TrimSpace(e.Text()))
		if chars == 0 {
			continue
		}
		et := e.Started.Local()
		dayDiff := calendarDayDiff(todayStart, startOfDay(et))
		if dayDiff >= 0 && dayDiff < 7 {
			idx := 6 - dayDiff
			out.Days[idx].Chars += chars
			out.Days[idx].Sessions++
		}
		inRange := dayDiff >= 0 && dayDiff < 7
		if period == rangeToday {
			inRange = dayDiff == 0
		}
		if !inRange {
			continue
		}
		out.Chars += chars
		out.Sessions++
		if e.Duration > 0 {
			out.SpeakDuration += time.Duration(e.Duration) * time.Millisecond
		}
		if !strings.HasPrefix(e.Reason, "clipboard") {
			directCount++
		}
	}

	for i, d := range out.Days {
		if d.Chars > out.MaxDayChars {
			out.MaxDayChars = d.Chars
			out.PeakDay = i
		} else if d.Chars > 0 && d.Chars == out.MaxDayChars {
			// Ties prefer the more recent day.
			out.PeakDay = i
		}
	}
	if period == rangeToday && out.Days[6].Chars > 0 {
		out.PeakDay = 6
	}

	// Conservative manual typing baseline: 60 chars/min (1 char/sec).
	typingDur := time.Duration(out.Chars) * time.Second
	if typingDur > out.SpeakDuration {
		out.SavedDuration = typingDur - out.SpeakDuration
	}
	if out.Sessions > 0 {
		out.DirectRate = directCount * 100 / out.Sessions
	}
	if out.SpeakDuration >= 5*time.Second && out.Chars >= 15 {
		out.SpeedRatio = typingDur.Seconds() / out.SpeakDuration.Seconds()
	}
	return out
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func calendarDayDiff(todayStart, otherStart time.Time) int {
	return int(todayStart.Sub(otherStart).Hours()+12) / 24
}

func weekdayShort(w time.Weekday) string {
	switch w {
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return "周日"
	}
}

func formatInt(n int) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatSavedDuration(d time.Duration) string {
	if d <= 0 {
		return "0 分钟"
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", max(1, int(d/time.Second)))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", int(d/time.Minute))
	}
	return fmt.Sprintf("%.1f 小时", d.Hours())
}

func formatSpeakDuration(d time.Duration) string {
	if d <= 0 {
		return "0 秒"
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", max(1, int(d/time.Second)))
	}
	if d < time.Hour {
		m := int(d / time.Minute)
		sec := int((d % time.Minute) / time.Second)
		if sec == 0 {
			return fmt.Sprintf("%d 分钟", m)
		}
		return fmt.Sprintf("%d 分 %d 秒", m, sec)
	}
	h := int(d / time.Hour)
	m := int((d % time.Hour) / time.Minute)
	return fmt.Sprintf("%d 小时 %d 分", h, m)
}

func hotkeyDisplayLabel(raw string) string {
	cur := hotkey.Normalize(raw)
	if !hotkey.Enabled(cur) {
		return "已关闭"
	}
	for _, ch := range hotkey.Choices {
		if ch.ID == cur {
			return ch.Label
		}
	}
	if m, ok := hotkey.Parse(cur); ok {
		var syms []string
		for _, k := range hotkey.Keys {
			if m&k.Mod != 0 {
				syms = append(syms, k.Symbol)
			}
		}
		if len(syms) > 0 {
			return strings.Join(syms, " + ")
		}
	}
	return cur
}

func activeEngineTag(s Snapshot) string {
	if s.ASR.Online() {
		return s.ASR.Provider()
	}
	if s.ASR.IsXASR() {
		return "X-ASR 本地离线"
	}
	return "Apple 本地"
}

// overview is the home page ("首屏交账"): leads with verifiable dictation
// results, a 7-day trend chart (seamlessly taking over with live audio waves
// during a session), a 2x2 KPI bento grid with the signature warm-peach hero
// card, dual-channel readiness, and clickable recent deliveries.
func (v *View) overview(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	now := s.Now
	if now.IsZero() {
		now = time.Now()
	}
	stats := v.cachedOverviewStats(s, v.overviewRange, now)
	live, working := isLive(s.Phase), isWorking(s.Phase)

	// Top period filter pills + dual-channel readiness chips.
	ui.Row(c).Gap(10).Wrap().GapY(10).Children(func() {
		if filterPill(c, "range-today", "今日", v.overviewRange == rangeToday, nil, "") {
			v.overviewRange = rangeToday
		}
		if filterPill(c, "range-week", "近 7 天", v.overviewRange == rangeWeek, nil, "") {
			v.overviewRange = rangeWeek
		}
		ui.Box(c).Grow(1).MinWidth(12)
		v.channelChips(c)
	})

	// Contextual 1-click fix callouts (hidden when everything is healthy).
	if missing := missingPermissions(s); len(missing) > 0 {
		v.permissionBanner(c, missing)
	} else if s.ASR.IsXASR() && !s.SpeechActive && !s.XASRDownload.Tiers[xasr.NormalizeTier(s.ASR.Model)].Installed {
		dl := s.XASRDownload
		tier := xasr.NormalizeTier(s.ASR.Model)
		ui.Row(c.Key("xasr-download-banner")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconDownload).Size(16, 16).TextColor(pal.orange)
			msg := "已选择 X-ASR 本地离线识别，下载离线模型后即可开口使用（支持国内镜像加速）。"
			btnLbl := "前往下载"
			if dl.ActiveTier == tier {
				msg = fmt.Sprintf("正在下载 X-ASR 离线模型（%.0f%%），下载完成后自动常驻就绪。", dl.Progress*100)
				btnLbl = "查看进度"
			}
			ui.Text(c, msg).FontSize(13).TextColor(pal.warnText).Grow(1)
			if smallPill(c, "goto-xasr-dl", btnLbl, pillPrimary, nil, false) {
				v.openSettings(settingsAITab)
			}
		})
	} else if _, model := modelStatus(s.Model); model == modelFailed && !s.SpeechActive && s.ASR.UsesAppleSpeech() {
		ui.Row(c.Key("model-retry-banner")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconWarn).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, "中文语音模型不可用，请重试准备或切换在线识别。").FontSize(13).TextColor(pal.warnText).Grow(1)
			if smallPill(c, "warmup", "重新准备语音模型", pillPrimary, nil, false) {
				v.Actions.Warmup()
			}
		})
	} else if firmware.NeedsUpdate(s.Firmware, s.BundledFirmware) {
		ui.Row(c.Key("fw-update-banner")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.card).Border(1, pal.cardBorder).Children(func() {
			ui.Icon(c, iconChip).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, fmt.Sprintf("检测到新固件 %s（当前 %s），可随时一键升级。", s.BundledFirmware, s.Firmware)).
				FontSize(13).TextColor(pal.subtle).Grow(1)
			if smallPill(c, "goto-fw", "前往升级", pillPrimary, nil, false) {
				v.openSettings(settingsDeviceTab)
			}
		})
	}

	// Main 2-column Bento row: Left = Trend / Live Dictation card, Right = 2x2 ROI KPI Tray.
	ui.Row(c).Gap(18).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(11).Basis(0).MinWidth(0).Children(func() {
			if live || working {
				v.liveVoiceCard(c, live, working)
			} else {
				v.trendCard(c, stats)
			}
		})
		ui.Column(c).Grow(10).Basis(0).MinWidth(0).Children(func() {
			v.kpiBentoTray(c, stats)
		})
	})

	// Live or just-finished transcript snippet when active/present and not yet tucked away.
	if (live || working) && (s.Partial != "" || s.Original != "" || s.Refined != "") {
		group(c, "transcript", "实时转写", nil, func() {
			for _, pair := range [][2]string{{"实时", s.Partial}, {"原文", s.Original}, {"润色", s.Refined}} {
				if pair[1] == "" {
					continue
				}
				row(c, pair[0], func() {
					ui.Text(c, pair[0]).FontSize(13).TextColor(pal.muted).Width(48).Shrink(0).AlignSelf(ui.Start)
					ui.Text(c, pair[1]).FontSize(14).LineHeight(1.5).MaxLines(8).Grow(1).Selectable()
				})
			}
		})
	}

	// Quick-connect card only when nearby badges were found and none is connected yet.
	if !isConnected(s.Phase) && len(s.Devices) > 0 {
		v.quickDevicesCard(c)
	}

	// Recent verifiable deliveries (or clean quick-start guide when 0 records).
	v.recentDeliveriesCard(c, stats, now)
}

// channelChips renders the dual-channel fallback status pills (hardware badge
// + Mac hotkey) so users immediately know either channel can dictate at once.
func (v *View) channelChips(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot

	// Badge channel chip.
	badgeDot := pal.faint
	badgeText := "工牌未连接"
	switch {
	case s.Install.Busy():
		badgeDot, badgeText = pal.orange, "固件安装中"
	case s.Ready || isConnected(s.Phase):
		badgeDot, badgeText = pal.green, v.deviceName()
	case s.Selected != "":
		badgeDot, badgeText = pal.orange, "工牌待连"
	}
	b1 := ui.ButtonBase(c.Key("chip-badge")).Height(34).PaddingX(13).Gap(7).Radius(17).Shrink(0).
		Background(pal.pill).Border(1, pal.cardBorder).Shadow(0, 4, 12, 0, pal.tileShadow).Label(badgeText)
	if b1.Hovered() {
		b1.Background(pal.pillHover)
	}
	b1.Children(func() {
		statusDot(c, badgeDot)
		ui.Text(c, badgeText).FontSize(12.5).FontWeight(500).TextColor(pal.subtle).SingleLine().MaxWidth(150)
	})
	if b1.Clicked() {
		v.openSettings(settingsDeviceTab)
	}

	// Mac microphone hotkey fallback chip.
	hkOn := hotkey.Enabled(hotkey.Normalize(s.Hotkey))
	hkLabel := "Mac 热键 · " + hotkeyDisplayLabel(s.Hotkey)
	b2 := ui.ButtonBase(c.Key("chip-hotkey")).Height(34).PaddingX(13).Gap(7).Radius(17).Shrink(0).
		Background(pal.pill).Border(1, pal.cardBorder).Shadow(0, 4, 12, 0, pal.tileShadow).Label(hkLabel)
	if b2.Hovered() {
		b2.Background(pal.pillHover)
	}
	b2.Children(func() {
		statusDot(c, pick(hkOn, pal.green, pal.faint))
		ui.Text(c, hkLabel).FontSize(12.5).FontWeight(500).TextColor(pal.subtle).SingleLine()
	})
	if b2.Clicked() {
		v.openSettings(settingsGeneralTab)
	}
}

// liveVoiceCard replaces the trend chart in-place during recording/processing
// so live dictation has zero UI jump or breakpoint.
func (v *View) liveVoiceCard(c *ui.Context, live, working bool) {
	pal := palOf(c)
	s := v.Snapshot
	elapsed := clock(s.Meter.Duration())
	if live && s.Limit > 0 {
		elapsed += " / " + clock(s.Limit)
	}
	ui.Column(c).Grow(1).Background(pal.card).Radius(28).Border(1, pal.cardBorder).
		Shadow(0, 12, 32, 0, pal.cardShadow).Padding(22, 24).Gap(18).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			circleBadge(c, iconWave, pal.orange)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, v.deviceName()).FontSize(16.5).FontWeight(600).SingleLine()
				ui.Text(c, phaseLabel(s.Phase)).FontSize(12.5).TextColor(pal.muted).SingleLine()
			})
			ui.Row(c).Height(30).PaddingX(13).Gap(6).Radius(15).Background(pal.blue).Shrink(0).Children(func() {
				statusDot(c, ui.Hex("#FFFFFF"))
				ui.Text(c, elapsed).FontSize(12.5).FontWeight(600).FontFeatures("tnum").TextColor(ui.Hex("#FFFFFF")).SingleLine()
			})
		})
		meter := s.Meter
		if working {
			well(c, true, func(p *ui.Painter, r ui.Rect) { drawPulse(p, r, true) })
		} else {
			well(c, true, func(p *ui.Painter, r ui.Rect) { drawWave(p, r, meter.Bins, true) })
		}
		ui.Row(c).Justify(ui.Center).Children(func() {
			if pill(c, "cancel", "取消本次语音", pillSecondary, iconClose, nil, false) {
				v.Actions.Cancel()
			}
		})
	})
}

// trendCard is the signature left hero card: 7-day rounded periwinkle bars
// with a diagonal-striped warm-peach peak bar, floating bubble, and bottom ROI
// headline with royal-blue efficiency pill.
func (v *View) trendCard(c *ui.Context, stats overviewStats) {
	pal := palOf(c)
	s := v.Snapshot
	ui.Column(c).Grow(1).Background(pal.card).Radius(28).Border(1, pal.cardBorder).
		Shadow(0, 12, 32, 0, pal.cardShadow).Padding(22, 24).Gap(16).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			circleBadge(c, iconBarChart, pal.text)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "语音产出").FontSize(16).FontWeight(600).SingleLine()
				ui.Text(c, "近 7 天已交付字数").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			engBtn := ui.ButtonBase(c.Key("engine-tag")).Height(28).PaddingX(11).Radius(14).
				Background(pal.tile).Border(1, pal.pillBorder).Shrink(0).Label(activeEngineTag(s))
			if engBtn.Hovered() {
				engBtn.Background(pal.pillHover)
			}
			engBtn.Children(func() {
				ui.Text(c, activeEngineTag(s)).FontSize(11.5).FontWeight(500).TextColor(pal.subtle).SingleLine()
			})
			if engBtn.Clicked() {
				v.openSettings(settingsAITab)
			}
		})

		// 7-day bar chart canvas (with gentle onboarding cue when zero data).
		ui.Box(c.Key("trend-chart")).Height(168).FillWidth().Children(func() {
			chartStats := stats
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				drawOverviewBars(p, r, chartStats)
			})
			if stats.MaxDayChars == 0 {
				hint := "开口说第一句话，产出曲线会自动呈现"
				if hotkey.Enabled(hotkey.Normalize(s.Hotkey)) {
					hint = "按住 " + hotkeyDisplayLabel(s.Hotkey) + " 或按下工牌说话，产出自动记录"
				}
				ui.Row(c).Attach(ui.AnchorCenter, ui.AnchorCenter).Padding(8, 14).Radius(16).
					Background(pal.tile).Border(1, pal.cardBorder).Shadow(0, 6, 18, 0, pal.tileShadow).Children(func() {
					ui.Text(c, hint).FontSize(12).FontWeight(500).TextColor(pal.subtle).SingleLine()
				})
			}
		})

		ui.Box(c).Height(1).FillWidth().Background(pal.hairline)

		// Bottom ROI headline row (mirrors reference Total Revenue + blue pill + arrow).
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				caption := "近 7 天累计交付"
				if v.overviewRange == rangeToday {
					caption = "今日累计交付"
				}
				ui.Text(c, caption).FontSize(12).TextColor(pal.muted).SingleLine()
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, formatInt(stats.Chars)+" 字").FontSize(26).FontWeight(650).FontFeatures("tnum").SingleLine()
					badgeLabel := "双通道就绪"
					if stats.SpeedRatio >= 1.2 {
						badgeLabel = fmt.Sprintf("效率 ×%.1f", stats.SpeedRatio)
					} else if stats.DirectRate >= 0 {
						badgeLabel = fmt.Sprintf("直插 %d%%", stats.DirectRate)
					}
					ui.Row(c).Height(26).PaddingX(11).Gap(4).Radius(13).Background(pal.blue).Shrink(0).Children(func() {
						ui.Icon(c, iconTrend).Size(12, 12).TextColor(ui.Hex("#FFFFFF"))
						ui.Text(c, badgeLabel).FontSize(11.5).FontWeight(600).FontFeatures("tnum").TextColor(ui.Hex("#FFFFFF")).SingleLine()
					})
				})
			})
			if circleButton(c, "trend-to-history", "查看全部交付记录", "前往记录页核对明细", iconArrow, false) {
				v.Page = HistoryPage
			}
		})
	})
}

// drawOverviewBars paints 7 rounded pill bars: soft periwinkle for standard
// days and diagonal-striped warm peach with a floating value pill for the peak.
func drawOverviewBars(p *ui.Painter, r ui.Rect, stats overviewStats) {
	pal := palOfPainter(p)
	if r.W <= 40 || r.H <= 60 {
		return
	}
	const (
		n         = 7
		topPad    = float32(30) // room for the floating peak pill
		bottomPad = float32(24) // room for weekday labels
		minBarH   = float32(14)
	)
	chartTop := r.Y + topPad
	chartBottom := r.Y + r.H - bottomPad
	chartH := max(24, chartBottom-chartTop)

	slotW := r.W / n
	barW := min(float32(38), max(float32(20), slotW*0.58))
	radius := barW / 2

	emptyHeights := [7]float32{0.44, 0.58, 0.40, 0.68, 0.54, 0.76, 0.48}

	for i, d := range stats.Days {
		cx := r.X + slotW*(float32(i)+0.5)
		x := cx - barW/2
		isPeak := stats.MaxDayChars > 0 && i == stats.PeakDay

		var barH float32
		if stats.MaxDayChars == 0 {
			barH = chartH * emptyHeights[i]
		} else if d.Chars == 0 {
			barH = minBarH
		} else {
			ratio := float32(d.Chars) / float32(stats.MaxDayChars)
			barH = max(minBarH+10, ratio*chartH)
		}
		barRect := ui.Rect{X: x, Y: chartBottom - barH, W: barW, H: barH}
		barRad := min(radius, barH/2)

		switch {
		case stats.MaxDayChars == 0:
			p.Fill(barRect, pal.barEmpty, barRad)
		case isPeak:
			p.FillGradient(barRect, ui.LinearGradient{
				From:  pal.barPeakTop,
				To:    pal.barPeakBottom,
				Angle: 180,
				Oklab: true,
			}, barRad)
			// 45-degree diagonal luminous stripes clipped to the rounded bar.
			p.Clip(barRect, barRad, func() {
				const step = float32(11)
				for offset := -barRect.H; offset < barRect.W+barRect.H; offset += step {
					p.StrokePolyline([][2]float32{
						{barRect.X + offset, barRect.Y + barRect.H},
						{barRect.X + offset + barRect.H, barRect.Y},
					}, 4.2, pal.barStripe)
				}
			})
			// Floating warm-peach value bubble above the peak bar.
			valStr := formatInt(d.Chars)
			span := ui.Span{Text: valStr, Size: 11, Weight: 650, Color: pal.barBubbleFg, Features: "tnum"}
			tw, th := p.MeasureText(0, span)
			bw := tw + 14
			bh := max(float32(22), th+7)
			bx := max(r.X, min(r.X+r.W-bw, cx-bw/2))
			by := max(r.Y, barRect.Y-bh-5)
			p.Fill(ui.Rect{X: bx, Y: by, W: bw, H: bh}, pal.barBubbleBg, bh/2)
			p.RichText(bx+(bw-tw)/2, by+(bh-th)/2, 0, span)
		default:
			p.FillGradient(barRect, ui.LinearGradient{
				From:  pal.barCoolTop,
				To:    pal.barCoolBottom,
				Angle: 180,
				Oklab: true,
			}, barRad)
		}

		// Weekday label beneath each bar.
		lblColor := pal.muted
		lblWeight := 450
		if isPeak || (stats.MaxDayChars == 0 && d.IsToday) {
			lblColor = pal.text
			lblWeight = 650
		}
		lspan := ui.Span{Text: d.Label, Size: 11.5, Weight: lblWeight, Color: lblColor}
		lw, lh := p.MeasureText(0, lspan)
		p.RichText(cx-lw/2, chartBottom+(bottomPad-lh)/2+2, 0, lspan)
	}
}

// kpiBentoTray renders the double-layered frosted glass tray containing the
// 2x2 result KPI tiles, with the signature warm-peach top-gradient hero card.
func (v *View) kpiBentoTray(c *ui.Context, stats overviewStats) {
	pal := palOf(c)
	avgSub := "等待首条交付"
	if stats.Sessions > 0 {
		avgSub = fmt.Sprintf("平均 %s 字 / 次", formatInt(stats.Chars/stats.Sessions))
	}
	speakSub := "随时按热键或工牌"
	if stats.SpeakDuration > 0 {
		speakSub = "语音时长 " + formatSpeakDuration(stats.SpeakDuration)
	}
	vocabSub := "自动学会新词已关闭"
	if v.Snapshot.Learn {
		if stats.TermsAuto > 0 {
			vocabSub = fmt.Sprintf("已自动学会 %d 词", stats.TermsAuto)
		} else {
			vocabSub = "自动学习已开启"
		}
	}

	ui.Column(c).Grow(1).Background(pal.tray).Radius(28).Border(1, pal.trayBorder).
		Shadow(0, 12, 32, 0, pal.cardShadow).Padding(12).Gap(10).Children(func() {
		ui.Row(c).Grow(1).Gap(10).AlignItems(ui.Stretch).Children(func() {
			if kpiTile(c, "kpi-chars", iconCaption, "语音输出", formatInt(stats.Chars), "字", avgSub, false) {
				v.Page = HistoryPage
			}
			if kpiTile(c, "kpi-sessions", iconCheck, "完成听写", fmt.Sprint(stats.Sessions), "次", speakSub, false) {
				v.Page = HistoryPage
			}
		})
		ui.Row(c).Grow(1).Gap(10).AlignItems(ui.Stretch).Children(func() {
			if kpiTile(c, "kpi-saved", iconSparkle, "节省打字", formatSavedDuration(stats.SavedDuration), "", "按 60 字/分手打估算", true) {
				v.Page = HistoryPage
			}
			if kpiTile(c, "kpi-vocab", iconBook, "专属词库", fmt.Sprint(stats.TermsTotal), "词", vocabSub, false) {
				v.Page = VocabularyPage
			}
		})
	})
}

func kpiTile(c *ui.Context, key string, glyph *ui.SVG, title, value, unit, sub string, heroPeach bool) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinHeight(124).Padding(16, 18).Radius(22).
		AlignItems(ui.Stretch).Label(title + " " + value + unit)
	if heroPeach {
		b.LinearGradient(ui.LinearGradient{
			From:  pal.peachTop,
			To:    pal.peachBottom,
			Angle: 180,
			Oklab: true,
		}).Border(1, pal.peachBorder)
	} else {
		b.Background(pick(b.Hovered(), pal.pillHover, pal.tile)).Border(1, pal.tileBorder)
	}
	b.Shadow(0, 6, 18, 0, pal.tileShadow).Children(func() {
		ui.Column(c).Grow(1).Gap(10).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				smallCircleBadge(c, glyph, pick(heroPeach, pal.orange, pal.text))
				ui.Text(c, title).FontSize(12.5).FontWeight(550).TextColor(pal.subtle).SingleLine().Grow(1)
			})
			ui.Box(c).Grow(1)
			ui.Row(c).Gap(5).AlignItems(ui.End).Children(func() {
				ui.Text(c, value).FontSize(26).FontWeight(650).FontFeatures("tnum").TextColor(pal.text).SingleLine()
				if unit != "" {
					ui.Text(c, unit).FontSize(13).FontWeight(500).TextColor(pal.muted).Margin(0, 0, 3, 0).SingleLine()
				}
			})
			ui.Text(c, sub).FontSize(11.5).TextColor(pal.muted).SingleLine()
		})
	})
	return b.Clicked()
}

// quickDevicesCard appears on Overview only when the user scanned and nearby
// badges were discovered while none is connected yet.
func (v *View) quickDevicesCard(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	group(c, "quick-devices", "发现附近工牌", func() {
		if smallPill(c, "quick-rescan", "重新扫描", pillGhost, nil, s.Install.Busy()) {
			v.Actions.Scan()
		}
	}, func() {
		for _, d := range s.Devices {
			row(c, "quick-ble-"+d.ID, func() {
				selected := d.ID == s.Selected
				pastelBadge(c, iconBolt, pick(selected, pal.badgePeach, pal.badgeBlue), pick(selected, pal.badgePeachFg, pal.badgeBlueFg))
				ui.Text(c, DisplayDeviceName(fallback(d.Name, "FoloToy AI Passport"))).FontSize(14).FontWeight(550).SingleLine().Grow(1).MinWidth(0)
				if selected {
					ui.Badge(c, "已选择").Background(pal.greenSoft).TextColor(pal.green)
				} else if smallPill(c, "connect", "连接", pillPrimary, nil, s.Install.Busy()) {
					v.Actions.Select(d.ID)
				}
			})
		}
	})
}

// recentDeliveriesCard shows the 4 newest verifiable dictations in the
// reference's pastel-icon list style, or a clean 1-step start card when empty.
func (v *View) recentDeliveriesCard(c *ui.Context, stats overviewStats, now time.Time) {
	pal := palOf(c)
	s := v.Snapshot

	if len(stats.Recent) == 0 {
		group(c, "quickstart", "开始你的第一句听写", nil, func() {
			row(c, "start-mic", func() {
				pastelBadge(c, iconMic, pal.badgePeach, pal.badgePeachFg)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "用 Mac 麦克风立刻试一句").FontSize(14).FontWeight(550).SingleLine()
					desc := "按住 " + hotkeyDisplayLabel(s.Hotkey) + " 说话，松开即自动识别并插入当前光标"
					if !hotkey.Enabled(hotkey.Normalize(s.Hotkey)) {
						desc = "当前快捷键已关闭，开启后随时可用电脑麦克风兜底说话"
					}
					ui.Text(c, desc).FontSize(12).TextColor(pal.muted).SingleLine()
				})
				if !hotkey.Enabled(hotkey.Normalize(s.Hotkey)) {
					if smallPill(c, "enable-hk", "去开启", pillSecondary, nil, false) {
						v.openSettings(settingsGeneralTab)
					}
				} else {
					ui.Row(c).Height(26).PaddingX(10).Radius(13).Background(pal.greenSoft).Shrink(0).Children(func() {
						ui.Text(c, hotkeyDisplayLabel(s.Hotkey)).FontSize(12).FontWeight(600).TextColor(pal.green).SingleLine()
					})
				}
			})
			row(c, "start-badge", func() {
				pastelBadge(c, iconBolt, pal.badgeYellow, pal.badgeYellowFg)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, pick2(isConnected(s.Phase), "蓝牙工牌已就绪 · "+v.deviceName(), "连接随身蓝牙工牌")).FontSize(14).FontWeight(550).SingleLine()
					ui.Text(c, pick2(isConnected(s.Phase), "按住工牌上键说话，松开自动成文", "靠近工牌后点击扫描，一次配对自动重连")).FontSize(12).TextColor(pal.muted).SingleLine()
				})
				if !isConnected(s.Phase) {
					lbl := pick2(s.Selected == "", "扫描附近设备", "重新扫描")
					if smallPill(c, "scan", lbl, pillPrimary, nil, s.Install.Busy()) {
						v.Actions.Scan()
					}
				} else {
					ui.Row(c).Height(26).PaddingX(10).Radius(13).Background(pal.greenSoft).Shrink(0).Children(func() {
						ui.Text(c, "已连接").FontSize(12).FontWeight(600).TextColor(pal.green).SingleLine()
					})
				}
			})
		})
		return
	}

	group(c, "recent-deliveries", "最近交付", func() {
		ui.Text(c, "点击词条可纠错").FontSize(12).TextColor(pal.muted).SingleLine()
		if smallPill(c, "all-history", "查看全部", pillGhost, nil, false) {
			v.Page = HistoryPage
		}
	}, func() {
		for idx, e := range stats.Recent {
			e := e
			row(c, fmt.Sprintf("recent-%d", e.ID), func() {
				ui.Text(c, fmt.Sprintf("%02d", idx+1)).FontSize(12.5).FontWeight(500).FontFeatures("tnum").
					TextColor(pal.faint).Width(22).Shrink(0)
				badgeGlyph, bg, fg := deliveryBadge(pal, e.Source, idx)
				pastelBadge(c, badgeGlyph, bg, fg)
				chars := utf8.RuneCountInString(strings.TrimSpace(e.Text()))
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					v.correctableText(c, "ov", e, true, 2)
					meta := fmt.Sprintf("%s · %s · %s · %d 字",
						HistoryWhen(e.Started, now),
						clock(time.Duration(e.Duration)*time.Millisecond),
						historySource(e.Source),
						chars,
					)
					openBtn := ui.ButtonBase(c.Key("open")).AlignSelf(ui.Start).Radius(6).
						Label(meta).Tooltip("前往记录页查看详情")
					openBtn.Children(func() {
						ui.Text(c, meta).FontSize(12).TextColor(pick(openBtn.Hovered(), pal.subtle, pal.muted)).SingleLine()
					})
					if openBtn.Clicked() {
						v.historyOpen = e.ID
						v.Page = HistoryPage
					}
				})
				state, sfg, sbg := historyState(pal, e)
				ui.Row(c).Height(24).PaddingX(10).Gap(5).Radius(12).Background(sbg).Shrink(0).Children(func() {
					statusDot(c, sfg)
					ui.Text(c, state).FontSize(11.5).FontWeight(600).TextColor(sfg).SingleLine()
				})
				if v.historyCorrected == e.ID {
					ui.Text(c, "已纠正").FontSize(12).FontWeight(550).TextColor(pal.green).SingleLine()
				} else if v.historyCopied == e.ID {
					ui.Text(c, "已复制").FontSize(12).FontWeight(550).TextColor(pal.green).SingleLine()
				}
				if smallPill(c, "copy", "复制", pillSecondary, iconCopy, false) {
					c.WriteClipboard(e.Text())
					v.historyCopied = e.ID
					v.historyCorrected = 0
				}
			})
		}
	})
}

func deliveryBadge(pal *palette, source string, idx int) (*ui.SVG, ui.Color, ui.Color) {
	if source == "hotkey" {
		if idx%2 == 1 {
			return iconMic, pal.badgePink, pal.badgePinkFg
		}
		return iconMic, pal.badgeBlue, pal.badgeBlueFg
	}
	if idx%2 == 1 {
		return iconBolt, pal.badgePeach, pal.badgePeachFg
	}
	return iconBolt, pal.badgeYellow, pal.badgeYellowFg
}
