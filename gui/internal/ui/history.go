package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
)

// Pages by index: four parallel top-level destinations in the floating dock,
// plus PermissionsPage as a focused first-run onboarding / deep-link route.
const (
	VoicePage = iota
	HistoryPage
	VocabularyPage
	SettingsPage
	PermissionsPage
)

const (
	historyFilterAll = iota
	historyFilterInserted
	historyFilterIssues
)

// historyStep is how many entries the history page lists at a time.
const historyStep = 50

var (
	iconClock = icon(`<circle cx="8" cy="8" r="6.2"/><path d="M8 4.6V8l2.4 1.6"/>`)
	iconCopy  = icon(`<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5"/>`)
)

// historyState is the label, foreground and soft pill background of an entry's state.
func historyState(pal *palette, e history.Entry) (string, ui.Color, ui.Color) {
	switch e.State {
	case history.Recording:
		return "进行中", pal.orange, pal.orangeSoft
	case history.Inserted:
		if strings.HasPrefix(e.Reason, "clipboard") {
			return "在剪贴板", pal.orange, pal.orangeSoft
		}
		return "已插入", pal.green, pal.greenSoft
	case history.Cancelled:
		return "已取消", pal.muted, pal.segTrack
	}
	return "未完成", pal.dangerText, pal.redSoft
}

// historySource names where the audio came from.
func historySource(s string) string {
	if s == "hotkey" {
		return "Mac 麦克风"
	}
	return "工牌"
}

// HistoryWhen tells when an entry started, relative to now.
func HistoryWhen(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	_, m1, d1 := t.Date()
	switch {
	case sameDay(t, now):
		return "今天 " + t.Format("15:04")
	case sameDay(t.AddDate(0, 0, 1), now):
		return "昨天 " + t.Format("15:04")
	}
	return fmt.Sprintf("%d月%d日 %s", m1, d1, t.Format("15:04"))
}

// historyReason explains how an entry that did not insert ended.
func historyReason(e history.Entry) string {
	switch {
	case e.State == history.Inserted && strings.HasPrefix(e.Reason, "clipboard"):
		return "没有直接插入，文字留在了剪贴板。"
	case e.State == history.Inserted, e.Reason == "":
		return ""
	}
	return e.Reason
}

// matches reports whether e holds query, ignoring case.
func matches(e history.Entry, query string) bool {
	return e.ContainsFold(query)
}

func matchesFilter(e history.Entry, filter int) bool {
	switch filter {
	case historyFilterInserted:
		return e.State == history.Inserted && !strings.HasPrefix(e.Reason, "clipboard")
	case historyFilterIssues:
		return e.State != history.Inserted || strings.HasPrefix(e.Reason, "clipboard")
	default:
		return true
	}
}

// history lists the dictations of the last days, newest first, so that what
// was said can be verified, compared against the original transcript, and copied.
func (v *View) history(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot

	// Top filter pills + search + safe clear action.
	ui.Row(c).Gap(10).Wrap().GapY(10).Children(func() {
		if filterPill(c, "hf-all", "全部", v.historyFilter == historyFilterAll, nil, "") {
			v.historyFilter = historyFilterAll
		}
		if filterPill(c, "hf-inserted", "已插入", v.historyFilter == historyFilterInserted, nil, "") {
			v.historyFilter = historyFilterInserted
		}
		if filterPill(c, "hf-issues", "待找回", v.historyFilter == historyFilterIssues, nil, "") {
			v.historyFilter = historyFilterIssues
		}
		ui.Box(c).Grow(1).MinWidth(8)
		ui.TextInput(c, &v.historyQuery).Placeholder("搜索文字").Width(220).Label("搜索历史记录")
		if v.historyConfirm {
			if smallPill(c, "history-clear-cancel", "取消", pillGhost, nil, false) {
				v.historyConfirm = false
			}
			if smallPill(c, "history-clear-confirm", "确认清空", pillDanger, nil, false) {
				v.historyConfirm = false
				v.historyOpen = 0
				v.Actions.ClearHistory()
			}
		} else if smallPill(c, "history-clear", "全部清空", pillGhost, nil, len(s.History) == 0) {
			v.historyConfirm = true
		}
	})

	query := strings.ToLower(strings.TrimSpace(v.historyQuery))
	shown := max(v.historyShown, historyStep)
	var list []history.Entry
	more := false
	for _, e := range s.History {
		if !matchesFilter(e, v.historyFilter) || !matches(e, query) {
			continue
		}
		if len(list) == shown {
			more = true
			break
		}
		list = append(list, e)
	}

	retentionDays := int(history.Retention / (24 * time.Hour))
	group(c, "history", fmt.Sprintf("交付记录 · %d 条", len(list)), func() {
		ui.Text(c, fmt.Sprintf("仅存本机文字，保留 %d 天，不保存音频", retentionDays)).FontSize(12).TextColor(pal.muted).SingleLine()
	}, func() {
		if len(list) == 0 {
			row(c, "history-none", func() {
				msg := "还没有记录：说完一次话后会出现在这里"
				if query != "" {
					msg = "没有找到包含这段文字的记录"
				} else if v.historyFilter != historyFilterAll {
					msg = "当前筛选下暂无记录"
				}
				ui.Text(c, msg).FontSize(13).TextColor(pal.muted)
			})
		}
		now := time.Now()
		if s.Now.Unix() > 0 {
			now = s.Now
		}
		for idx, e := range list {
			v.historyEntry(c, e, idx, now)
		}
	})
	if more && smallPill(c, "history-more", "显示更多", pillSecondary, nil, false) {
		v.historyShown = shown + historyStep
	}
}

// historyEntry is one dictation: source badge, state pill, timestamp, duration,
// char count, and text folded to three lines until opened for comparison.
func (v *View) historyEntry(c *ui.Context, e history.Entry, idx int, now time.Time) {
	pal := palOf(c)
	key := fmt.Sprint("history-", e.ID)
	open := v.historyOpen == e.ID
	ui.Column(c.Key(key)).Padding(15, 18).Gap(10).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			glyph, bg, fg := deliveryBadge(pal, e.Source, idx)
			pastelBadge(c, glyph, bg, fg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					state, sfg, sbg := historyState(pal, e)
					ui.Row(c).Height(22).PaddingX(9).Gap(5).Radius(11).Background(sbg).Shrink(0).Children(func() {
						statusDot(c, sfg)
						ui.Text(c, state).FontSize(11.5).FontWeight(600).TextColor(sfg).SingleLine()
					})
					chars := utf8.RuneCountInString(strings.TrimSpace(e.Text()))
					meta := []string{HistoryWhen(e.Started, now), clock(time.Duration(e.Duration) * time.Millisecond), historySource(e.Source)}
					if e.Engine != "" {
						meta = append(meta, e.Engine)
					}
					if chars > 0 {
						meta = append(meta, fmt.Sprintf("%d 字", chars))
					}
					ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(pal.muted).SingleLine().Grow(1).MinWidth(0)
				})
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
			if smallPill(c, "toggle", pick2(open, "收起", "展开"), pillGhost, nil, false) {
				v.historyOpen = pickID(open, 0, e.ID)
			}
			if smallPill(c, "delete", "删除", pillDanger, nil, e.State == history.Recording) {
				v.Actions.DeleteHistory(e.ID)
			}
		})
		maxLines := 0
		if !open {
			maxLines = 3
		}
		v.correctableText(c, "hist", e, false, maxLines).Padding(0, 0, 0, 48)
		if !open {
			return
		}
		if reason := historyReason(e); reason != "" {
			ui.Text(c, reason).FontSize(12).TextColor(pal.warnIcon).Padding(0, 0, 0, 48)
		}
		if e.Original != "" && e.Original != e.Text() {
			ui.Column(c).Margin(2, 0, 0, 48).Padding(12, 14).Gap(6).Radius(16).
				Background(pal.well).Border(1, pal.wellBorder).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, "识别原文").FontSize(12).FontWeight(600).TextColor(pal.subtle).Grow(1)
					if smallPill(c, "copy-original", "复制原文", pillGhost, iconCopy, false) {
						c.WriteClipboard(e.Original)
						v.historyCopied = e.ID
					}
				})
				ui.Text(c, e.Original).FontSize(13).LineHeight(1.5).TextColor(pal.subtle).Selectable()
			})
		}
	})
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func pickID(cond bool, a, b uint64) uint64 {
	if cond {
		return a
	}
	return b
}
