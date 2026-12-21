package ui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/asr"
	"github.com/vfasky/my-ai-audio/gui/internal/firmware"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
	"github.com/vfasky/my-ai-audio/gui/internal/jev"
	"github.com/vfasky/my-ai-audio/gui/internal/learning"
	"github.com/vfasky/my-ai-audio/gui/internal/permission"
	"github.com/vfasky/my-ai-audio/gui/internal/refinement"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
)

type intents struct {
	scan, cancel, warmup, install, configure int
	requested, settings                      []permission.Name
	tested, configured                       []refinement.Config
	testKeys, configureKeys                  []string
	put                                      []vocabulary.Term
	previous                                 []string
	replaced                                 []vocabulary.Replacement
	replacedPrevious, deletedReplacements    []string
	imports, exports, quits                  int
	asrSaved, asrTested                      []asr.Config
	asrKeys                                  []string
	asrDeleted                               int
	login                                    []bool
	loginItems                               int
	jevSaved                                 []jev.Config
	jevKeys                                  []string
	jevTested                                []jev.Config
	jevDeleted                               int
	keyChecks                                []string
	hotkeys                                  []string
	historyShortcuts                         []string
	historyRecording                         []bool
	appearances                              []string
	corrections                              []HistoryCorrection
}

func testView(rec *intents) *View {
	return &View{
		Snapshot: Snapshot{Install: firmware.Initial(), Config: refinement.Default()},
		Actions: Actions{
			FirmwareScan: func() {}, FirmwareInstall: func() { rec.install++ }, FirmwareSelect: func(string) {},
			Scan: func() { rec.scan++ }, Forget: func() {}, Cancel: func() { rec.cancel++ }, Warmup: func() { rec.warmup++ },
			Select: func(string) {}, Put: func(previous string, term vocabulary.Term) {
				rec.put = append(rec.put, term)
				rec.previous = append(rec.previous, previous)
			}, Delete: func(string) {},
			PutReplacement: func(previous string, r vocabulary.Replacement) {
				rec.replaced = append(rec.replaced, r)
				rec.replacedPrevious = append(rec.replacedPrevious, previous)
			},
			DeleteReplacement: func(from string) { rec.deletedReplacements = append(rec.deletedReplacements, from) },
			ImportVocabulary:  func() { rec.imports++ },
			Quit:              func() { rec.quits++ },
			ExportVocabulary:  func() { rec.exports++ },
			ConfigureASR: func(c asr.Config, key string) {
				rec.asrSaved = append(rec.asrSaved, c)
				rec.asrKeys = append(rec.asrKeys, key)
			},
			TestASR:      func(c asr.Config, _ string) { rec.asrTested = append(rec.asrTested, c) },
			DeleteASRKey: func() { rec.asrDeleted++ },
			Configure: func(c refinement.Config, key string) {
				rec.configure++
				rec.configured = append(rec.configured, c)
				rec.configureKeys = append(rec.configureKeys, key)
			}, Credential: func(string, string) {}, DeleteCredential: func(string) {},
			TestRemote: func(c refinement.Config, key string) {
				rec.tested = append(rec.tested, c)
				rec.testKeys = append(rec.testKeys, key)
			},
			RequestPermission: func(n permission.Name) { rec.requested = append(rec.requested, n) },
			OpenSettings:      func(n permission.Name) { rec.settings = append(rec.settings, n) },
			SetOpenAtLogin:    func(on bool) { rec.login = append(rec.login, on) },
			OpenLoginItems:    func() { rec.loginItems++ },
			ConfigureJev: func(c jev.Config, key string) {
				rec.jevSaved = append(rec.jevSaved, c)
				rec.jevKeys = append(rec.jevKeys, key)
			},
			TestJev:                     func(c jev.Config, _ string) { rec.jevTested = append(rec.jevTested, c) },
			DeleteJevKey:                func() { rec.jevDeleted++ },
			CheckKey:                    func(account string) { rec.keyChecks = append(rec.keyChecks, account) },
			SetHotkey:                   func(id string) { rec.hotkeys = append(rec.hotkeys, id) },
			SetHistoryShortcut:          func(id string) { rec.historyShortcuts = append(rec.historyShortcuts, id) },
			SetHistoryShortcutRecording: func(on bool) { rec.historyRecording = append(rec.historyRecording, on) },
			SetAppearance:               func(mode string) { rec.appearances = append(rec.appearances, mode) },
			CorrectHistory: func(c HistoryCorrection) {
				rec.corrections = append(rec.corrections, c)
			},
		},
	}
}

func newTester(v *View) *ui.Tester {
	tt := ui.NewTester(v.Draw, 1120, 1280)
	tt.SetDark(true)
	tt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})
	return tt
}

func allGranted() permission.Set {
	return permission.Set{
		permission.Bluetooth:     permission.Granted,
		permission.Speech:        permission.Granted,
		permission.Accessibility: permission.Granted,
		permission.Automation:    permission.Granted,
		permission.Microphone:    permission.Granted,
	}
}

func TestDeviceActionsFollowState(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.Snapshot.Permissions = allGranted()
	tt := newTester(v)
	// No device & no history: quick-start card offers scan; BLE diagnostics stay hidden.
	if err := tt.Click("扫描附近设备"); err != nil || rec.scan != 1 {
		t.Fatalf("scan: %v %d", err, rec.scan)
	}
	if tt.HasText("取消本次语音") || tt.HasText("重新准备语音模型") || !tt.HasText("正在准备中文语音模型") {
		t.Fatalf("idle texts %q", tt.Texts())
	}
	// A failed local model offers a 1-click retry banner right on Overview.
	v.Snapshot.Model = "zh-CN model unavailable; retry preparation"
	tt.Frame()
	if err := tt.Click("重新准备语音模型"); err != nil || rec.warmup != 1 || !tt.HasText("中文语音模型不可用") {
		t.Fatalf("retry: %v %d", err, rec.warmup)
	}
	// A live recording takes over the left card and offers cancel.
	v.Snapshot.Selected, v.Snapshot.Phase, v.Snapshot.SpeechActive = "6F1C-22A0", "recording", true
	tt.Frame()
	if tt.HasText("重新准备语音模型") {
		t.Fatalf("session texts %q", tt.Texts())
	}
	if err := tt.Click("取消本次语音"); err != nil || rec.cancel != 1 {
		t.Fatalf("cancel: %v %d", err, rec.cancel)
	}
	// Connected and idle: ready status shows in header.
	v.Snapshot.Phase, v.Snapshot.SpeechActive, v.Snapshot.Model = "ready", false, "zh-CN model warmed"
	tt.Frame()
	if tt.HasText("取消本次语音") || !tt.HasText("中文语音模型已就绪") {
		t.Fatalf("connected texts %q", tt.Texts())
	}
	// Disconnected with remembered device: offers rescan.
	v.Snapshot.Phase = "disconnected"
	tt.Frame()
	if err := tt.Click("重新扫描"); err != nil || rec.scan != 2 {
		t.Fatalf("rescan: %v %d", err, rec.scan)
	}
}

func TestModelStatus(t *testing.T) {
	for message, want := range map[string]modelState{
		"": modelPreparing, "SpeechBridge ready": modelPreparing, "Checking zh-CN assets": modelPreparing,
		"Downloading zh-CN model": modelPreparing, "zh-CN model warmed": modelReady,
		"zh-CN model unavailable; retry preparation": modelFailed,
	} {
		if _, got := modelStatus(message); got != want {
			t.Errorf("%q: %v, want %v", message, got, want)
		}
	}
}

func TestDockNavigatesAndFirmwareInstallIsGated(t *testing.T) {
	var rec intents
	v := testView(&rec)
	tt := newTester(v)
	if err := tt.Click("配置"); err != nil || v.Page != SettingsPage {
		t.Fatalf("navigate settings: %v page %d", err, v.Page)
	}
	if err := tt.Click("设备与固件"); err != nil || v.settingsTab != settingsDeviceTab {
		t.Fatalf("navigate device tab: %v tab %d", err, v.settingsTab)
	}
	_ = tt.Click("确认安装随附固件")
	if rec.install != 0 {
		t.Fatal("install fired before a device was selected")
	}
	if !tt.HasText("USB 设备") {
		t.Fatalf("firmware section texts %q", tt.Texts())
	}
	// Diagnostics stay folded until explicitly expanded.
	if tt.HasText("收帧") {
		t.Fatal("diagnostics expanded by default")
	}
	if err := tt.Click("连接诊断"); err != nil || !v.diagOpen {
		t.Fatalf("open diag: %v", err)
	}
	if !tt.HasText("收帧") || !tt.HasText("缺帧") {
		t.Fatalf("diagnostics missing after expand: %q", tt.Texts())
	}
}

func TestRefinementInstantLocalAndRemoteSave(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	tt := newTester(v)
	// Local edits save immediately with zero Save button clutter.
	if tt.HasText("保存润色设置") || tt.HasText("保存到钥匙串") {
		t.Fatalf("local mode shows manual save buttons: %q", tt.Texts())
	}
	if err := tt.Click("结构化"); err != nil || v.Config.Mode != "structured" || rec.configure != 1 {
		t.Fatalf("instant local mode: %v %q count=%d", err, v.Config.Mode, rec.configure)
	}
	if err := tt.Click("开启长文本自动排版"); err != nil || !v.Config.Layout || rec.configure != 2 {
		t.Fatalf("instant local layout: %v %v count=%d", err, v.Config.Layout, rec.configure)
	}
	// Switching to remote shows essential fields only; advanced wire options stay folded.
	if err := tt.Click("OpenAI 兼容接口"); err != nil || v.Config.Engine != "remote" {
		t.Fatalf("engine: %v %q", err, v.Config.Engine)
	}
	if !tt.HasText("最终转写和词库将发送到所填端点，不含音频。") {
		t.Fatal("remote disclosure missing")
	}
	if tt.HasText("Responses") || tt.HasText("流式输出") || tt.HasText("保存到钥匙串") {
		t.Fatalf("advanced or redundant buttons exposed before expand: %q", tt.Texts())
	}
	if err := tt.Click("保存润色设置"); err != nil || rec.configure != 3 {
		t.Fatalf("save: %v count=%d", err, rec.configure)
	}
}

func TestRemoteConnectionTest(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.Snapshot.Config.Engine = "remote"
	tt := newTester(v)
	// Typed on the page, not saved yet.
	v.Config.Endpoint, v.Config.Model, v.secret = "https://provider.example/v1", "m", "typed"
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil || len(rec.tested) != 1 || rec.tested[0].Model != "m" || rec.testKeys[0] != "typed" || rec.configure != 0 {
		t.Fatalf("test: %v %+v", err, rec)
	}
	v.Snapshot.Testing = true
	tt.Frame()
	_ = tt.Click("正在测试…")
	if len(rec.tested) != 1 || tt.HasText("测试连接") {
		t.Fatal("a running test started again")
	}
	v.Snapshot.Testing, v.Snapshot.Feedback, v.Snapshot.FeedbackOK, v.Snapshot.FeedbackFor = false, "API key 无效或没有权限（HTTP 401）。", false, v.Config
	tt.Frame()
	if !tt.HasText("API key 无效或没有权限（HTTP 401）。") {
		t.Fatalf("result missing: %q", tt.Texts())
	}
	// Editing the draft hides stale feedback.
	v.Config.Model = "other"
	tt.Frame()
	if tt.HasText("API key 无效或没有权限（HTTP 401）。") {
		t.Fatal("stale result shown")
	}
}

func TestSaveSettingsHandsOverTypedKey(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.Snapshot.Config.Engine = "remote"
	tt := newTester(v)
	v.Config.Endpoint, v.secret = "https://provider.example/v1", "typed"
	tt.Frame()
	if err := tt.Click("保存润色设置"); err != nil || rec.configure != 1 || rec.configureKeys[0] != "typed" || v.secret != "" {
		t.Fatalf("save: %v %+v %q", err, rec, v.secret)
	}
	v.Snapshot.Feedback, v.Snapshot.FeedbackOK, v.Snapshot.FeedbackFor = "设置已保存，API key 已存入钥匙串。", true, v.Config
	tt.Frame()
	if !tt.HasText("设置已保存，API key 已存入钥匙串。") {
		t.Fatalf("feedback missing: %q", tt.Texts())
	}
	// Without an endpoint the typed key stays in the field for another try.
	v.Config.Endpoint, v.secret = "", "typed"
	tt.Frame()
	if err := tt.Click("保存润色设置"); err != nil || v.secret != "typed" {
		t.Fatalf("key without endpoint: %v %q", err, v.secret)
	}
}

func TestOneClickLocalPresetResetsBothEngines(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.Snapshot.ASR = asr.Choices[1].Config
	v.Snapshot.Config = refinement.Config{Engine: "remote", Mode: "off"}
	tt := newTester(v)
	if err := tt.Click("本机免费 · 开箱即用"); err != nil {
		t.Fatalf("preset: %v", err)
	}
	if v.ASR.Online() || v.Config.Engine != "local" || v.Config.Mode != "light" {
		t.Fatalf("preset state: asr=%+v cfg=%+v", v.ASR, v.Config)
	}
	if len(rec.asrSaved) != 1 || rec.configure != 1 {
		t.Fatalf("preset did not immediately apply: asr=%d ref=%d", len(rec.asrSaved), rec.configure)
	}
}

func TestVocabularyTabsAndReplacements(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.Page = VocabularyPage
	v.Snapshot.Terms = []vocabulary.Term{{Term: "私域宝", NormalizedTerm: "私域宝", Source: "manual", Weight: 50}}
	tt := newTester(v)
	// Jev is no longer exposed as a top-level Vocabulary tab.
	if tt.HasText("Jev 判断") {
		t.Fatalf("jargon Jev tab still exposed on Vocabulary: %q", tt.Texts())
	}
	if !tt.HasText("专属词条 · 1") || !tt.HasText("固定纠错 · 0") || !tt.HasText("私域宝") {
		t.Fatalf("terms tab %q", tt.Texts())
	}
	if err := tt.Click("固定纠错 · 0"); err != nil || v.vocabTab != 1 {
		t.Fatalf("tab: %v %d", err, v.vocabTab)
	}
	// Both fields are needed.
	v.from = "施玉宝"
	tt.Frame()
	_ = tt.Click("保存")
	if len(rec.replaced) != 0 {
		t.Fatal("saved without a target")
	}
	v.to = "私域宝"
	tt.Frame()
	if err := tt.Click("保存"); err != nil || len(rec.replaced) != 1 || rec.replaced[0] != (vocabulary.Replacement{From: "施玉宝", To: "私域宝"}) || v.from != "" || v.to != "" {
		t.Fatalf("save: %v %+v", err, rec.replaced)
	}
	v.Snapshot.Replacements = []vocabulary.Replacement{{From: "施玉宝", To: "私域宝"}}
	tt.Frame()
	if !tt.HasText("施玉宝") || !tt.HasText("固定纠错 · 1") {
		t.Fatalf("list %q", tt.Texts())
	}
	// Editing opens an inline row editor and replaces the one it edits without touching the add form.
	if err := tt.Click("编辑"); err != nil || v.editFrom != "施玉宝" || v.editTo != "私域宝" || v.from != "" || v.to != "" {
		t.Fatalf("edit: %v edit=(%q,%q) add=(%q,%q)", err, v.editFrom, v.editTo, v.from, v.to)
	}
	v.editFrom = "施域宝"
	tt.Frame()
	if err := tt.Click("更新"); err != nil || len(rec.replaced) != 2 || rec.replacedPrevious[1] != "施玉宝" || rec.replaced[1].From != "施域宝" {
		t.Fatalf("update: %v %+v", err, rec)
	}
	if err := tt.Click("删除"); err != nil || len(rec.deletedReplacements) != 1 || rec.deletedReplacements[0] != "施玉宝" {
		t.Fatalf("delete: %v %+v", err, rec.deletedReplacements)
	}
	// Back to the terms.
	if err := tt.Click("专属词条 · 1"); err != nil || v.vocabTab != 0 || !tt.HasText("添加专属词条") {
		t.Fatalf("terms: %v", err)
	}
}

func TestVocabularyInlineTermEditWhenScrolled(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.Page = VocabularyPage
	names := []string{
		"伊智科技", "私域宝", "伊的家", "国哥", "泽泽", "流式", "伊道云", "review",
		"子agnet", "词库", "WorkTony", "骨架屏", "美业", "公域客服", "语音输入", "润色",
	}
	for i, name := range names {
		v.Snapshot.Terms = append(v.Snapshot.Terms, vocabulary.Term{
			Term:           name,
			NormalizedTerm: vocabulary.Normalize(name),
			Source:         "manual",
			Weight:         50,
			Locked:         i == 1,
		})
	}
	tt := ui.NewTester(v.Draw, 1000, 720)
	tt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})

	// Scroll down so the top "添加专属词条" editor is above the viewport and "子agnet" is in view.
	tt.Scroll(500, 360, 0, 450)
	rowRect, ok := tt.Find("子agnet")
	if !ok || rowRect.Y < TitleBarHeight || rowRect.Y > 620 {
		t.Fatalf("target term not visible after scroll: ok=%v rect=%+v", ok, rowRect)
	}
	if editBtn, ok := tt.Find("编辑"); !ok {
		t.Fatalf("edit button missing")
	} else {
		// Click the "编辑" button on the "子agnet" row specifically.
		tt.ClickAt(editBtn.X+editBtn.W/2, rowRect.Y+rowRect.H/2)
	}
	if v.editing != "子agnet" || v.editTerm != "子agnet" || v.term != "" {
		t.Fatalf("inline edit state: editing=%q editTerm=%q addTerm=%q", v.editing, v.editTerm, v.term)
	}
	// The inline editor must appear right at the row's visible position and take focus.
	updRect, ok := tt.Find("更新")
	if !ok || updRect.Y < rowRect.Y-20 || updRect.Y > rowRect.Y+40 {
		t.Fatalf("inline update button not at row: ok=%v upd=%+v row=%+v", ok, updRect, rowRect)
	}
	if !tt.Focused("编辑术语") {
		t.Fatalf("inline term input was not focused")
	}
	// Escape cancels inline editing.
	tt.Key(0, ui.KeyEscape)
	if v.editing != "" || tt.HasText("更新") {
		t.Fatalf("escape did not cancel edit: editing=%q", v.editing)
	}
	// Re-open inline edit, toggle lock, update text, and click "更新".
	rowRect, _ = tt.Find("子agnet")
	editBtn, _ := tt.Find("编辑")
	tt.ClickAt(editBtn.X+editBtn.W/2, rowRect.Y+rowRect.H/2)
	if err := tt.Click("锁定编辑词条"); err != nil || !v.editLocked {
		t.Fatalf("toggle inline lock: %v locked=%v", err, v.editLocked)
	}
	v.editTerm = "子agent"
	tt.Frame()
	if err := tt.Click("更新"); err != nil {
		t.Fatalf("click inline update: %v", err)
	}
	if len(rec.put) != 1 || rec.previous[0] != "子agnet" || rec.put[0].Term != "子agent" || !rec.put[0].Locked || v.editing != "" {
		t.Fatalf("put result: prev=%v put=%+v editing=%q", rec.previous, rec.put, v.editing)
	}
	// Pressing Enter while the inline editor is focused also submits.
	rowRect, _ = tt.Find("子agnet")
	editBtn, _ = tt.Find("编辑")
	tt.ClickAt(editBtn.X+editBtn.W/2, rowRect.Y+rowRect.H/2)
	v.editTerm = "子Agent"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if len(rec.put) != 2 || rec.previous[1] != "子agnet" || rec.put[1].Term != "子Agent" || v.editing != "" {
		t.Fatalf("enter submit result: prev=%v put=%+v editing=%q", rec.previous, rec.put, v.editing)
	}
}

func TestVocabularyImportExport(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.Page = VocabularyPage
	tt := newTester(v)
	if err := tt.Click("导入"); err != nil || rec.imports != 1 {
		t.Fatalf("import: %v", err)
	}
	if err := tt.Click("导出"); err != nil || rec.exports != 1 {
		t.Fatalf("export: %v", err)
	}
	v.Snapshot.VocabFeedback, v.Snapshot.VocabFeedbackOK = "已导入：新增 2 个词条、1 条替换词。", true
	v.vocabTab = 1
	tt.Frame()
	if !tt.HasText("已导入：新增 2 个词条、1 条替换词。") {
		t.Fatalf("feedback %q", tt.Texts())
	}
}

func TestRecognitionDropdownChoosesOnlineModel(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	tt := newTester(v)
	// Local by default: no key, no test, no disclosure, no save button.
	if !tt.HasText("Apple 本地（SpeechAnalyzer）") || tt.HasText("测试连接") || tt.HasText("删除凭据") {
		t.Fatalf("local texts %q", tt.Texts())
	}
	if err := tt.Click("选择识别引擎"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("支付宝 MaaS"); err != nil || v.ASR != asr.Choices[1].Config {
		t.Fatalf("choose: %v %+v", err, v.ASR)
	}
	if !tt.HasText("音频将发送到支付宝 MaaS（maas-api.antdigital.com）转写，不会自动改用本地识别。") {
		t.Fatalf("online disclosure missing: %q", tt.Texts())
	}
	v.asrSecret = "typed"
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil || len(rec.asrTested) != 1 || rec.asrTested[0].Model != "fun-asr-realtime" {
		t.Fatalf("test: %v %+v", err, rec.asrTested)
	}
	if err := tt.Click("保存并启用"); err != nil || len(rec.asrSaved) != 1 || rec.asrKeys[0] != "typed" || v.asrSecret != "" {
		t.Fatalf("save: %v %+v %q", err, rec, v.asrSecret)
	}
	if err := tt.Click("删除凭据"); err != nil || rec.asrDeleted != 1 {
		t.Fatalf("delete: %v", err)
	}
	v.Snapshot.ASRFeedback, v.Snapshot.ASRFeedbackOK, v.Snapshot.ASRFeedbackFor = "连接成功", true, v.ASR
	tt.Frame()
	if !tt.HasText("连接成功") {
		t.Fatal("feedback missing")
	}
	v.ASR = asr.Choices[2].Config
	tt.Frame()
	if tt.HasText("连接成功") || !tt.HasText("Paraformer 实时 v2") {
		t.Fatalf("stale feedback or label: %q", tt.Texts())
	}
}

func TestRecognitionDropdownChoosesWholeRecording(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	tt := newTester(v)
	_ = tt.Click("选择识别引擎")
	_ = tt.Click("支付宝 MaaS")
	if err := tt.Click("Qwen3-ASR-Flash（非流式）"); err != nil || v.ASR != asr.Choices[3].Config {
		t.Fatalf("choose: %v %+v", err, v.ASR)
	}
	if !tt.HasText("音频将发送到支付宝 MaaS") || !tt.HasText("测试连接") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

func TestRecognitionKeepsKeysAcrossEngineSwitches(t *testing.T) {
	var labels []string
	for _, e := range asrEngines() {
		labels = append(labels, e.Label)
	}
	if fmt.Sprint(labels) != "[Apple 本地（SpeechAnalyzer） X-ASR 本地离线（中英混说） 支付宝 MaaS 阿里云百炼 · Omni Realtime（WebSocket） 火山引擎豆包 OpenAI 兼容接口]" {
		t.Fatalf("providers %q", labels)
	}
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	tt := newTester(v)
	provider := func(label string) {
		t.Helper()
		_ = tt.Click("选择识别引擎")
		if err := tt.Click(label); err != nil {
			t.Fatalf("choose %s: %v", label, err)
		}
	}
	model := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("model %s: %v", label, err)
		}
	}
	provider("支付宝 MaaS")
	if v.ASR != asr.Choices[1].Config || !tt.HasText("Paraformer 实时 v2") || !tt.HasText("Qwen3-ASR-Flash（非流式）") {
		t.Fatalf("Alipay models: %+v %q", v.ASR, tt.Texts())
	}
	v.asrSecret = "alipay-key"
	model("Qwen3-ASR-Flash（非流式）")
	if v.ASR != asr.Choices[3].Config || v.asrSecret != "alipay-key" {
		t.Fatalf("same provider lost the typed key: %+v %q", v.ASR, v.asrSecret)
	}
	provider("火山引擎豆包")
	if v.ASR != asr.Choices[5].Config || v.asrSecret != "" {
		t.Fatalf("key followed another provider: %+v %q", v.ASR, v.asrSecret)
	}
	v.asrSecret = "doubao-key"
	model("流式语音识别 2.0（并发版）")
	provider("阿里云百炼 · Omni Realtime（WebSocket）")
	v.omniWorkspace = "ws-demo"
	v.ASR.Endpoint = asr.OmniEndpoint("ws-demo", "cn-beijing")
	v.asrSecret = "omni-key"
	provider("支付宝 MaaS")
	if v.ASR != asr.Choices[3].Config || v.asrSecret != "alipay-key" {
		t.Fatalf("Alipay draft not restored: %+v %q", v.ASR, v.asrSecret)
	}
	provider("火山引擎豆包")
	if v.ASR != asr.Choices[6].Config || v.asrSecret != "doubao-key" {
		t.Fatalf("Doubao draft not restored: %+v %q", v.ASR, v.asrSecret)
	}
	provider("阿里云百炼 · Omni Realtime（WebSocket）")
	if v.asrSecret != "omni-key" || v.ASR.Endpoint != asr.OmniEndpoint("ws-demo", "cn-beijing") || v.omniWorkspace != "ws-demo" {
		t.Fatalf("Omni draft lost: %q %+v %q", v.asrSecret, v.ASR, v.omniWorkspace)
	}
	v.chooseASR(asr.Choices[4].Config)
	if v.ASR.Endpoint == "" {
		t.Fatal("choosing Omni again cleared its address")
	}
}

func TestKeyFieldsShowSavedKeys(t *testing.T) {
	var rec intents
	v := testView(&rec)
	const none = "仅保存到 macOS 钥匙串"
	if got := v.keyPlaceholder("", none); got != none || len(rec.keyChecks) != 0 {
		t.Fatalf("incomplete account: %q %v", got, rec.keyChecks)
	}
	account := asrAccount(asr.Choices[1].Config)
	if account != "asr:alipay-maas" || asrAccount(asr.Config{Engine: asr.EngineOmni}) != "" || asrAccount(asr.Choices[0].Config) != "" {
		t.Fatalf("accounts %q", account)
	}
	v.keyPlaceholder(account, none)
	if got := v.keyPlaceholder(account, none); got != none || len(rec.keyChecks) != 1 || rec.keyChecks[0] != account {
		t.Fatalf("lookup: %q %v", got, rec.keyChecks)
	}
	v.Snapshot.SavedKeys = map[string]bool{account: true}
	if got := v.keyPlaceholder(account, none); !strings.Contains(got, "已保存") || len(rec.keyChecks) != 1 {
		t.Fatalf("saved: %q %v", got, rec.keyChecks)
	}
	if endpointAccount("https://api.deepseek.com/v1") != "https://api.deepseek.com/v1" || endpointAccount("https://") != "" || endpointAccount("http://example.com") != "" {
		t.Fatal("refinement accounts")
	}
	if jevAccount(jev.Config{}) == "" {
		t.Fatal("default Jev account")
	}
	v.openSettings(settingsAITab)
	v.Snapshot.Permissions = allGranted()
	v.ASR = asr.Choices[5].Config
	v.Snapshot.ASR = v.ASR
	v.Loaded = true
	tt := newTester(v)
	tt.Frame()
	if !slices.Contains(rec.keyChecks, "asr:doubao") {
		t.Fatalf("recognition section did not look up its key: %v", rec.keyChecks)
	}
	if !tt.HasText("在线识别 · 火山引擎豆包") || tt.HasText("在线识别 · 支付宝 MaaS") {
		t.Fatalf("status %q", tt.Texts())
	}
}

func TestRecognitionOmniKeepsProviderCredentialsSeparate(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.ASR = asr.Choices[1].Config
	v.asrSecret = "alipay-key"
	tt := newTester(v)
	_ = tt.Click("选择识别引擎")
	if err := tt.Click("阿里云百炼 · Omni Realtime（WebSocket）"); err != nil || v.ASR.Engine != asr.EngineOmni {
		t.Fatalf("choose Omni: %v %+v", err, v.ASR)
	}
	if v.asrSecret != "" || !tt.HasText("工作空间 ID") || !tt.HasText("华北2（北京）") || !tt.HasText("新加坡") || !tt.HasText("阿里云百炼") || tt.HasText("WebSocket 地址") {
		t.Fatalf("Omni form or previous provider key: %q", tt.Texts())
	}
	if v.ASR.Endpoint != "" || v.ASR.Model != "qwen3.8-omni-flash-realtime" || v.omniRegion != 0 {
		t.Fatalf("Omni defaults: %+v region %d", v.ASR, v.omniRegion)
	}
	if err := tt.Click("保存并启用"); err != nil || len(rec.asrSaved) != 1 {
		t.Fatalf("save without a workspace: %v %+v", err, rec)
	}
	v.omniWorkspace = "ws-demo"
	tt.Frame()
	if err := tt.Click("新加坡"); err != nil || v.ASR.Endpoint != "wss://ws-demo.ap-southeast-1.maas.aliyuncs.com/api-ws/v1/realtime" || !tt.HasText(v.ASR.Endpoint) {
		t.Fatalf("Singapore address: %v %+v", err, v.ASR)
	}
	if err := tt.Click("华北2（北京）"); err != nil || v.ASR.Endpoint != "wss://ws-demo.cn-beijing.maas.aliyuncs.com/api-ws/v1/realtime" {
		t.Fatalf("Beijing address: %v %+v", err, v.ASR)
	}
	v.asrSecret = "omni-key"
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil || len(rec.asrTested) != 1 || rec.asrTested[0] != v.ASR {
		t.Fatalf("test workspace endpoint: %v %+v", err, rec.asrTested)
	}
	if err := tt.Click("保存并启用"); err != nil || len(rec.asrSaved) != 2 || rec.asrSaved[1] != v.ASR || rec.asrKeys[1] != "omni-key" {
		t.Fatalf("save Omni: %v %+v", err, rec)
	}
	if err := tt.Click("自定义"); err != nil || !tt.HasText("WebSocket 地址") || tt.HasText("工作空间 ID") || v.ASR.Endpoint == "" {
		t.Fatalf("custom address keeps the composed one for editing: %v %q", err, tt.Texts())
	}
	v.ASR.Endpoint = "wss://other.example.com/api-ws/v1/realtime"
	v.syncOmni()
	if v.omniRegion != len(asr.OmniRegions) || v.omniWorkspace != "" {
		t.Fatalf("a foreign address is custom: %d %q", v.omniRegion, v.omniWorkspace)
	}
	v.ASR.Endpoint = "wss://ws-2.ap-southeast-1.maas.aliyuncs.com/api-ws/v1/realtime"
	v.syncOmni()
	if v.omniRegion != 1 || v.omniWorkspace != "ws-2" {
		t.Fatalf("a workspace address is split: %d %q", v.omniRegion, v.omniWorkspace)
	}
}

func TestHeaderQuitsUnlessInstalling(t *testing.T) {
	var rec intents
	v := testView(&rec)
	tt := newTester(v)
	if err := tt.Click("退出 伊言"); err != nil || rec.quits != 1 {
		t.Fatalf("quit: %v %d", err, rec.quits)
	}
	v.Snapshot.Install.Phase = "writing"
	if !v.Snapshot.Install.Busy() {
		t.Skip("writing is not a busy install phase")
	}
	tt.Frame()
	_ = tt.Click("退出 伊言")
	if rec.quits != 1 {
		t.Fatal("quit during a firmware install")
	}
}

func TestWaveLevelsMirrorNewestAtCentre(t *testing.T) {
	var bins [32]float64
	bins[31] = 1
	bins[30] = 0.25
	l := waveLevels(bins)
	mid := waveBars / 2
	if l[mid] != 1 || l[mid-1] != l[mid+1] || l[mid-1] <= 0 || l[0] != 0 {
		t.Fatalf("levels %v", l)
	}
}

// TestSnapshots writes light and dark PNG renders of every key view when
// GOVOICE_UI_SNAPSHOTS names a directory, for visual review against the reference.
func TestSnapshots(t *testing.T) {
	dir := os.Getenv("GOVOICE_UI_SNAPSHOTS")
	if dir == "" {
		t.Skip("set GOVOICE_UI_SNAPSHOTS to write page snapshots")
	}
	var rec intents
	v := testView(&rec)
	s := &v.Snapshot
	now := time.Date(2026, 3, 12, 16, 20, 0, 0, time.Local)
	s.Now = now
	s.Selected, s.Ready, s.Firmware, s.BundledFirmware, s.Phase = "6F1C-22A0", true, "1.2.0", "1.2.0", "ready"
	s.Connection, s.Model = "Connected; ATT payload ≥182 B", "zh-CN model warmed"
	s.Hotkey = "shift+option"
	s.Learn = true
	s.Permissions = allGranted()
	s.Devices = []Device{{ID: "6F1C-22A0", Name: "FoloToy AI Passport"}, {ID: "91AB-07CC", Name: "Yi Yan"}}
	s.Terms = []vocabulary.Term{
		{Term: "伊言", NormalizedTerm: "伊言", Source: "manual", Weight: 50, Locked: true},
		{Term: "SpeechAnalyzer", NormalizedTerm: "speechanalyzer", Source: "auto", Weight: 30},
		{Term: "私域宝", NormalizedTerm: "私域宝", Source: "auto", Weight: 30},
	}
	s.History = []history.Entry{
		{ID: 7, Started: now.Add(-18 * time.Minute), Duration: 18000, Source: "badge", Engine: "Apple 本地", State: history.Inserted, Original: "今天把五条铁律重构后的界面效果同步给团队", Inserted: "今天把五条铁律重构后的界面效果同步给团队，首屏直接交账，所有高级参数全部折叠。"},
		{ID: 6, Started: now.Add(-2 * time.Hour), Duration: 34000, Source: "hotkey", Engine: "Apple 本地", State: history.Inserted, Original: "下午三点复盘门店增长数据", Inserted: "下午三点复盘门店增长数据，重点看流失临界客唤醒后的实际到店回流和复购金额，不看虚高过程指标。"},
		{ID: 5, Started: now.Add(-26 * time.Hour), Duration: 42000, Source: "badge", Engine: "Apple 本地", State: history.Inserted, Inserted: strings.Repeat("昨晚整理完客户现场调研纪要并拆解成三个小场景推进，先在种子店跑通纯增量账单。", 5)},
		{ID: 4, Started: now.Add(-50 * time.Hour), Duration: 65000, Source: "hotkey", Engine: "Apple 本地", State: history.Inserted, Inserted: strings.Repeat("本周核心目标：默认最优配置一键开跑，消除多余确认弹窗和工程术语。", 12)},
		{ID: 3, Started: now.Add(-74 * time.Hour), Duration: 28000, Source: "badge", Engine: "Apple 本地", State: history.Inserted, Inserted: strings.Repeat("把音频硬件双通道兜底讲清楚，工牌未连时热键直接接管。", 6)},
		{ID: 2, Started: now.Add(-98 * time.Hour), Duration: 36000, Source: "hotkey", Engine: "Apple 本地", State: history.Inserted, Inserted: strings.Repeat("客成团队半小时完成标准交付，把标杆话术沉淀为默认模板。", 8)},
		{ID: 1, Started: now.Add(-122 * time.Hour), Duration: 22000, Source: "badge", Engine: "Apple 本地", State: history.Inserted, Inserted: strings.Repeat("新客前十五天自然回流不计入 AI 增量，只算沉睡唤醒。", 5)},
	}
	for i := range s.Meter.Bins {
		s.Meter.Bins[i] = []float64{0.01, 0.04, 0.12, 0.3, 0.08, 0.5, 0.2, 0.02}[i%8]
	}
	s.Meter.Bins[31], s.Meter.RMS, s.Meter.Peak, s.Meter.Frames, s.Meter.Received = 0.62, 0.18, 0.62, 214, 214
	if b, err := os.ReadFile("../../resources/logo.png"); err == nil {
		v.AppIcon, _ = ui.DecodeBitmap(b)
	}

	tt := ui.NewTester(v.Draw, 1120, 840)
	tt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})
	tt.SetScale(2)
	write := func(name string) {
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	// Light mode review set.
	s.Appearance = AppearanceLight
	v.Page = VoicePage
	write("overview-light")

	v.Page = HistoryPage
	write("history-light")

	v.Page = VocabularyPage
	v.vocabTab = 0
	write("vocabulary-light")

	v.openSettings(settingsAITab)
	write("settings-ai-light")

	v.openSettings(settingsGeneralTab)
	write("settings-general-light")

	v.openSettings(settingsDeviceTab)
	write("settings-device-light")

	// Live recording state in Light mode.
	v.Page = VoicePage
	s.Phase, s.SpeechActive = "recording", true
	s.Partial = "今天我们把首屏改成了交付账单，打开三秒就能看清累计字数和省下的时间"
	write("overview-live-light")

	// Dark mode review set.
	s.Phase, s.SpeechActive, s.Partial = "ready", false, ""
	s.Appearance = AppearanceDark
	v.Page = VoicePage
	write("overview-dark")

	v.openSettings(settingsAITab)
	write("settings-ai-dark")
}

func TestFirmwarePageShowsVersionsAndUpdate(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsDeviceTab)
	v.Snapshot.Firmware = "0.1.0"
	v.Snapshot.BundledFirmware = "0.2.0"
	tt := newTester(v)
	if !tt.HasText("0.1.0") || !tt.HasText("0.2.0") {
		t.Fatalf("versions missing: %q", tt.Texts())
	}
	if !tt.HasText("设备固件低于随附版本，建议安装。") {
		t.Fatalf("update notice missing: %q", tt.Texts())
	}
	if !tt.HasText("更新") {
		t.Fatalf("settings device tab update badge missing: %q", tt.Texts())
	}
	v.Snapshot.Firmware = "0.2.0"
	tt = newTester(v)
	if tt.HasText("建议安装") {
		t.Fatalf("current notice: %q", tt.Texts())
	}
}

func TestFirmwareErrorShowsCodeAndStage(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsDeviceTab)
	v.Snapshot.Install = firmware.State{Phase: "error", HelperReady: true, ErrorCode: "PREFLIGHT_READ_UNAVAILABLE", FailedStage: "preflight", Message: firmware.ErrorLabel("PREFLIGHT_READ_UNAVAILABLE")}
	tt := newTester(v)
	if !tt.HasText("错误码 PREFLIGHT_READ_UNAVAILABLE · 失败阶段：安装前检查") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

func TestPermissionsOnboardingActions(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.Snapshot.Permissions = permission.Set{permission.Bluetooth: permission.Denied, permission.Speech: permission.Undetermined, permission.Accessibility: permission.Granted}
	tt := newTester(v)
	if !tt.HasText("还需授权：蓝牙、语音识别") {
		t.Fatalf("banner missing: %q", tt.Texts())
	}
	if err := tt.Click("前往授权"); err != nil || v.Page != PermissionsPage {
		t.Fatalf("banner navigation: %v page %d", err, v.Page)
	}
	if err := tt.Click("授权"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("打开系统设置"); err != nil {
		t.Fatal(err)
	}
	if len(rec.requested) == 0 || rec.requested[0] != permission.Speech || len(rec.settings) == 0 || rec.settings[0] != permission.Bluetooth {
		t.Fatalf("intents %+v", rec)
	}
	if !tt.HasText("必需权限已就绪 1 / 3") {
		t.Fatalf("summary: %q", tt.Texts())
	}
	// Once all required grants succeed, onboarding offers 1-click return to Overview.
	v.Snapshot.Permissions = allGranted()
	tt.Frame()
	if err := tt.Click("开始使用"); err != nil || v.Page != VoicePage {
		t.Fatalf("onboarding done: %v page=%d", err, v.Page)
	}
}

func TestGeneralTabTogglesOpenAtLogin(t *testing.T) {
	var rec intents
	v := testView(&rec)
	tt := newTester(v)
	if err := tt.Click("配置"); err != nil || v.Page != SettingsPage || v.settingsTab != settingsGeneralTab {
		t.Fatalf("navigate: %v page %d tab %d", err, v.Page, v.settingsTab)
	}
	if err := tt.Click("登录时打开伊言"); err != nil || len(rec.login) != 1 || !rec.login[0] {
		t.Fatalf("enable: %v %v", err, rec.login)
	}
	v.Snapshot.OpenAtLogin = true
	tt.Frame()
	if err := tt.Click("登录时打开伊言"); err != nil || len(rec.login) != 2 || rec.login[1] {
		t.Fatalf("disable: %v %v", err, rec.login)
	}
	v.Snapshot.OpenAtLogin, v.Snapshot.LoginApproval = false, true
	tt.Frame()
	if err := tt.Click("打开登录项"); err != nil || rec.loginItems != 1 {
		t.Fatalf("login items: %v %d", err, rec.loginItems)
	}
}

func TestGeneralTabChoosesHotkeyAndAsksForMicrophone(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsGeneralTab)
	v.Snapshot.Hotkey = "shift+option"
	tt := newTester(v)
	if !tt.HasText("按住说话") {
		t.Fatalf("hotkey group: %q", tt.Texts())
	}
	if err := tt.Click("授权麦克风"); err != nil || len(rec.requested) != 1 || rec.requested[0] != permission.Microphone {
		t.Fatalf("request: %v %v", err, rec.requested)
	}
	if err := tt.Click("⌃ + ⌥"); err != nil || len(rec.hotkeys) != 1 || rec.hotkeys[0] != "control+option" {
		t.Fatalf("choose: %v %v", err, rec.hotkeys)
	}
	if err := tt.Click("关闭"); err != nil || len(rec.hotkeys) != 2 || rec.hotkeys[1] != "off" {
		t.Fatalf("off: %v %v", err, rec.hotkeys)
	}
	v.Snapshot.Permissions = permission.Set{permission.Microphone: permission.Denied}
	tt.Frame()
	if err := tt.Click("打开系统设置"); err != nil || len(rec.settings) != 1 || rec.settings[0] != permission.Microphone {
		t.Fatalf("settings: %v %v", err, rec.settings)
	}
	v.Snapshot.HotkeyBusy = true
	tt.Frame()
	if !tt.HasText("另一个伊言正在使用热键，退出后自动接管。") {
		t.Fatalf("busy note: %q", tt.Texts())
	}
	v.Snapshot.Hotkey = "off"
	tt.Frame()
	if tt.HasText("麦克风未授权") {
		t.Fatal("warning shown with the hotkey off")
	}
}

func TestGeneralTabCustomHotkey(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsGeneralTab)
	v.Snapshot.Hotkey = "shift+option"
	tt := newTester(v)
	if tt.HasText("组合键") {
		t.Fatal("picker open for a preset")
	}
	if err := tt.Click("自定义"); err != nil || len(rec.hotkeys) != 1 || rec.hotkeys[0] != "shift+option" {
		t.Fatalf("custom: %v %v", err, rec.hotkeys)
	}
	tt.Frame()
	if !tt.HasText("组合键") {
		t.Fatalf("picker: %q", tt.Texts())
	}
	if err := tt.Click("⌘"); err != nil || rec.hotkeys[len(rec.hotkeys)-1] != "command+shift+option" {
		t.Fatalf("add: %v %v", err, rec.hotkeys)
	}
	n := len(rec.hotkeys)
	tt.Click("⇧")
	tt.Click("⌥")
	if len(rec.hotkeys) != n+1 || rec.hotkeys[n] != "command+option" {
		t.Fatalf("shrink: %v", rec.hotkeys)
	}
	tt.Frame()
	if !tt.HasText("至少选择两个修饰键，才不会和平时的打字冲突。") {
		t.Fatalf("warning: %q", tt.Texts())
	}
	v2 := testView(&rec)
	v2.openSettings(settingsGeneralTab)
	v2.Snapshot.Hotkey = "control+shift+option"
	tt2 := newTester(v2)
	if !tt2.HasText("组合键") {
		t.Fatalf("saved custom: %q", tt2.Texts())
	}
}

func TestGeneralTabHistoryShortcutPresetsCustomAndErrors(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsGeneralTab)
	v.Snapshot.HistoryShortcut = "Ctrl+Alt+H"
	tt := newTester(v)
	if !tt.HasText("快速打开记录") {
		t.Fatalf("history shortcut group missing: %q", tt.Texts())
	}

	// Switch to another preset.
	if err := tt.Click("⌃ + ⇧ + H"); err != nil || len(rec.historyShortcuts) != 1 || rec.historyShortcuts[0] != "Ctrl+Shift+H" {
		t.Fatalf("preset select: %v %v", err, rec.historyShortcuts)
	}
	v.Snapshot.HistoryShortcut = "Ctrl+Shift+H"
	tt.Frame()

	// Turn off via accessible label.
	if err := tt.Click("关闭打开记录快捷键"); err != nil || len(rec.historyShortcuts) != 2 || rec.historyShortcuts[1] != "off" {
		t.Fatalf("off: %v %v", err, rec.historyShortcuts)
	}
	v.Snapshot.HistoryShortcut = "off"
	tt.Frame()

	// Enter custom mode from Off: starts recording and pauses global shortcut.
	if err := tt.Click("自定义打开记录快捷键"); err != nil {
		t.Fatalf("custom click: %v", err)
	}
	tt.Frame()
	if !v.historyShortcutRecording || len(rec.historyRecording) != 1 || !rec.historyRecording[0] {
		t.Fatalf("recording did not start: active=%v log=%v", v.historyShortcutRecording, rec.historyRecording)
	}
	if !tt.HasText("请按下新的快捷键…（按 Esc 取消）") {
		t.Fatalf("recording prompt missing: %q", tt.Texts())
	}

	// Reject a bare / shift-only key and show a validation hint while keeping recording active.
	tt.Key(ui.Shift, ui.KeyR)
	tt.Frame()
	if !v.historyShortcutRecording || !tt.HasText("请搭配 ⌘、⌃ 或 ⌥ 修饰键，并避免系统保留快捷键。") {
		t.Fatalf("invalid shortcut not rejected cleanly: recording=%v texts=%q", v.historyShortcutRecording, tt.Texts())
	}

	// Capture a valid custom shortcut: saves it and stops recording.
	tt.Key(ui.Super|ui.Shift, ui.KeyR)
	tt.Frame()
	if v.historyShortcutRecording || rec.historyShortcuts[len(rec.historyShortcuts)-1] != "Super+Shift+R" {
		t.Fatalf("custom capture failed: recording=%v shortcuts=%v", v.historyShortcutRecording, rec.historyShortcuts)
	}
	if len(rec.historyRecording) < 2 || rec.historyRecording[len(rec.historyRecording)-1] {
		t.Fatalf("recording not resumed after capture: %v", rec.historyRecording)
	}
	v.Snapshot.HistoryShortcut = "Super+Shift+R"
	tt.Frame()
	if !tt.HasText("⌘ + ⇧ + R") || !tt.HasText("重新录制") {
		t.Fatalf("saved custom label missing: %q", tt.Texts())
	}

	// Re-enter recording and cancel with Escape.
	if err := tt.Click("重新录制"); err != nil {
		t.Fatalf("re-record click: %v", err)
	}
	tt.Frame()
	if !v.historyShortcutRecording {
		t.Fatal("expected recording active after clicking 重新录制")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.historyShortcutRecording {
		t.Fatal("Escape did not cancel recording")
	}

	// Leaving the General tab while recording stops recording and resumes the shortcut.
	if err := tt.Click("重新录制"); err != nil {
		t.Fatalf("re-record click 2: %v", err)
	}
	tt.Frame()
	v.settingsTab = settingsAITab
	tt.Frame()
	if v.historyShortcutRecording || rec.historyRecording[len(rec.historyRecording)-1] {
		t.Fatalf("tab switch left recording active: %v %v", v.historyShortcutRecording, rec.historyRecording)
	}

	// Registration error notice appears when enabled and hides when off.
	v.settingsTab = settingsGeneralTab
	v.Snapshot.HistoryShortcutError = "快捷键 ⌘ + ⇧ + R 注册失败，可能已被其他应用占用，请更换组合。"
	tt.Frame()
	if !tt.HasText(v.Snapshot.HistoryShortcutError) {
		t.Fatalf("registration error missing: %q", tt.Texts())
	}
	v.Snapshot.HistoryShortcut = "off"
	v.historyShortcutCustom = false
	tt.Frame()
	if tt.HasText(v.Snapshot.HistoryShortcutError) {
		t.Fatal("registration error shown while shortcut is off")
	}
}

func TestAdvancedAISectionHoldsJevAndRouting(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.Snapshot.Config.Engine = "remote"
	tt := ui.NewTester(v.Draw, 1120, 2000)
	tt.SetDark(true)
	tt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})
	// Folded by default: neither Jev nor routing/wire options clutter the screen.
	if tt.HasText("同音词判断") || tt.HasText("优先顺序") || tt.HasText("Responses") {
		t.Fatalf("advanced fields visible while collapsed: %q", tt.Texts())
	}
	if err := tt.Click("高级参数（接口格式、供应商路由、同音词校验）"); err != nil || !v.advancedAIOpen {
		t.Fatalf("expand advanced: %v", err)
	}
	// Remote advanced wire format & routing work inside Advanced.
	if err := tt.Click("Responses"); err != nil || v.Config.API != refinement.APIResponses {
		t.Fatalf("api: %v %q", err, v.Config.API)
	}
	if err := tt.Click("以流式请求"); err != nil || !v.Config.Stream {
		t.Fatalf("stream: %v %+v", err, v.Config)
	}
	if err := tt.Click("不允许其他供应商"); err != nil || !v.Config.ProviderStrict {
		t.Fatalf("strict: %v %+v", err, v.Config)
	}
	v.Config.Endpoint, v.Config.Model = "https://provider.example/v1", "m"
	v.Config.ProviderOrder = "antdigital, bigmodel"
	tt.Frame()
	if err := tt.Click("保存高级参数"); err != nil || rec.configure != 1 {
		t.Fatalf("save advanced: %v", err)
	}
	if got := rec.configured[0]; !got.Stream || got.ProviderOrder != "antdigital, bigmodel" || !got.ProviderStrict || got.API != refinement.APIResponses {
		t.Fatalf("saved %+v", got)
	}
	// Jev homophone checker works cleanly inside Advanced.
	if tt.HasText("api.typesafe.ai") {
		t.Fatal("privacy notice while off")
	}
	if err := tt.Click("启用 Jev 词库判断"); err != nil || !v.Jev.Enabled {
		t.Fatalf("switch: %v %+v", err, v.Jev)
	}
	if !tt.HasText("api.typesafe.ai") {
		t.Fatalf("privacy notice missing: %q", tt.Texts())
	}
	if err := tt.Click("支付宝 MaaS"); err != nil || v.Jev.Endpoint != "https://maas-api.antdigital.com/v1/systemone" || v.Jev.Model != "jev-1.13" {
		t.Fatalf("preset: %v %+v", err, v.Jev)
	}
	tt.Frame()
	if !tt.HasText("发送到 maas-api.antdigital.com") {
		t.Fatalf("privacy notice names the provider: %q", tt.Texts())
	}
	if err := tt.Click("保存校验设置"); err != nil || len(rec.jevSaved) != 1 || !rec.jevSaved[0].Enabled || rec.jevSaved[0].Endpoint != "https://maas-api.antdigital.com/v1/systemone" {
		t.Fatalf("save jev: %v %+v", err, rec.jevSaved)
	}
	v.Snapshot.JevFeedback, v.Snapshot.JevFeedbackOK, v.Snapshot.JevFeedbackFor = "设置已保存", true, v.Jev
	tt.Frame()
	if !tt.HasText("设置已保存") {
		t.Fatalf("feedback: %q", tt.Texts())
	}
}

func TestDisplayDeviceNameMapsCachedBluetoothNames(t *testing.T) {
	for _, name := range []string{"Go Voice", "伊言", "YiYan", "Yi Yan"} {
		if got := DisplayDeviceName(name); got != "Yi Yan" {
			t.Fatalf("DisplayDeviceName(%q) = %q", name, got)
		}
	}
	if got := DisplayDeviceName("FoloToy AI Passport"); got != "FoloToy AI Passport" {
		t.Fatalf("other names must stay: %q", got)
	}
}

func TestRecognitionOpenAIEngine(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsAITab)
	v.ASR = asr.Choices[1].Config
	v.asrSecret = "alipay-key"
	tt := newTester(v)
	_ = tt.Click("选择识别引擎")
	if err := tt.Click("OpenAI 兼容接口"); err != nil || v.ASR.Engine != asr.EngineOpenAI {
		t.Fatalf("choose OpenAI: %v %+v", err, v.ASR)
	}
	if v.asrSecret != "" || !tt.HasText("识别端点") || !tt.HasText("识别模型") || !tt.HasText("非流式（HTTP）") || !tt.HasText("流式（WebSocket）") {
		t.Fatalf("OpenAI form or leaked key: %q", tt.Texts())
	}
	if v.ASR.Stream {
		t.Fatalf("OpenAI should default to non-streaming: %+v", v.ASR)
	}
	if err := tt.Click("流式（WebSocket）"); err != nil || !v.ASR.Stream {
		t.Fatalf("toggle OpenAI stream: %v %+v", err, v.ASR)
	}
	v.ASR.Endpoint = "https://nvssh.catke.com/v1"
	v.ASR.Model = "qwen3-asr-1.7b"
	v.asrSecret = "openai-key"
	tt.Frame()
	if !slices.Contains(rec.keyChecks, "asr:openai:https://nvssh.catke.com/v1") {
		t.Fatalf("key check not requested: %v", rec.keyChecks)
	}
	if err := tt.Click("测试连接"); err != nil || len(rec.asrTested) != 1 || rec.asrTested[0] != v.ASR || !rec.asrTested[0].Stream {
		t.Fatalf("test OpenAI: %v %+v", err, rec.asrTested)
	}
	if err := tt.Click("保存并启用"); err != nil || len(rec.asrSaved) != 1 || rec.asrSaved[0] != v.ASR || !rec.asrSaved[0].Stream || rec.asrKeys[0] != "openai-key" {
		t.Fatalf("save OpenAI: %v %+v", err, rec)
	}
}

func TestGeneralTabSwitchesAppearance(t *testing.T) {
	var rec intents
	v := testView(&rec)
	v.openSettings(settingsGeneralTab)
	tt := newTester(v)

	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click light: %v", err)
	}
	if !slices.Equal(rec.appearances, []string{AppearanceLight}) {
		t.Fatalf("appearances after light = %v", rec.appearances)
	}
	v.Snapshot.Appearance = AppearanceLight
	tt.Frame()
	lightPx := tt.Image().RGBAAt(1110, 10)
	if lightPx.R < 225 || lightPx.G < 225 || lightPx.B < 235 {
		t.Fatalf("light canvas pixel = %+v, want luminous alabaster-blue", lightPx)
	}

	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click dark: %v", err)
	}
	v.Snapshot.Appearance = AppearanceDark
	tt.SetDark(false)
	tt.Frame()
	darkPx := tt.Image().RGBAAt(1110, 10)
	if darkPx.R > 30 || darkPx.G > 30 || darkPx.B > 35 {
		t.Fatalf("dark canvas pixel = %+v, want deep obsidian", darkPx)
	}

	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("click system: %v", err)
	}
	v.Snapshot.Appearance = AppearanceSystem
	tt.SetDark(false)
	tt.Frame()
	sysLightPx := tt.Image().RGBAAt(1110, 10)
	if sysLightPx.R < 225 || sysLightPx.G < 225 || sysLightPx.B < 235 {
		t.Fatalf("system light canvas pixel = %+v, want luminous alabaster-blue", sysLightPx)
	}
	if !slices.Equal(rec.appearances, []string{AppearanceLight, AppearanceDark, AppearanceSystem}) {
		t.Fatalf("appearances = %v", rec.appearances)
	}
}

func TestDisplayStatusAndSubtleHeaderNotice(t *testing.T) {
	for raw, want := range map[string]string{
		"":                                      "",
		"inserted":                              "",
		"disabled":                              "",
		"refined":                               "",
		"Application exiting":                   "",
		"Cancelled":                             "已取消",
		"Empty transcription":                   "没有识别出文字",
		"Speech cancelled or unavailable":       "语音识别不可用或已中断",
		"Speech start timeout":                  "语音识别启动超时",
		"Processing timeout":                    "识别或润色超时",
		"Disconnected; transcript not inserted": "设备断开，文字没有插入",
		"timeout; original retained":            "AI 润色超时，已保留原文",
		"engine unavailable; original retained": "AI 润色暂不可用，已保留原文",
		"fidelity fallback":                     "AI 润色偏离原意，已保留原文",
		"clipboard only":                        "未能直接输入，文字已复制到剪贴板",
		"clipboard only; modifiers held":        "修饰键未松开，文字已复制到剪贴板",
		"clipboard only; target changed":        "目标窗口已切换，文字已复制到剪贴板",
		"clipboard only; target unavailable":    "目标窗口不可用，文字已复制到剪贴板",
		"公共词库暂不可用，已继续使用个人词库。 disabled":                   "公共词库暂不可用，已继续使用个人词库。",
		"公共词库暂不可用，已继续使用个人词库。 timeout; original retained": "公共词库暂不可用，已继续使用个人词库。 AI 润色超时，已保留原文",
	} {
		if got := DisplayStatus(raw); got != want {
			t.Errorf("DisplayStatus(%q) = %q, want %q", raw, got, want)
		}
	}

	var rec intents
	v := testView(&rec)
	dismissed := 0
	v.Actions.DismissStatus = func() {
		dismissed++
		v.Snapshot.Status = ""
	}
	v.Snapshot.Permissions = allGranted()
	tt := ui.NewTester(v.Draw, 1120, 840)
	tt.SetTitleBar(ui.TitleBar{Height: TitleBarHeight, Left: 78})

	// Routine outcomes ("inserted", "refined", "disabled") stay completely silent.
	for _, s := range []string{"inserted", "refined", "disabled"} {
		v.Snapshot.Status = s
		tt.Frame()
		if tt.HasText(s) {
			t.Fatalf("routine status %q leaked into UI: %q", s, tt.Texts())
		}
	}

	// Non-routine status renders in Chinese inside the top title bar (never over bottom content) and dismisses on click.
	v.Snapshot.Status = "clipboard only"
	tt.Frame()
	if dir := os.Getenv("GOVOICE_UI_SNAPSHOTS"); dir != "" {
		v.Snapshot.Appearance = AppearanceLight
		tt.Frame()
		if f, err := os.Create(filepath.Join(dir, "header-notice-light.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			f.Close()
		}
	}
	wantText := "未能直接输入，文字已复制到剪贴板"
	rect, ok := tt.Find(wantText)
	if !ok || tt.HasText("clipboard only") {
		t.Fatalf("localized header notice missing: %q", tt.Texts())
	}
	if rect.Y+rect.H > TitleBarHeight {
		t.Fatalf("notice rect %+v rendered outside title bar height %d", rect, TitleBarHeight)
	}
	if err := tt.Click(wantText); err != nil || dismissed != 1 || tt.HasText(wantText) {
		t.Fatalf("dismiss notice: err=%v dismissed=%d texts=%q", err, dismissed, tt.Texts())
	}
}

func TestVocabularyEditLearnAppStylesAndOnlineHotwordsControls(t *testing.T) {
	var rec intents
	v := testView(&rec)
	var editLearnToggles []bool
	var hotwordToggles []bool
	var savedProfiles []learning.AppProfile
	v.Actions.SetEditLearn = func(on bool) { editLearnToggles = append(editLearnToggles, on) }
	v.Actions.SetOnlineHotwords = func(on bool) { hotwordToggles = append(hotwordToggles, on) }
	v.Actions.PutAppProfile = func(p learning.AppProfile) { savedProfiles = append(savedProfiles, p) }

	v.Page = VocabularyPage
	v.Snapshot.Learn = true
	v.Snapshot.EditLearn = true
	v.Snapshot.CurrentAppID = "com.todesktop.230313mzl4w4u92"
	v.Snapshot.CurrentAppName = "Cursor"
	v.Snapshot.Terms = []vocabulary.Term{{Term: "Claude", NormalizedTerm: "claude", Source: "edit", Weight: 45}}
	v.Snapshot.AppProfiles = []learning.AppProfile{{
		AppID:       "com.todesktop.230313mzl4w4u92",
		AppName:     "Cursor",
		Style:       "中英文之间不加空格",
		AutoLearned: true,
		Enabled:     true,
	}}

	tt := newTester(v)
	if !tt.HasText("改字学会") || !tt.HasText("插字后改字自动学习") {
		t.Fatalf("missing edit-learn UI elements: %q", tt.Texts())
	}
	if err := tt.Click("开启插字后改字学习"); err != nil || !slices.Equal(editLearnToggles, []bool{false}) {
		t.Fatalf("toggle edit-learn: err=%v got=%v", err, editLearnToggles)
	}

	// Switch to App Styles sub-tab.
	if err := tt.Click("应用文风 · 1"); err != nil {
		t.Fatalf("open app styles tab: %v", err)
	}
	if !tt.HasText("中英文之间不加空格") || !tt.HasText("自动归纳") {
		t.Fatalf("app style row missing: %q", tt.Texts())
	}

	// Switch to AI Settings with Doubao ASR selected and toggle Online Hotwords.
	v.Page = SettingsPage
	v.settingsTab = settingsAITab
	v.ASR = asr.Choices[5].Config // Doubao Seed-ASR 2.0
	tt.Frame()
	if !tt.HasText("动态热词增强") {
		t.Fatalf("online hotwords row missing for Doubao: %q", tt.Texts())
	}
	if err := tt.Click("向在线识别发送个人高频热词"); err != nil || !slices.Equal(hotwordToggles, []bool{true}) {
		t.Fatalf("toggle online hotwords: err=%v got=%v", err, hotwordToggles)
	}
}

func TestXASRRecognitionCardAndPermissionExemption(t *testing.T) {
	var rec intents
	v := testView(&rec)
	var (
		downloaded []string
		cancelled  int
		deleted    []string
		mirrors    []string
		hwToggles  []bool
	)
	v.Actions.DownloadXASR = func(tier string) { downloaded = append(downloaded, tier) }
	v.Actions.CancelXASR = func() { cancelled++ }
	v.Actions.DeleteXASR = func(tier string) { deleted = append(deleted, tier) }
	v.Actions.SetXASRMirror = func(m string) { mirrors = append(mirrors, m) }
	v.Actions.SetXASRHotwords = func(on bool) { hwToggles = append(hwToggles, on) }

	v.Snapshot.Permissions = permission.Set{
		permission.Bluetooth:     permission.Granted,
		permission.Speech:        permission.Denied,
		permission.Accessibility: permission.Granted,
	}
	v.Snapshot.XASRMirror = xasr.MirrorAuto
	v.Snapshot.XASRHotwords = true
	v.Snapshot.XASRDownload = xasr.DownloadSnapshot{
		Tiers: map[string]xasr.TierStatus{
			xasr.Tier960: {Tier: xasr.Tier960, Installed: false},
			xasr.Tier480: {Tier: xasr.Tier480, Installed: false},
		},
	}

	v.openSettings(settingsAITab)
	tt := newTester(v)

	if !tt.HasText("还需 1 项授权") {
		t.Fatalf("expected missing Speech grant warning under Apple local: %q", tt.Texts())
	}

	if err := tt.Click("选择识别引擎"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("X-ASR 本地离线（中英混说）"); err != nil {
		t.Fatalf("choose X-ASR: %v", err)
	}
	v.Snapshot.ASR = v.ASR
	tt.Frame()

	if v.ASR.Engine != asr.EngineXASR || v.ASR.Model != asr.XASRModel960 {
		t.Fatalf("unexpected drafted X-ASR config: %+v", v.ASR)
	}
	if tt.HasText("还需 1 项授权") || !tt.HasText("X-ASR 模型待下载") {
		t.Fatalf("expected Speech exemption and pending download pill: %q", tt.Texts())
	}

	if err := tt.Click("选择模型下载镜像"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("ModelScope 魔搭（国内镜像 ~615 MB）"); err != nil || !slices.Equal(mirrors, []string{xasr.MirrorModelScope}) {
		t.Fatalf("select ModelScope mirror: err=%v mirrors=%v", err, mirrors)
	}
	if err := tt.Click("下载模型"); err != nil || !slices.Equal(downloaded, []string{xasr.Tier960}) {
		t.Fatalf("download click: err=%v downloaded=%v", err, downloaded)
	}

	v.Snapshot.XASRDownload.ActiveTier = xasr.Tier960
	v.Snapshot.XASRDownload.Phase = "downloading"
	v.Snapshot.XASRDownload.Progress = 0.42
	v.Snapshot.XASRDownload.ActiveMirror = "ModelScope 魔搭"
	tt.Frame()
	if !tt.HasText("正在下载 X-ASR · 42%") {
		t.Fatalf("missing download progress pill: %q", tt.Texts())
	}
	if err := tt.Click("取消下载"); err != nil || cancelled != 1 {
		t.Fatalf("cancel download: err=%v cancelled=%d", err, cancelled)
	}

	v.Snapshot.XASRDownload.ActiveTier = ""
	v.Snapshot.XASRDownload.Tiers[xasr.Tier960] = xasr.TierStatus{
		Tier:       xasr.Tier960,
		Installed:  true,
		TotalBytes: 192 * 1024 * 1024,
		Quantized:  true,
	}
	v.Snapshot.XASREngine = xasr.EngineStatus{LoadedTier: xasr.Tier960}
	tt.Frame()
	if !tt.HasText("常驻就绪") || !tt.HasText("X-ASR 离线模型已就绪") {
		t.Fatalf("missing resident ready state: %q", tt.Texts())
	}
	if err := tt.Click("开启 X-ASR 本地动态热词增强"); err != nil || !slices.Equal(hwToggles, []bool{false}) {
		t.Fatalf("toggle X-ASR hotwords: err=%v got=%v", err, hwToggles)
	}
	if err := tt.Click("删除模型"); err != nil || !slices.Equal(deleted, []string{xasr.Tier960}) {
		t.Fatalf("delete model: err=%v deleted=%v", err, deleted)
	}

	v.settingsTab = settingsPermTab
	tt.Frame()
	if !tt.HasText("全部就绪 · 2 / 2") {
		t.Fatalf("expected 2/2 required permissions ready on Permissions tab: %q", tt.Texts())
	}
}
