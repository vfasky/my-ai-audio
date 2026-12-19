package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// HUD window metrics: the capsule sits at the bottom centre, with the
// preview of the text above it and room for the cancel button's tooltip.
const (
	HUDWidth  = 510
	HUDHeight = 172
	// previewTail is the runes of transcript the preview keeps, newest
	// last: about three lines of Chinese.
	previewTail = 90
	miniBars    = 11
	// tickerWidth is the line of the capsule that shows the words being
	// spoken; tickerTail the runes it lays out, more than ever fit.
	tickerWidth = 280
	tickerTail  = 60
)

// tailText keeps the newest max runes, as a dictation bar shows the words
// being spoken rather than the first ones.
func tailText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return "…" + string(r[len(r)-max:])
}

// miniLevels samples the mirrored waveform for the capsule's short bars.
func miniLevels(bins [32]float64) [miniBars]float32 {
	full := waveLevels(bins)
	var out [miniBars]float32
	mid, step := waveBars/2, 3
	for i := range out {
		out[i] = full[mid+(i-miniBars/2)*step]
	}
	return out
}

func drawMini(p *ui.Painter, r ui.Rect, bins [32]float64, phase string) {
	pal := palOfPainter(p)
	const pitch, bar = 3.375, 1.875
	x0 := r.X + (r.W-(miniBars-1)*pitch-bar)/2
	cy := r.Y + r.H/2
	live, working := isLive(phase), isWorking(phase) || phase == "finalizing"
	levels := miniLevels(bins)
	head := float32(-100)
	if working {
		p.AnimationFrame()
		const period = 1100 * time.Millisecond
		head = float32(p.Now().UnixNano()%int64(period))/float32(period)*(miniBars+4) - 2
	}
	mid := float32(miniBars / 2)
	for i := 0; i < miniBars; i++ {
		h, color := float32(bar), pal.idleDot
		switch {
		case live:
			h = max(bar, levels[i]*r.H)
			cool := pal.waveCoolDeep.Mix(pal.waveCool, 0.35+0.65*levels[i])
			warm := pal.wavePeakSoft.Mix(pal.wavePeak, 0.40+0.60*levels[i])
			center := max(0, 1-abs32(float32(i)-mid)/2.6)
			color = cool.Mix(warm, center*(0.45+0.55*levels[i]))
		case working:
			a := max(0, 1-abs32(float32(i)-head)/2.5)
			h = bar + a*7.5
			color = pal.waveCool.Mix(pal.wavePeak, a)
		}
		x := x0 + float32(i)*pitch
		p.Fill(ui.Rect{X: x, Y: cy - h/2, W: bar, H: h}, color, bar/2)
	}
}

// hudLine is what the capsule says in each phase while it shows no words;
// hudWords are the words.
func hudLine(s Snapshot) string {
	switch s.Phase {
	case "starting":
		return "正在准备…"
	case "recording", "tail":
		return "请说话…"
	case "finalizing":
		return "正在识别…"
	case "refining":
		return "AI 润色中…  可直接插入原文"
	}
	if msg := DisplayStatus(s.Status); msg != "" {
		return msg
	}
	return "等待语音"
}

// hudWords are what was recognized so far, which the capsule shows in
// place of its line while the user speaks and recognition finishes.
func hudWords(s Snapshot) string {
	switch s.Phase {
	case "recording", "tail", "finalizing":
		return s.Partial
	}
	return ""
}

// hudPreview is the text the preview above the capsule shows: while
// refinement runs, the ASR original that the confirm button would insert;
// while recording, the time left once the session nears its limit.
func hudPreview(s Snapshot) string {
	if s.Phase == "refining" {
		return s.Original
	}
	return limitNotice(s)
}

// limitWarning is how long before the limit the capsule starts counting.
const limitWarning = time.Minute

// limitNotice tells that a session nears its limit, or reached it and is
// being recognized.
func limitNotice(s Snapshot) string {
	if s.Limit <= 0 || !s.SpeechActive {
		return ""
	}
	switch {
	case s.Limited && (s.Phase == "tail" || s.Phase == "finalizing"):
		return "已到 " + FormatLimit(s.Limit) + "上限，已自动结束录音并识别"
	case !s.Limited && s.Phase == "recording":
		left := s.Limit - s.Meter.Duration()
		if left > limitWarning {
			return ""
		}
		secs := int((max(left, 0) + time.Second - 1) / time.Second)
		return fmt.Sprintf("还剩 %d 秒：到 %s会自动结束并识别", secs, FormatLimit(s.Limit))
	}
	return ""
}

// FormatLimit names a session limit, such as "30 分钟" or "3 分 50 秒".
func FormatLimit(d time.Duration) string {
	m, sec := int(d/time.Minute), int(d%time.Minute/time.Second)
	switch {
	case sec == 0:
		return fmt.Sprintf("%d 分钟", m)
	case m == 0:
		return fmt.Sprintf("%d 秒", sec)
	}
	return fmt.Sprintf("%d 分 %d 秒", m, sec)
}

// clock shows a duration as m:ss.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// learnedLine names the words a dictation added to the vocabulary.
func learnedLine(words []string) string {
	if len(words) == 0 {
		return ""
	}
	return "「" + strings.Join(words, "」「") + "」已加入词库"
}

// learned is the capsule after an insertion added new words: a check, the
// words, and a button that undoes it.
func (v *View) learned(c *ui.Context, words []string) {
	pal := palOf(c)
	ui.Row(c).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(10.5).Height(39).Padding(5.25, 5.25, 5.25, 12).Gap(9).
		Radius(19.5).Background(pal.hud).Border(1, pal.hudBorder).Shadow(0, 8, 22, 0, pal.popoverShadow).Children(func() {
		ui.Icon(c, iconCheck).Size(13.5, 13.5).TextColor(pal.green)
		ui.Text(c, learnedLine(words)).FontSize(12.5).FontWeight(500).SingleLine().MaxWidth(352.5).TextColor(pal.text)
		undo := ui.ButtonBase(c.Key("hud-undo-learn")).Height(28.5).PaddingX(12).Radius(14.25).Center().Label("撤销")
		undo.Background(pick(undo.Hovered(), pal.pillHover, pal.pill))
		undo.Children(func() { ui.Text(c, "撤销").FontSize(12).FontWeight(500).TextColor(pal.subtle).SingleLine() })
		if undo.Clicked() {
			v.Actions.UndoLearned()
		}
	})
}

// slide eases the shown width of the ticker toward the width of its words,
// so new words move in from the right edge rather than jump.
type slide struct {
	shown float32
	at    time.Time
}

// slideAfter: frames further apart than this start a new line, shown whole.
const slideAfter = time.Second

func (s *slide) step(w float32, now time.Time) float32 {
	dt := now.Sub(s.at)
	s.at = now
	if dt <= 0 || dt > slideAfter {
		s.shown = w
		return w
	}
	const tau = 70 * time.Millisecond
	s.shown += (w - s.shown) * float32(1-math.Exp(-float64(dt)/float64(tau)))
	if d := w - s.shown; d < 0.5 && d > -0.5 {
		s.shown = w
	}
	return s.shown
}

// ticker shows words on one line of fixed width: the newest at the right
// edge, sliding in as they arrive, the older scrolling out to the left
// under a fade.
func (v *View) ticker(c *ui.Context, words string) {
	text := tailText(words, tickerTail)
	ui.Box(c.Key("hud-ticker")).Size(tickerWidth, 19.5).Label(text).Draw(func(p *ui.Painter, r ui.Rect) {
		pal := palOfPainter(p)
		span := ui.Span{Text: text, Size: 12, Weight: 500, Color: pal.text}
		w, h := p.MeasureText(0, span)
		shown := v.slide.step(w, p.Now())
		if shown != w {
			p.AnimationFrame()
		}
		p.Clip(r, 0, func() {
			p.RichText(r.X+r.W-shown, r.Y+(r.H-h)/2, 0, span)
		})
		if shown > r.W {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: 24, H: r.H}, ui.LinearGradient{From: pal.hud, To: pal.hud.Alpha(0), Angle: 90}, 0)
		}
	})
}

// DrawHUD renders the floating dictation capsule. It shares the snapshot of
// the main window; the app shows its panel without taking the keyboard.
func (v *View) DrawHUD(c *ui.Context) {
	dark := resolveDark(v.Snapshot.Appearance, c.Theme().Dark)
	c.SetTheme(themeFor(dark))
	pal := paletteFor(dark)
	c.Root().Background(ui.Transparent)
	s := v.Snapshot
	ui.Box(c).Fill().Children(func() {
		if len(s.Learned) > 0 && !s.SpeechActive {
			v.learned(c, s.Learned)
			return
		}
		if text := hudPreview(s); text != "" {
			ui.Box(c).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(57).MaxWidth(HUDWidth-30).Padding(9, 15).
				Radius(18).Background(pal.hud).Border(1, pal.hudBorder).Shadow(0, 8, 22, 0, pal.popoverShadow).Children(func() {
				ui.Text(c, tailText(text, previewTail)).FontSize(13.5).LineHeight(1.45).MaxLines(3).TextColor(pal.text)
			})
		}
		capsule := ui.Row(c).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(10.5).Height(39).Padding(5.25).Gap(7.5).
			Radius(19.5).Background(pal.hud).Border(1, pal.hudBorder).Shadow(0, 8, 22, 0, pal.popoverShadow)
		capsule.Children(func() {
			cancel := ui.ButtonBase(c.Key("hud-cancel")).Size(28.5, 28.5).Radius(14.25).Center().Label("取消").Tooltip("取消  Esc").
				Border(1, pal.hudCancelBorder).TextColor(pal.subtle)
			cancel.Background(pick(cancel.Hovered(), pal.pillHover, pal.pill))
			cancel.Children(func() { ui.Icon(c, iconClose).Size(11.25, 11.25) })
			if cancel.Clicked() && s.SpeechActive {
				v.Actions.Cancel()
			}
			phase := s.Phase
			bins := s.Meter.Bins
			ui.Box(c).Size(40.5, 19.5).Draw(func(p *ui.Painter, r ui.Rect) { drawMini(p, r, bins, phase) })
			if words := hudWords(s); words != "" {
				v.ticker(c, words)
			} else {
				ui.Text(c, hudLine(s)).FontSize(11.25).FontWeight(500).SingleLine().MaxWidth(352.5).
					TextColor(pal.muted).PaddingX(1.5)
			}
			commit := ui.ButtonBase(c.Key("hud-commit")).Size(28.5, 28.5).Radius(14.25).Center().Label("立即插入原文").
				Tooltip("跳过 AI 润色，立即插入").Disabled(!s.CanCommit)
			if s.CanCommit {
				commit.Background(pick(commit.Hovered(), pal.primaryHover, pal.primaryBg)).TextColor(pal.primaryFg)
			} else {
				commit.Background(pal.pill).TextColor(pal.faint)
			}
			commit.Children(func() { ui.Icon(c, iconCheck).Size(12, 12) })
			if commit.Clicked() && s.CanCommit {
				v.Actions.Commit()
			}
		})
	})
}
