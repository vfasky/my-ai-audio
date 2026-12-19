package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
)

func TestComputeOverviewStatsCountsOnlyDelivered(t *testing.T) {
	now := time.Date(2026, 3, 10, 15, 30, 0, 0, time.Local)
	s := Snapshot{
		Terms: []vocabulary.Term{
			{Term: "伊言", Source: "manual"},
			{Term: "SpeechAnalyzer", Source: "auto"},
		},
		History: []history.Entry{
			{ID: 4, Started: now.Add(-10 * time.Minute), Duration: 10000, Source: "badge", State: history.Inserted, Inserted: "这是一段今天成功插入的三十个字的测试语音输出内容哦哦哦哦哦哦"}, // 30 runes, 10s
			{ID: 3, Started: now.Add(-30 * time.Minute), Duration: 5000, Source: "hotkey", State: history.Cancelled, Live: "取消的不应算入交付字数"},
			{ID: 2, Started: now.Add(-48 * time.Hour), Duration: 20000, Source: "hotkey", State: history.Inserted, Reason: "clipboard", Inserted: "两天前留在剪贴板的交付内容共计二十个字呀"}, // 20 runes, 20s
			{ID: 1, Started: now.Add(-9 * 24 * time.Hour), Duration: 5000, Source: "badge", State: history.Inserted, Inserted: "九天前超出七天窗口"},
		},
	}

	week := computeOverviewStats(s, rangeWeek, now)
	if week.Chars != 50 || week.Sessions != 2 {
		t.Fatalf("week chars=%d sessions=%d, want 50, 2", week.Chars, week.Sessions)
	}
	if week.SpeakDuration != 30*time.Second || week.SavedDuration != 20*time.Second {
		t.Fatalf("week speak=%v saved=%v, want 30s, 20s", week.SpeakDuration, week.SavedDuration)
	}
	if week.DirectRate != 50 {
		t.Fatalf("week directRate=%d, want 50", week.DirectRate)
	}
	if week.PeakDay != 6 || week.Days[6].Label != "今天" || week.Days[6].Chars != 30 || week.Days[4].Chars != 20 {
		t.Fatalf("week days=%+v peak=%d", week.Days, week.PeakDay)
	}
	if week.TermsTotal != 2 || week.TermsAuto != 1 {
		t.Fatalf("terms=%d auto=%d", week.TermsTotal, week.TermsAuto)
	}
	if len(week.Recent) != 3 {
		t.Fatalf("recent=%d, want 3", len(week.Recent))
	}

	today := computeOverviewStats(s, rangeToday, now)
	if today.Chars != 30 || today.Sessions != 1 || today.DirectRate != 100 || today.SavedDuration != 20*time.Second {
		t.Fatalf("today=%+v", today)
	}
	if today.SpeedRatio < 2.9 || today.SpeedRatio > 3.1 {
		t.Fatalf("today speedRatio=%v, want ~3.0", today.SpeedRatio)
	}
}

func TestOverviewFormatters(t *testing.T) {
	if formatInt(0) != "0" || formatInt(999) != "999" || formatInt(12480) != "12,480" || formatInt(1000000) != "1,000,000" {
		t.Fatalf("formatInt failed")
	}
	if formatSavedDuration(0) != "0 分钟" || formatSavedDuration(42*time.Second) != "42 秒" || formatSavedDuration(28*time.Minute) != "28 分钟" || formatSavedDuration(90*time.Minute) != "1.5 小时" {
		t.Fatalf("formatSavedDuration failed")
	}
	if formatSpeakDuration(15*time.Second) != "15 秒" || formatSpeakDuration(2*time.Minute+5*time.Second) != "2 分 5 秒" || formatSpeakDuration(3*time.Minute) != "3 分钟" {
		t.Fatalf("formatSpeakDuration failed")
	}
}

func TestOverviewSwitchesPeriodAndNavigatesToVerify(t *testing.T) {
	var rec intents
	v := testView(&rec)
	now := time.Date(2026, 3, 10, 15, 0, 0, 0, time.Local)
	v.Snapshot.Now = now
	v.Snapshot.Hotkey = "shift+option"
	v.Snapshot.History = []history.Entry{
		{ID: 2, Started: now.Add(-time.Hour), Duration: 10000, Source: "badge", State: history.Inserted, Inserted: "今天交付的二十个汉字测试内容一二三四五六"},
		{ID: 1, Started: now.Add(-48 * time.Hour), Duration: 10000, Source: "hotkey", State: history.Inserted, Inserted: "前天交付的十个汉字内容"},
	}
	tt := newTester(v)
	// Default period is 7 days: shows 31 chars, hides BLE technical packet counters.
	if !tt.HasText("31 字") || tt.HasText("收帧") || tt.HasText("缺帧") {
		t.Fatalf("overview default texts: %q", tt.Texts())
	}
	if err := tt.Click("今日"); err != nil || v.overviewRange != rangeToday {
		t.Fatalf("today switch: %v range=%d", err, v.overviewRange)
	}
	if !tt.HasText("20 字") {
		t.Fatalf("today chars missing: %q", tt.Texts())
	}
	// Clicking the metadata subtitle opens History with that entry expanded for verification.
	if err := tt.Click("今天 14:00 · 0:10 · 工牌 · 20 字"); err != nil || v.Page != HistoryPage || v.historyOpen != 2 {
		t.Fatalf("verify delivery: %v page=%d open=%d", err, v.Page, v.historyOpen)
	}
}

func TestOverviewSegmentedWordClickToCorrectAndExpand(t *testing.T) {
	var rec intents
	v := testView(&rec)
	now := time.Date(2026, 12, 19, 8, 22, 0, 0, time.Local)
	v.Snapshot.Now = now
	v.Snapshot.Hotkey = "shift+option"
	v.Snapshot.History = []history.Entry{
		{
			ID:       10,
			Started:  now.Add(-2 * time.Minute),
			Duration: 6000,
			Source:   "badge",
			State:    history.Inserted,
			Inserted: "现在连的是孙立昌，我昨晚试了一下，好屌。",
		},
		{
			ID:       9,
			Started:  now.Add(-3 * time.Minute),
			Duration: 8000,
			Source:   "badge",
			State:    history.Inserted,
			Inserted: "测试一下这里的中英文捆书，比如说Open AI呀，呃，As Asopic呀，比如说千问呐。",
		},
	}
	tt := newTester(v)

	// 1. Click a segmented word in Recent Deliveries to open the correction popover.
	spans0 := v.segmentedSpans(v.Snapshot.History[0].Text())
	hasSun := false
	for _, sp := range spans0 {
		if sp.Word && sp.Text == "孙立昌" {
			hasSun = true
			break
		}
	}
	if !hasSun {
		t.Fatalf("expected Jieba to segment 孙立昌 as a word, got %+v", spans0)
	}
	if err := tt.Click("孙立昌"); err != nil {
		t.Fatalf("click segmented word 孙立昌: %v", err)
	}
	if !v.corr.open || v.corr.from != "孙立昌" || !v.corr.saveRule || !tt.HasText("分词纠错") || !tt.HasText("同时加入固定纠错") {
		t.Fatalf("popover state after click: corr=%+v texts=%q", v.corr, tt.Texts())
	}
	if !tt.Focused("纠正为") {
		t.Fatalf("replacement input was not auto-focused")
	}

	if dir := os.Getenv("GOVOICE_UI_SNAPSHOTS"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		rt := ui.NewTester(v.Draw, 1120, 840)
		rt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})
		rt.SetScale(2)
		v.Snapshot.Appearance = AppearanceLight
		v.corr.to = "硅基流动"
		rt.Frame()
		if f, err := os.Create(filepath.Join(dir, "correction-popover-light.png")); err == nil {
			_ = png.Encode(f, rt.Image())
			f.Close()
		}
		v.Snapshot.Appearance = AppearanceDark
		rt.Frame()
		if f, err := os.Create(filepath.Join(dir, "correction-popover-dark.png")); err == nil {
			_ = png.Encode(f, rt.Image())
			f.Close()
		}
		v.Snapshot.Appearance = ""
	}

	// Typing replacement and pressing Enter submits both the history correction and the replacement rule.
	v.corr.to = "SiliconFlow"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if v.corr.open {
		t.Fatalf("expected Enter key to submit and close popover")
	}
	if len(rec.corrections) != 1 {
		t.Fatalf("expected 1 correction, got %+v", rec.corrections)
	}
	got := rec.corrections[0]
	if got.EntryID != 10 || got.From != "孙立昌" || got.To != "SiliconFlow" || !got.SaveRule || got.StartRune != 5 || got.EndRune != 8 {
		t.Fatalf("unexpected correction payload: %+v", got)
	}
	if !tt.HasText("已纠正") {
		t.Fatalf("expected 已纠正 feedback badge in %q", tt.Texts())
	}

	// 2. Click "Asopic" in row 2, merge left neighbor "+ As" across space, and correct to "Anthropic".
	if err := tt.Click("Asopic"); err != nil {
		t.Fatalf("click Asopic: %v", err)
	}
	if !v.corr.open || v.corr.from != "Asopic" {
		t.Fatalf("popover on Asopic: %+v", v.corr)
	}
	if err := tt.Click("向前并入 As"); err != nil {
		t.Fatalf("expand left + As: %v", err)
	}
	if v.corr.from != "As Asopic" {
		t.Fatalf("expanded from = %q, want %q", v.corr.from, "As Asopic")
	}
	v.corr.to = "Anthropic"
	tt.Frame()
	if err := tt.Click("纠正"); err != nil {
		t.Fatalf("submit expanded correction: %v", err)
	}
	if len(rec.corrections) != 2 || rec.corrections[1].From != "As Asopic" || rec.corrections[1].To != "Anthropic" || !rec.corrections[1].SaveRule {
		t.Fatalf("expanded correction payload: %+v", rec.corrections)
	}
}
