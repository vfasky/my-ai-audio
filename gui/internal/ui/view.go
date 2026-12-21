// Package ui renders snapshots and emits user intentions; it owns no native sessions.
package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/asr"
	"github.com/vfasky/my-ai-audio/gui/internal/firmware"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
	"github.com/vfasky/my-ai-audio/gui/internal/hotkey"
	"github.com/vfasky/my-ai-audio/gui/internal/jev"
	"github.com/vfasky/my-ai-audio/gui/internal/learning"
	"github.com/vfasky/my-ai-audio/gui/internal/permission"
	"github.com/vfasky/my-ai-audio/gui/internal/protocol"
	"github.com/vfasky/my-ai-audio/gui/internal/refinement"
	"github.com/vfasky/my-ai-audio/gui/internal/shortcut"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
)

type Device struct{ ID, Name string }

// HistoryCorrection requests replacing a word or phrase inside a finished
// dictation entry, optionally saving the pair into the vocabulary rules.
type HistoryCorrection struct {
	EntryID   uint64
	StartRune int
	EndRune   int
	From      string
	To        string
	SaveRule  bool
}
type Snapshot struct {
	Install                                                                                           firmware.State
	SpeechActive                                                                                      bool
	Devices                                                                                           []Device
	Selected, Connection, Firmware, BundledFirmware, Phase, Partial, Original, Refined, Status, Model string
	Ready                                                                                             bool
	Meter                                                                                             protocol.Meter
	Terms                                                                                             []vocabulary.Term
	Replacements                                                                                      []vocabulary.Replacement
	// VocabFeedback is how the last import or export of the vocabulary ended.
	VocabFeedback    string
	VocabFeedbackOK  bool
	Packs            wordlists.Config
	PacksFeedback    string
	PacksFeedbackOK  bool
	PacksFeedbackFor wordlists.Config
	Config           refinement.Config
	Permissions      permission.Set
	// CanCommit: the dictation capsule may insert the ASR original now.
	CanCommit bool
	// Testing: the connection test of the OpenAI-compatible interface runs.
	Testing bool
	// Feedback is how the last action of the refinement section ended (test,
	// save, keychain), for FeedbackFor: it hides once the draft differs.
	Feedback    string
	FeedbackOK  bool
	FeedbackFor refinement.Config
	// ASR is the saved recognition engine. ASRTesting and ASRFeedback are
	// the connection test and the last action of the recognition section, for
	// ASRFeedbackFor.
	ASR            asr.Config
	ASRTesting     bool
	ASRFeedback    string
	ASRFeedbackOK  bool
	ASRFeedbackFor asr.Config
	// SavedKeys tells, per keychain account, whether an API key is saved
	// there; an account it lacks has not been looked up yet.
	SavedKeys map[string]bool
	// Jev is the saved vocabulary check; JevTesting and JevFeedback the
	// connection test and the last action of its section, for JevFeedbackFor.
	Jev             jev.Config
	JevTesting      bool
	JevFeedback     string
	JevFeedbackOK   bool
	JevFeedbackFor  jev.Config
	OpenAtLogin     bool
	LoginApproval   bool
	LoginFeedback   string
	LoginFeedbackOK bool
	// Hotkey is the saved chord held to record with the Mac microphone.
	// HotkeyBusy: another copy of go-voice (debug or release) owns it.
	Hotkey     string
	HotkeyBusy bool
	// HistoryShortcut is the saved global shortcut that opens the History page,
	// or shortcut.Off. HistoryShortcutError holds a registration error if macOS
	// could not bind the shortcut.
	HistoryShortcut      string
	HistoryShortcutError string
	// Appearance is "system", "light", or "dark".
	Appearance string
	// Learn: new words of dictations join the vocabulary. Learned are the
	// words the last dictation added, which the capsule offers to undo.
	Learn     bool
	EditLearn bool
	Learned   []string
	// OnlineHotwords opts into sending top-ranked personal vocabulary terms
	// to supported online recognition engines.
	OnlineHotwords bool
	// XASRMirror selects the model download mirror ("auto", "official",
	// "modelscope", "hf-mirror", "huggingface"); XASRHotwords enables local
	// contextual biasing for X-ASR; XASRDownload and XASREngine report model
	// download progress and resident recognizer status.
	XASRMirror   string
	XASRHotwords bool
	XASRDownload xasr.DownloadSnapshot
	XASREngine   xasr.EngineStatus
	// AppProfiles are per-application writing style preferences; CurrentAppID
	// and CurrentAppName identify the most recent external target application.
	AppProfiles    []learning.AppProfile
	CurrentAppID   string
	CurrentAppName string
	// Limit is how long a session may record; Limited: the session reached
	// it and ended its recording itself.
	Limit   time.Duration
	Limited bool
	// History are the dictations kept, newest first, those without words
	// left out; Now is the time they are shown against, the clock when zero.
	History []history.Entry
	Now     time.Time
}
type Actions struct {
	EnsureInstaller               func()
	FirmwareScan, FirmwareInstall func()
	FirmwareSelect                func(string)
	Scan, Forget, Cancel, Warmup  func()
	Select                        func(string)
	Put                           func(string, vocabulary.Term)
	Delete                        func(string)
	// PutReplacement saves a replacement in place of the one from previous.
	PutReplacement    func(previous string, r vocabulary.Replacement)
	DeleteReplacement func(from string)
	// ImportVocabulary and ExportVocabulary pick a JSON file and merge it
	// into, or write, the terms and replacements.
	ImportVocabulary, ExportVocabulary func()
	// UndoLearned removes the words the last dictation added; SetLearn turns
	// learning new words on or off; SetEditLearn toggles 10-second post-paste
	// edit observation; SetOnlineHotwords toggles online ASR hotword biasing.
	UndoLearned       func()
	SetLearn          func(bool)
	SetEditLearn      func(bool)
	SetOnlineHotwords func(bool)
	SetXASRMirror     func(string)
	SetXASRHotwords   func(bool)
	DownloadXASR      func(tier string)
	CancelXASR        func()
	DeleteXASR        func(tier string)
	PutAppProfile     func(learning.AppProfile)
	ToggleAppProfile  func(appID string, enabled bool)
	DeleteAppProfile  func(appID string)
	ConfigurePacks    func(wordlists.Config)
	// Configure saves the settings, and a typed API key to the keychain.
	Configure  func(refinement.Config, string)
	Credential func(string, string)
	// TestRemote checks the interface as the page shows it, with the typed
	// API key, else the saved one.
	TestRemote        func(refinement.Config, string)
	DeleteCredential  func(string)
	RequestPermission func(permission.Name)
	OpenSettings      func(permission.Name)
	// Commit skips refinement and inserts the ASR original.
	Commit func()
	// Quit quits the app, as the menu bar's Quit does.
	Quit func()
	// ConfigureASR saves the recognition engine, and a typed API key to the
	// keychain; TestASR checks the engine with the typed key, else the
	// saved one; DeleteASRKey removes the saved key.
	ConfigureASR func(asr.Config, string)
	TestASR      func(asr.Config, string)
	DeleteASRKey func()
	// CheckKey looks up, without reading it, whether the keychain holds a
	// key for an account, and records the answer in Snapshot.SavedKeys.
	CheckKey func(account string)
	// SetOpenAtLogin adds go-voice to the login items, or removes it;
	// OpenLoginItems opens them in System Settings.
	SetOpenAtLogin func(bool)
	// ConfigureJev saves the vocabulary check, and a typed API key to the
	// keychain under its endpoint; TestJev judges a fixed sample at the
	// drafted endpoint and model with the typed key, else the saved one;
	// DeleteJevKey removes the key saved for the drafted endpoint.
	ConfigureJev   func(jev.Config, string)
	TestJev        func(jev.Config, string)
	DeleteJevKey   func()
	OpenLoginItems func()
	// SetHotkey saves the chord held to record with the Mac microphone, or
	// hotkey.Off.
	SetHotkey func(string)
	// SetHistoryShortcut saves the global shortcut that opens the History page,
	// or shortcut.Off.
	SetHistoryShortcut func(string)
	// SetHistoryShortcutRecording pauses the global history shortcut while the
	// user is recording a custom combination in the settings view.
	SetHistoryShortcutRecording func(bool)
	// SetAppearance saves the appearance preference ("system", "light", or "dark").
	SetAppearance func(string)
	// DeleteHistory removes one dictation from the history; ClearHistory
	// all but a running one; CorrectHistory fixes a word in an entry and
	// optionally adds a replacement rule.
	DeleteHistory  func(uint64)
	ClearHistory   func()
	CorrectHistory func(HistoryCorrection)
	// DismissStatus clears the transient header status notice.
	DismissStatus func()
}

const (
	settingsGeneralTab = iota
	settingsAITab
	settingsDeviceTab
	settingsPermTab
)

type View struct {
	Page         int
	Snapshot     Snapshot
	Actions      Actions
	term, secret string
	// Inline editor for an existing vocabulary term row.
	editing, editTerm string
	editLocked        bool
	// The replacement add bar and inline row editor.
	from, to                      string
	editingFrom, editFrom, editTo string
	// The per-app style add bar and inline row editor.
	styleAppID, styleAppName, styleRule              string
	editingStyleApp, editStyleAppName, editStyleText string
	// vocabTab selects the active vocabulary sub-tab: terms, replacements, packs, app styles.
	vocabTab int
	// settingsTab selects the active tab in the unified Configuration Center.
	settingsTab int
	// overviewRange selects Weekly (0) vs Today (1) on Overview.
	overviewRange int
	locked        bool
	Config        refinement.Config
	// ASR is the recognition engine drafted on its section; asrSecret the
	// typed API key.
	ASR       asr.Config
	asrSecret string
	// asrSecrets and asrDrafts keep the key typed and the engine drafted
	// for each provider left in the drop-down, model and Omni address
	// included, so that trying another provider and coming back loses
	// neither.
	asrSecrets map[string]string
	asrDrafts  map[string]asr.Config
	// keyChecks are the keychain accounts already looked up.
	keyChecks map[string]bool
	// omniWorkspace and omniRegion draft the Omni address: the region is an
	// index of asr.OmniRegions, or len(asr.OmniRegions) for a custom address.
	omniWorkspace string
	omniRegion    int
	// Jev is the vocabulary check drafted under Advanced AI settings; jevSecret
	// is the typed API key.
	Jev       jev.Config
	Packs     wordlists.Config
	jevSecret string
	// advancedAIOpen expands wire format, streaming, routing, and Jev inside AI settings.
	advancedAIOpen bool
	// diagOpen expands BLE frame counters and model diagnostics inside Device settings.
	diagOpen bool
	Loaded   bool
	// AppIcon is the packaged app icon shown in the header.
	AppIcon *ui.Bitmap
	// hotkeyCustom is the custom chord picker being open; hotkeyDraft the
	// modifiers picked in it.
	hotkeyCustom bool
	hotkeyDraft  hotkey.Mods
	// historyShortcutCustom opens the custom shortcut recorder row;
	// historyShortcutRecording captures the next key combination pressed;
	// historyShortcutInvalid holds a validation hint for a rejected press.
	historyShortcutCustom    bool
	historyShortcutRecording bool
	historyShortcutInvalid   string
	// slide scrolls the words of the dictation capsule.
	slide slide
	// The history page: filter, search query, expanded entry, last copied,
	// shown count, and clear confirmation state.
	historyFilter    int
	historyQuery     string
	historyOpen      uint64
	historyCopied    uint64
	historyCorrected uint64
	historyShown     int
	historyConfirm   bool
	installerChecked bool
	dismissedStatus  string
	overviewMemo     overviewCache
	corr             correctionState
}

// TitleBarHeight is the inset title bar the window reserves for the traffic
// lights; the unified header aligns cleanly beside them.
const TitleBarHeight = 52

var dockItems = []struct {
	page   int
	id     string
	title  string
	icon   *ui.SVG
	accent bool
}{
	{VoicePage, "overview", "概览", iconGrid, false},
	{HistoryPage, "history", "记录", iconBarChart, false},
	{VocabularyPage, "vocabulary", "词库", iconSparkle, true},
	{SettingsPage, "settings", "配置", iconSliders, false},
}

var (
	engines      = []string{"local", "remote"}
	engineLabels = []string{"Apple 本地", "OpenAI 兼容接口"}
	apis         = []string{refinement.APIChat, refinement.APIResponses}
	apiLabels    = []string{"Chat Completions", "Responses"}
	modes        = []string{"off", "names", "light", "structured"}
	modeLabels   = []string{"关闭", "专名", "轻度", "结构化"}
)

func (v *View) openSettings(tab int) {
	v.Page = SettingsPage
	v.settingsTab = tab
}

// ResetInstallerCheck allows FirmwareHelper to be lazily re-requested the next
// time the Device & Firmware tab is opened after an idle shutdown.
func (v *View) ResetInstallerCheck() { v.installerChecked = false }

// PollsLogin reports whether the General tab showing Open at Login is active.
func (v *View) PollsLogin() bool {
	return v.Page == SettingsPage && v.settingsTab == settingsGeneralTab
}

// PollsPermissions reports whether a page showing optional permission states is active.
func (v *View) PollsPermissions() bool {
	return v.Page == PermissionsPage || (v.Page == SettingsPage && (v.settingsTab == settingsPermTab || v.settingsTab == settingsGeneralTab))
}

func (v *View) pageTitle() string {
	switch v.Page {
	case HistoryPage:
		return "记录"
	case VocabularyPage:
		return "词库"
	case SettingsPage:
		return "配置"
	case PermissionsPage:
		return "权限就绪"
	default:
		return "概览"
	}
}

func (v *View) Draw(c *ui.Context) {
	if !v.Loaded {
		v.Config = v.Snapshot.Config
		v.ASR = v.Snapshot.ASR
		v.syncOmni()
		v.Packs = v.Snapshot.Packs
		v.Jev = v.Snapshot.Jev
		v.Loaded = true
	}
	if v.historyShortcutRecording && (v.Page != SettingsPage || v.settingsTab != settingsGeneralTab) {
		v.setHistoryShortcutRecording(false)
		v.historyShortcutInvalid = ""
	}
	dark := resolveDark(v.Snapshot.Appearance, c.Theme().Dark)
	c.SetTheme(themeFor(dark))
	c.Root().Background(paletteFor(dark).canvas)

	ui.Box(c).Fill().Draw(drawAmbientCanvas).Children(func() {
		v.stage(c)
		v.topBar(c)
		v.floatingDock(c)
	})
}

// stage holds the scrollable centered viewport over the seamless canvas.
func (v *View) stage(c *ui.Context) {
	ui.Scroll(c).Fill().ScrollbarInsets(TitleBarHeight, 0, 96).Children(func() {
		ui.Column(c).Padding(TitleBarHeight+16, 32, 112).AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(940).Gap(22).Children(func() {
				switch v.Page {
				case VoicePage:
					v.overview(c)
				case HistoryPage:
					v.history(c)
				case VocabularyPage:
					v.vocabulary(c)
				case SettingsPage:
					v.settings(c)
				case PermissionsPage:
					v.permissions(c)
				default:
					v.overview(c)
				}
			})
		})
	})
}

// topBar floats across the top of the unified canvas beside the macOS traffic
// lights: brand identity + current section on the left, live readiness pill
// and circular quit button on the right.
func (v *View) topBar(c *ui.Context) {
	pal := palOf(c)
	bar := c.TitleBar()
	leftPad := max(bar.Left+12, float32(20))
	rightPad := max(bar.Right+20, float32(20))

	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(TitleBarHeight + 12).PassThrough().Material(glass.ScrollEdge{})
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(TitleBarHeight).Padding(0, rightPad, 0, leftPad).Gap(10).DragWindow().Children(func() {
		if v.AppIcon != nil {
			ui.Box(c).Size(28, 28).Radius(14).Background(pick(c.Theme().Dark, ui.Transparent, pal.primaryBg)).
				Border(1, pal.pillBorder).Center().Clip().Shrink(0).Children(func() {
				ui.Image(c, v.AppIcon).Size(28, 28).Fit(ui.Contain).Label("伊言")
			})
		} else {
			ui.Box(c).Size(28, 28).Radius(14).Background(pal.badgePeach).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconWave).Size(14, 14).TextColor(pal.badgePeachFg)
			})
		}
		ui.Text(c, "伊言").FontSize(14.5).FontWeight(650).SingleLine()
		ui.Text(c, "·").FontSize(14).TextColor(pal.faint).SingleLine()
		ui.Text(c, v.pageTitle()).FontSize(14.5).FontWeight(550).TextColor(pal.subtle).SingleLine().Grow(1).MinWidth(0)

		v.headerNotice(c)
		v.headerStatusPill(c)

		// Quitting would interrupt a firmware write.
		busy := v.Snapshot.Install.Busy()
		tip := "退出 伊言"
		if busy {
			tip = "固件安装中，完成后才能退出"
		}
		if circleButton(c, "quit", "退出 伊言", tip, iconPower, busy) {
			v.Actions.Quit()
		}
	})
}

func missingPermissions(s Snapshot) []permission.Name {
	return s.Permissions.MissingFor(s.ASR.UsesAppleSpeech())
}

func xasrHeaderStatus(s Snapshot) (string, modelState) {
	tier := xasr.NormalizeTier(s.ASR.Model)
	if s.XASRDownload.ActiveTier == tier {
		if s.XASRDownload.Phase == "extracting" {
			return "正在解压 X-ASR 模型", modelPreparing
		}
		return fmt.Sprintf("正在下载 X-ASR · %.0f%%", s.XASRDownload.Progress*100), modelPreparing
	}
	if s.XASREngine.LoadingTier == tier {
		return "正在加载 X-ASR 离线模型", modelPreparing
	}
	if s.XASREngine.LoadedTier == tier {
		return "X-ASR 离线模型已就绪", modelReady
	}
	if st, ok := s.XASRDownload.Tiers[tier]; ok && st.Installed {
		if s.XASREngine.Error != "" {
			return "X-ASR 模型加载失败", modelFailed
		}
		return "X-ASR 离线模型已就绪", modelReady
	}
	return "X-ASR 模型待下载", modelFailed
}

// headerStatusPill summarizes operational readiness in plain Chinese and jumps
// straight to the right page when clicked.
func (v *View) headerStatusPill(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	missing := len(missingPermissions(s))
	live, working := isLive(s.Phase), isWorking(s.Phase)

	var (
		dot    ui.Color
		text   string
		bg     = pal.tile
		fg     = pal.subtle
		border = pal.cardBorder
		target = func() { v.openSettings(settingsAITab) }
	)

	switch {
	case live:
		dot, text = ui.Hex("#FFFFFF"), "正在聆听 · "+clock(s.Meter.Duration())
		bg, fg, border = pal.blue, ui.Hex("#FFFFFF"), pal.blue
		target = func() { v.Page = VoicePage }
	case working:
		dot, text = pal.orange, phaseLabel(s.Phase)
		bg, fg, border = pal.orangeSoft, pal.warnText, pal.peachBorder
		target = func() { v.Page = VoicePage }
	case s.Install.Busy():
		dot, text = pal.orange, "固件安装中"
		bg, fg, border = pal.orangeSoft, pal.warnText, pal.peachBorder
		target = func() { v.openSettings(settingsDeviceTab) }
	case missing > 0:
		dot, text = pal.orange, fmt.Sprintf("还需 %d 项授权", missing)
		bg, fg, border = pal.orangeSoft, pal.warnText, pal.peachBorder
		target = func() { v.Page = PermissionsPage }
	case s.ASR.Online():
		dot, text = pal.green, "在线识别 · "+s.ASR.Provider()
	case s.ASR.IsXASR():
		lbl, st := xasrHeaderStatus(s)
		text = lbl
		dot = pick(st == modelReady, pal.green, pick(st == modelFailed, pal.orange, pal.blue))
	default:
		lbl, st := modelStatus(s.Model)
		text = lbl
		dot = pick(st == modelReady, pal.green, pick(st == modelFailed, pal.red, pal.faint))
	}

	b := ui.ButtonBase(c.Key("header-status")).Height(34).PaddingX(14).Gap(8).Radius(17).
		Background(bg).Border(1, border).Shadow(0, 4, 14, 0, pal.tileShadow).Shrink(0).Label(text)
	if b.Hovered() && !live {
		b.Background(pal.pillHover)
	}
	b.Children(func() {
		statusDot(c, dot)
		ui.Text(c, text).FontSize(12).FontWeight(550).TextColor(fg).SingleLine().MaxWidth(240)
	})
	if b.Clicked() {
		target()
	}
}

// DisplayStatus translates internal session, bridge, and refinement status
// codes into concise Chinese, returning "" for routine completions ("inserted",
// "refined", "disabled") that need no user-facing notice.
func DisplayStatus(raw string) string {
	s := strings.TrimSpace(raw)
	switch s {
	case "", "inserted", "disabled", "refined", "Application exiting":
		return ""
	case "Cancelled", "已取消":
		return "已取消"
	case "Empty transcription":
		return "没有识别出文字"
	case "Speech cancelled or unavailable":
		return "语音识别不可用或已中断"
	case "Speech start timeout":
		return "语音识别启动超时"
	case "Processing timeout":
		return "识别或润色超时"
	case "Disconnected; transcript not inserted":
		return "设备断开，文字没有插入"
	case "Device error":
		return "设备出错"
	case "Early audio buffer overflow":
		return "语音启动过慢，前段音频缓冲已满"
	case "invalid protocol data", "Invalid BLE control":
		return "蓝牙数据异常"
	case "audio recovery or session limit exceeded":
		return "音频传输超出限制"
	case "Speech bridge exited", "Speech pipe unavailable":
		return "语音服务连接中断"
	case "Bluetooth pipe unavailable":
		return "蓝牙服务连接中断"
	case "SpeechBridge failed to launch":
		return "语音组件启动失败"
	case "BluetoothHelper failed to launch":
		return "蓝牙组件启动失败"
	case "Application support unavailable":
		return "无法访问应用数据目录"
	case "Vocabulary load failed":
		return "词库加载失败"
	case "Vocabulary save failed":
		return "词库保存失败"
	case "invalid mode":
		return "润色模式无效，已保留原文"
	case "timeout; original retained":
		return "AI 润色超时，已保留原文"
	case "engine unavailable; original retained":
		return "AI 润色暂不可用，已保留原文"
	case "fidelity fallback":
		return "AI 润色偏离原意，已保留原文"
	case "clipboard only":
		return "未能直接输入，文字已复制到剪贴板"
	case "clipboard only; target unavailable":
		return "目标窗口不可用，文字已复制到剪贴板"
	case "clipboard only; modifiers held":
		return "修饰键未松开，文字已复制到剪贴板"
	case "clipboard only; target changed":
		return "目标窗口已切换，文字已复制到剪贴板"
	}
	if strings.HasPrefix(s, "clipboard") {
		return "未能直接输入，文字已复制到剪贴板"
	}
	for _, suffix := range []struct{ raw, zh string }{
		{" disabled", ""},
		{" refined", ""},
		{" invalid mode", " 润色模式无效，已保留原文"},
		{" timeout; original retained", " AI 润色超时，已保留原文"},
		{" engine unavailable; original retained", " AI 润色暂不可用，已保留原文"},
		{" fidelity fallback", " AI 润色偏离原意，已保留原文"},
	} {
		if strings.HasSuffix(s, suffix.raw) {
			return strings.TrimSpace(strings.TrimSuffix(s, suffix.raw)) + suffix.zh
		}
	}
	return s
}

// headerNotice quietly surfaces non-routine warnings or fallback hints inside
// the title bar without overlapping page content or floating above the dock.
func (v *View) headerNotice(c *ui.Context) {
	msg := DisplayStatus(v.Snapshot.Status)
	if msg == "" {
		v.dismissedStatus = ""
		return
	}
	if msg == "已取消" || v.Snapshot.SpeechActive {
		return
	}
	if v.dismissedStatus != "" {
		if v.dismissedStatus == msg {
			return
		}
		v.dismissedStatus = ""
	}
	pal := palOf(c)
	b := ui.ButtonBase(c.Key("header-notice")).Height(28).PaddingX(10).Gap(6).Radius(14).
		Shrink(0).Label(msg).Tooltip(msg + "（点击关闭）")
	b.Background(pick(b.Hovered(), pal.pill, ui.Transparent))
	b.Children(func() {
		ui.Box(c).Size(5, 5).Radius(2.5).Background(pal.orange).Shrink(0)
		ui.Text(c, msg).FontSize(12).FontWeight(450).TextColor(pal.muted).SingleLine().MaxWidth(280)
	})
	if b.Clicked() {
		v.dismissedStatus = msg
		if v.Actions.DismissStatus != nil {
			v.Actions.DismissStatus()
		}
	}
}

// floatingDock is the 4-destination frosted capsule dock anchored at the
// bottom center, mirroring the reference design's pill dock (solid ink active
// state + warm-peach halo on the AI/Vocabulary button).
func (v *View) floatingDock(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	needsAttention := len(missingPermissions(s)) > 0 || firmware.NeedsUpdate(s.Firmware, s.BundledFirmware)

	ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(92).PassThrough().Material(glass.ScrollEdge{Bottom: true})
	ui.Row(c.Key("dock")).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(18).Height(58).Padding(6).Gap(6).
		Radius(29).Background(pal.dock).Border(1, pal.dockBorder).Shadow(0, 12, 32, 0, pal.dockShadow).Children(func() {
		for _, item := range dockItems {
			active := v.Page == item.page || (item.page == SettingsPage && v.Page == PermissionsPage)
			b := ui.ButtonBase(c.Key("dock-" + item.id)).Height(46).PaddingX(18).Gap(8).Radius(23).
				Shrink(0).Justify(ui.Center).Label(item.title)
			if item.page == HistoryPage && shortcut.Enabled(s.HistoryShortcut) {
				b.Tooltip("记录（" + shortcut.Label(s.HistoryShortcut) + "）")
			}
			fg := pal.subtle
			switch {
			case active:
				fg = pal.primaryFg
				b.Background(pick(b.Hovered(), pal.primaryHover, pal.primaryBg))
			case item.accent:
				fg = pal.dockAccentFg
				b.Background(pick(b.Hovered(), pal.badgePeach, pal.dockAccentBg))
			case b.Hovered():
				fg = pal.text
				b.Background(pal.pillHover)
			default:
				b.Background(ui.Transparent)
			}
			b.TextColor(fg).Children(func() {
				ui.Icon(c, item.icon).Size(15.5, 15.5)
				ui.Text(c, item.title).FontSize(13).FontWeight(600).SingleLine()
				if item.page == SettingsPage && needsAttention && !active {
					statusDot(c, pal.orange)
				}
			})
			if b.Clicked() {
				v.Page = item.page
			}
		}
	})
}

type modelState int

const (
	modelPreparing modelState = iota
	modelReady
	modelFailed
)

// modelStatus says in the interface's language how far SpeechBridge got in
// preparing the zh-CN speech model, from the messages of its warmup.
func modelStatus(message string) (string, modelState) {
	switch m := strings.ToLower(message); {
	case strings.Contains(m, "unavailable"):
		return "中文语音模型不可用", modelFailed
	case strings.Contains(m, "warmed"):
		return "中文语音模型已就绪", modelReady
	case strings.Contains(m, "downloading"):
		return "正在下载中文语音模型", modelPreparing
	case strings.Contains(m, "checking"):
		return "正在检查中文语音模型", modelPreparing
	}
	return "正在准备中文语音模型", modelPreparing
}

func phaseLabel(p string) string {
	switch p {
	case "ready":
		return "就绪"
	case "starting":
		return "正在开始"
	case "recording":
		return "正在聆听"
	case "tail":
		return "正在收尾"
	case "finalizing":
		return "正在识别"
	case "refining":
		return "AI 润色中"
	case "inserting":
		return "正在插入文字"
	case "disconnected":
		return "已断开"
	}
	return "等待连接"
}

// isConnected reports whether the selected device is connected.
func isConnected(p string) bool { return p != "" && p != "disconnected" }

func isLive(p string) bool { return p == "starting" || p == "recording" || p == "tail" }
func isWorking(p string) bool {
	return p == "finalizing" || p == "refining" || p == "inserting"
}

// cardScans reports whether a device control should offer scanning: while no
// session runs and no device is connected.
func cardScans(s Snapshot) bool { return !s.SpeechActive && !isConnected(s.Phase) }

func (v *View) deviceName() string {
	s := v.Snapshot
	if s.Selected == "" {
		return "未选择设备"
	}
	for _, d := range s.Devices {
		if d.ID == s.Selected && d.Name != "" {
			return DisplayDeviceName(d.Name)
		}
	}
	return "FoloToy AI Passport"
}

// DisplayDeviceName shows the current Bluetooth name for a device that
// macOS still lists under a name cached from an earlier firmware.
func DisplayDeviceName(name string) string {
	switch name {
	case "Go Voice", "伊言", "YiYan":
		return "Yi Yan"
	}
	return name
}

func kv(c *ui.Context, key, value string) {
	pal := palOf(c)
	row(c, key, func() {
		ui.Text(c, key).FontSize(13).TextColor(pal.muted).Grow(1)
		ui.Text(c, value).FontSize(13).TextColor(pal.subtle).SingleLine().MaxWidth(440)
	})
}

// settings is the unified Configuration Center consolidating everyday
// preferences, AI recognition & refinement, hardware/firmware, and permissions
// into four clean parallel tabs with optimal defaults and folded advanced options.
func (v *View) settings(c *ui.Context) {
	s := v.Snapshot
	fwBadge := ""
	if firmware.NeedsUpdate(s.Firmware, s.BundledFirmware) {
		fwBadge = "更新"
	}
	permBadge := ""
	if missing := len(missingPermissions(s)); missing > 0 {
		permBadge = fmt.Sprint(missing)
	}

	ui.Row(c).Gap(10).Wrap().GapY(10).Children(func() {
		if filterPill(c, "stab-general", "快捷与外观", v.settingsTab == settingsGeneralTab, iconSliders, "") {
			v.settingsTab = settingsGeneralTab
		}
		if filterPill(c, "stab-ai", "AI 引擎", v.settingsTab == settingsAITab, iconSparkle, "") {
			v.settingsTab = settingsAITab
		}
		if filterPill(c, "stab-device", "设备与固件", v.settingsTab == settingsDeviceTab, iconChip, fwBadge) {
			v.settingsTab = settingsDeviceTab
		}
		if filterPill(c, "stab-perm", "系统权限", v.settingsTab == settingsPermTab, iconShield, permBadge) {
			v.settingsTab = settingsPermTab
		}
	})

	switch v.settingsTab {
	case settingsAITab:
		v.settingsAI(c)
	case settingsDeviceTab:
		v.settingsDevice(c)
	case settingsPermTab:
		v.permissions(c)
	default:
		v.general(c)
	}
}

// settingsAI unifies speech recognition and AI refinement under one-click
// optimal defaults, keeping wire format, routing, and Jev neatly folded.
func (v *View) settingsAI(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	allLocal := !v.ASR.Online() && v.Config.Engine != "remote"

	// One-click recommended preset selector ("默认最优，点一下就跑").
	ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
		if presetCard(c, "preset-local", iconShield, "本机免费 · 开箱即用", "全部在 Mac 本机识别与润色，零费用、不联网、无需填 Key", "推荐默认", allLocal, true) {
			v.chooseASR(asr.Choices[0].Config)
			v.Config.Engine = "local"
			if v.Config.Mode == "off" {
				v.Config.Mode = "light"
			}
			v.Actions.ConfigureASR(v.ASR, "")
			v.Actions.Configure(v.Config, "")
		}
		if presetCard(c, "preset-cloud", iconSparkle, "云端高精 · 自定义接口", "接入支付宝 MaaS、豆包、百炼或 OpenAI 兼容模型，识别与润色更准", "高精可选", !allLocal, false) {
			if allLocal {
				v.Config.Engine = "remote"
			}
		}
	})

	// Card A: Speech Recognition.
	v.recognitionCard(c)

	// Card B: AI Refinement.
	v.refinementCard(c)

	// Folded Advanced Parameters (API format, streaming, provider routing, Jev).
	ui.Row(c).Children(func() {
		if smallPill(c, "advanced-ai-toggle", "高级参数（接口格式、供应商路由、同音词校验）", pillGhost, pickIcon(v.advancedAIOpen, iconChevron, iconChevronR), false) {
			v.advancedAIOpen = !v.advancedAIOpen
		}
	})
	if !v.advancedAIOpen {
		return
	}
	if v.Config.Engine == "remote" {
		group(c, "remote-advanced", "远端润色高级参数", nil, func() {
			field(c, "接口", func() {
				i := indexOf(apis, v.Config.API)
				if segmented(c, "api-seg", &i, apiLabels) {
					v.Config.API = apis[i]
				}
			})
			row(c, "stream", func() {
				label(c, "流式输出")
				ui.Switch(c, &v.Config.Stream).Label("以流式请求")
			})
			field(c, "仅允许", func() {
				ui.TextInput(c, &v.Config.ProviderOnly).Placeholder("逗号分隔").Grow(1).Label("仅允许的供应商")
			})
			field(c, "优先顺序", func() {
				ui.TextInput(c, &v.Config.ProviderOrder).Placeholder("逗号分隔").Grow(1).Label("供应商优先顺序")
			})
			field(c, "排除", func() {
				ui.TextInput(c, &v.Config.ProviderIgnore).Placeholder("逗号分隔").Grow(1).Label("排除的供应商")
			})
			row(c, "routing-strict", func() {
				label(c, "不使用其他供应商")
				ui.Switch(c, &v.Config.ProviderStrict).Label("不允许其他供应商")
			})
		})
		ui.Row(c).Justify(ui.End).Children(func() {
			if smallPill(c, "save-advanced-config", "保存高级参数", pillPrimary, nil, false) {
				v.Actions.Configure(v.Config, v.secret)
				v.clearSecret()
			}
		})
	}
	v.judge(c)
	_ = pal
	_ = s
}

func presetCard(c *ui.Context, key string, glyph *ui.SVG, title, desc, tag string, active, warm bool) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).Padding(18, 20).Radius(24).AlignItems(ui.Stretch).Label(title)
	switch {
	case active && warm:
		b.LinearGradient(ui.LinearGradient{From: pal.peachTop, To: pal.peachBottom, Angle: 180, Oklab: true}).
			Border(1, pal.peachBorder)
	case active:
		b.Background(pal.tile).Border(1, pal.pillBorder)
	default:
		b.Background(pick(b.Hovered(), pal.pillHover, pal.card)).Border(1, pal.cardBorder)
	}
	b.Shadow(0, 8, 24, 0, pal.cardShadow).Children(func() {
		ui.Column(c).Grow(1).Gap(8).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				smallCircleBadge(c, glyph, pick(warm, pal.orange, pal.blue))
				ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(pal.text).SingleLine().Grow(1)
				if active {
					ui.Row(c).Height(22).PaddingX(9).Radius(11).Background(pal.primaryBg).Shrink(0).Children(func() {
						ui.Text(c, "当前方案").FontSize(11).FontWeight(600).TextColor(pal.primaryFg).SingleLine()
					})
				} else {
					ui.Row(c).Height(22).PaddingX(9).Radius(11).Background(pal.segTrack).Shrink(0).Children(func() {
						ui.Text(c, tag).FontSize(11).FontWeight(500).TextColor(pal.muted).SingleLine()
					})
				}
			})
			ui.Text(c, desc).FontSize(12).LineHeight(1.45).TextColor(pal.subtle)
		})
	})
	return b.Clicked()
}

// recognitionCard holds speech-to-text configuration: switching to local takes
// effect immediately; online providers show only required fields and one save bar.
func (v *View) recognitionCard(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	group(c, "asr-card", "语音识别", func() {
		if !v.ASR.Online() {
			ui.Text(c, "本机运行，切换即生效").FontSize(12).TextColor(pal.muted).SingleLine()
		}
	}, func() {
		row(c, "asr-engine", func() {
			pastelBadge(c, iconCaption, pal.badgeBlue, pal.badgeBlueFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "识别引擎").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "把你说的语音实时转写成文字").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			v.asrSelect(c)
		})
		if v.ASR.IsXASR() {
			if models := asrModels(v.ASR.Engine); models != nil {
				v.asrModelRow(c, models)
			}
			v.xasrFields(c)
		}
		if v.ASR.Online() {
			if models := asrModels(v.ASR.Engine); models != nil {
				v.asrModelRow(c, models)
			}
			if v.ASR.Engine == asr.EngineOmni {
				v.omniFields(c)
			}
			if v.ASR.Engine == asr.EngineOpenAI {
				v.openAIFields(c)
			}
			field(c, "API key", func() {
				ui.TextInput(c, &v.asrSecret).Password().Placeholder(v.keyPlaceholder(asrAccount(v.ASR), "输入后随设置存入本机钥匙串")).Grow(1).Label(v.ASR.Provider() + " API key")
			})
			if v.ASR.SupportsHotwords() {
				row(c, "asr-hotwords", func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, "动态热词增强").FontSize(14).FontWeight(550).SingleLine()
						ui.Text(c, "将近期高频与当前应用常用词（最多 30 个）随识别请求发送，提升专名识别率。").FontSize(12).TextColor(pal.muted)
					})
					hw := s.OnlineHotwords
					if ui.Switch(c, &hw).Label("向在线识别发送个人高频热词").Changed() && v.Actions.SetOnlineHotwords != nil {
						v.Actions.SetOnlineHotwords(hw)
					}
				})
			}
		}
	})
	if v.ASR.Online() {
		to := v.ASR.Provider()
		if host := v.ASR.Host(); host != "" {
			to += "（" + host + "）"
		}
		notice(c, "asr-online", "音频将发送到"+to+"转写，不会自动改用本地识别。", true)
		ui.Row(c).Gap(12).Wrap().GapY(12).Children(func() {
			if pill(c, "asr-delete-key", "删除凭据", pillDanger, nil, nil, false) {
				v.Actions.DeleteASRKey()
			}
			ui.Box(c).Grow(1).MinWidth(24).Height(1).Background(pal.rule)
			if pill(c, "asr-test", pickText(s.ASRTesting, "正在测试…", "测试连接"), pillSecondary, nil, nil, s.ASRTesting) {
				v.Actions.TestASR(v.ASR, v.asrSecret)
			}
			if pill(c, "asr-save", "保存并启用", pillPrimary, nil, iconArrow, false) {
				v.Actions.ConfigureASR(v.ASR, v.asrSecret)
				v.asrSecret = ""
			}
		})
	}
	if s.ASRFeedback != "" && !s.ASRTesting && s.ASRFeedbackFor == asr.Normalize(v.ASR) {
		feedback(c, s.ASRFeedback, s.ASRFeedbackOK)
	}
}

func modeDescription(mode string) string {
	switch mode {
	case "off":
		return "原样输出识别文字，不做额外润色"
	case "names":
		return "只对照词库修正人名与专业术语，不改动句式"
	case "structured":
		return "智能纠错、去口头禅并自动分段列点，适合长段口述"
	default:
		return "自动去掉“嗯、啊、那个”等口头禅、补全标点并修正专名（推荐）"
	}
}

// refinementCard holds AI text refinement settings: local edits apply
// immediately; remote mode saves both settings and key in a single action.
func (v *View) refinementCard(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	remote := v.Config.Engine == "remote"
	group(c, "refinement-card", "AI 润色", func() {
		if !remote {
			ui.Text(c, "本机运行，切换即生效").FontSize(12).TextColor(pal.muted).SingleLine()
		}
	}, func() {
		row(c, "mode", func() {
			pastelBadge(c, iconSparkle, pal.badgePeach, pal.badgePeachFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "润色强度").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, modeDescription(v.Config.Mode)).FontSize(12).TextColor(pal.muted).SingleLine()
			})
			if i := indexOf(modes, v.Config.Mode); segmented(c, "mode-seg", &i, modeLabels) {
				v.Config.Mode = modes[i]
				if !remote {
					v.Actions.Configure(v.Config, "")
				}
			}
		})
		if v.Config.Mode != "off" {
			row(c, "layout", func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "长文本自动排版").FontSize(14).FontWeight(550).SingleLine()
					ui.Text(c, "较长口述自动按要点分行：先写主句，再用“•”列出各项，不改动原话。").FontSize(12).TextColor(pal.muted)
				})
				if ui.Switch(c, &v.Config.Layout).Label("开启长文本自动排版").Changed() && !remote {
					v.Actions.Configure(v.Config, "")
				}
			})
			row(c, "engine", func() {
				label(c, "润色引擎")
				if i := indexOf(engines, v.Config.Engine); segmented(c, "engine-seg", &i, engineLabels) {
					v.Config.Engine = engines[i]
					if v.Config.Engine == "local" {
						v.Actions.Configure(v.Config, "")
					}
				}
			})
		}
		if remote && v.Config.Mode != "off" {
			field(c, "端点", func() {
				ui.TextInput(c, &v.Config.Endpoint).Placeholder("https://provider.example/v1").Grow(1).Label("端点")
			})
			field(c, "模型", func() {
				ui.TextInput(c, &v.Config.Model).Placeholder("模型名称").Grow(1).Label("模型")
			})
			field(c, "API key", func() {
				ui.TextInput(c, &v.secret).Password().Placeholder(v.keyPlaceholder(endpointAccount(v.Config.Endpoint), "输入后随设置存入本机钥匙串")).Grow(1).Label("API key")
			})
		}
	})
	if remote && v.Config.Mode != "off" {
		notice(c, "remote", "最终转写和词库将发送到所填端点，不含音频。", true)
		ui.Row(c).Gap(12).Wrap().GapY(12).Children(func() {
			if pill(c, "delete-cred", "删除凭据", pillDanger, nil, nil, false) {
				v.Actions.DeleteCredential(v.Config.Endpoint)
			}
			ui.Box(c).Grow(1).MinWidth(24).Height(1).Background(pal.rule)
			if pill(c, "test-remote", pickText(s.Testing, "正在测试…", "测试连接"), pillSecondary, nil, nil, s.Testing) {
				v.Actions.TestRemote(v.Config, v.secret)
			}
			if pill(c, "save-config", "保存润色设置", pillPrimary, nil, iconArrow, false) {
				v.Actions.Configure(v.Config, v.secret)
				v.clearSecret()
			}
		})
	}
	if s.Feedback != "" && !s.Testing && s.FeedbackFor == v.Config {
		feedback(c, s.Feedback, s.FeedbackOK)
	}
}

// settingsDevice consolidates BLE hardware pairing, USB firmware flashing, and
// folded technical packet diagnostics out of the home screen.
func (v *View) settingsDevice(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot

	// Card A: Bluetooth badge pairing.
	group(c, "devices", "蓝牙工牌", func() {
		if smallPill(c, "rescan", pick2(s.Selected == "", "扫描附近设备", "重新扫描"), pillSecondary, nil, s.Install.Busy()) {
			v.Actions.Scan()
		}
		if s.Selected != "" {
			if smallPill(c, "forget", "忘记设备", pillGhost, nil, false) {
				v.Actions.Forget()
			}
		}
	}, func() {
		row(c, "bound-device", func() {
			connected := s.Ready || isConnected(s.Phase)
			pastelBadge(c, iconBolt, pick(connected, pal.badgeMint, pal.badgeYellow), pick(connected, pal.badgeMintFg, pal.badgeYellowFg))
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, v.deviceName()).FontSize(14.5).FontWeight(600).SingleLine()
				sub := phaseLabel(s.Phase)
				if s.Firmware != "" {
					sub += " · 固件 " + s.Firmware
				}
				ui.Text(c, sub).FontSize(12).TextColor(pal.muted).SingleLine()
			})
			dot := pick(connected, pal.green, pick(s.Selected != "", pal.orange, pal.faint))
			bg := pick(connected, pal.greenSoft, pick(s.Selected != "", pal.orangeSoft, pal.segTrack))
			ui.Row(c).Height(26).PaddingX(11).Gap(6).Radius(13).Background(bg).Shrink(0).Children(func() {
				statusDot(c, dot)
				ui.Text(c, pick2(connected, "已连接", pick2(s.Selected != "", "等待设备", "未绑定"))).FontSize(12).FontWeight(600).TextColor(dot).SingleLine()
			})
		})
		others := 0
		for _, d := range s.Devices {
			if d.ID == s.Selected {
				continue
			}
			others++
			row(c, "ble-"+d.ID, func() {
				pastelBadge(c, iconBolt, pal.badgeBlue, pal.badgeBlueFg)
				ui.Text(c, DisplayDeviceName(fallback(d.Name, "FoloToy AI Passport"))).FontSize(14).FontWeight(550).SingleLine().Grow(1).MinWidth(0)
				if smallPill(c, "select", "连接", pillPrimary, nil, s.Install.Busy()) {
					v.Actions.Select(d.ID)
				}
			})
		}
		if len(s.Devices) == 0 || (s.Selected == "" && others == 0) {
			row(c, "empty", func() {
				ui.Text(c, "未发现附近工牌：开启设备后点击右上角扫描。").FontSize(13).TextColor(pal.muted)
			})
		}
	})

	// Card B: Firmware install & upgrade.
	v.firmware(c)

	// Folded Technical Diagnostics (BLE frame counters & model internals).
	ui.Row(c).Children(func() {
		if smallPill(c, "diag-toggle", "连接诊断", pillGhost, pickIcon(v.diagOpen, iconChevron, iconChevronR), false) {
			v.diagOpen = !v.diagOpen
		}
	})
	if !v.diagOpen {
		return
	}
	group(c, "diagnostics", "连接诊断", func() {
		if _, m := modelStatus(s.Model); m == modelFailed && !s.SpeechActive {
			if smallPill(c, "diag-warmup", "重新准备语音模型", pillSecondary, nil, false) {
				v.Actions.Warmup()
			}
		}
	}, func() {
		ui.Row(c).Padding(16, 18).Gap(12).Children(func() {
			for i, m := range []struct {
				label string
				value uint32
			}{{"收帧", s.Meter.Received}, {"缺帧", s.Meter.Missing}, {"补帧", s.Meter.Recovered}, {"重复", s.Meter.Duplicates}} {
				tile := ui.Column(c).Grow(1).Basis(0).Padding(14, 16).Gap(6).Radius(18)
				if i == 0 {
					tile.LinearGradient(ui.LinearGradient{From: pal.peachTop, To: pal.peachBottom, Angle: 180, Oklab: true}).
						Border(1, pal.peachBorder)
				} else {
					tile.Background(pal.tile).Border(1, pal.tileBorder)
				}
				tile.Children(func() {
					ui.Text(c, m.label).FontSize(11.5).FontWeight(500).TextColor(pal.muted)
					ui.Text(c, fmt.Sprint(m.value)).FontSize(22).FontWeight(650).FontFeatures("tnum")
				})
			}
		})
		kv(c, "连接", fallback(s.Connection, "—"))
		kv(c, "语音模型", fallback(s.Model, "—"))
	})
}

func (v *View) firmware(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot.Install
	if !s.HelperReady && !v.installerChecked && v.Actions.EnsureInstaller != nil {
		v.installerChecked = true
		v.Actions.EnsureInstaller()
	}
	ui.Column(c).Background(pal.card).Radius(26).Border(1, pal.cardBorder).
		Shadow(0, 10, 28, 0, pal.cardShadow).Padding(22, 24).Gap(16).Children(func() {
		ui.Row(c).Gap(14).Children(func() {
			bg, fg := pal.badgeBlue, pal.badgeBlueFg
			switch {
			case s.Phase == "error":
				bg, fg = pal.redSoft, pal.dangerText
			case s.Phase == "complete":
				bg, fg = pal.badgeMint, pal.badgeMintFg
			case s.Busy():
				bg, fg = pal.badgePeach, pal.badgePeachFg
			}
			ui.Box(c).Size(48, 48).Radius(15).Background(bg).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconChip).Size(22, 22).TextColor(fg)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "固件安装 · "+firmware.StageLabel(s.Phase)).FontSize(16.5).FontWeight(600)
					if firmware.NeedsUpdate(v.Snapshot.Firmware, v.Snapshot.BundledFirmware) {
						ui.Badge(c, "可更新").Background(pal.orangeSoft).TextColor(pal.orange)
					}
				})
				if s.Message != "" {
					ui.Text(c, s.Message).FontSize(12.5).LineHeight(1.5).TextColor(pal.subtle).MaxLines(5)
				}
				if s.Phase == "error" && s.ErrorCode != "" {
					// Helper codes are fixed identifiers, never device or path data.
					ui.Text(c, fmt.Sprintf("错误码 %s · 失败阶段：%s", s.ErrorCode, firmware.StageLabel(s.FailedStage))).
						FontSize(12).TextColor(pal.red).FontFeatures("tnum").Selectable()
				}
			})
		})
		if s.Busy() || s.Phase == "complete" {
			ui.Column(c).Gap(8).Children(func() {
				ui.Progress(c, float64(s.Percent)/100).Label("当前阶段进度")
				ui.Text(c, fmt.Sprintf("%d%%", s.Percent)).FontSize(12).TextColor(pal.muted).FontFeatures("tnum")
			})
		}
	})

	group(c, "versions", "固件版本", nil, func() {
		kv(c, "设备", fallback(v.Snapshot.Firmware, "未读取"))
		kv(c, "随附", fallback(v.Snapshot.BundledFirmware, "未知"))
	})
	if status := firmwareStatus(v.Snapshot.Firmware, v.Snapshot.BundledFirmware); status != "" {
		notice(c, "fw-status", status, true)
	}
	notice(c, "lock", "写入开始后无法取消，期间请勿拔线或退出应用。", true)

	group(c, "usb", "USB 设备", func() {
		if smallPill(c, "usb-scan", "扫描 USB 设备", pillSecondary, nil, !s.CanScan()) {
			v.Actions.FirmwareScan()
		}
	}, func() {
		if len(s.Devices) == 0 {
			row(c, "usb-empty", func() {
				ui.Text(c, "未发现兼容设备").FontSize(13).TextColor(pal.muted)
			})
		}
		for i, d := range s.Devices {
			row(c, fmt.Sprintf("usb-%d", i), func() {
				// Helper names and port paths can contain serial numbers: never render them.
				selected := d.ID == s.Selected
				pastelBadge(c, iconChip, pick(selected, pal.badgePeach, pal.badgeYellow), pick(selected, pal.badgePeachFg, pal.badgeYellowFg))
				ui.Text(c, fmt.Sprintf("兼容 USB 设备 %d", i+1)).FontSize(14).FontWeight(550).Grow(1)
				if selected {
					ui.Badge(c, "已选择").Background(pal.greenSoft).TextColor(pal.green)
				} else if s.Phase == "ready" {
					if smallPill(c, "usb-select", "选择此设备", pillSecondary, nil, false) {
						v.Actions.FirmwareSelect(d.ID)
					}
				}
			})
		}
	})
	if len(s.Devices) > 1 {
		notice(c, "many", "存在多个兼容设备，请只连接要安装的设备后重新扫描。", true)
	}
	if v.Snapshot.SpeechActive {
		notice(c, "speech", "语音进行中，请先完成或取消。", true)
	}
	ui.Row(c).Gap(14).Children(func() {
		ui.Box(c).Grow(1).Height(1).Background(pal.rule)
		if s.Phase == "complete" {
			if pill(c, "goto-overview", "返回概览", pillSecondary, nil, iconArrow, false) {
				v.Page = VoicePage
			}
		}
		if pill(c, "install", "确认安装随附固件", pillPrimary, iconDownload, nil, !s.CanInstall(v.Snapshot.SpeechActive)) {
			v.Actions.FirmwareInstall()
		}
	})
}

func (v *View) vocabulary(c *ui.Context) {
	pal := palOf(c)
	ui.Row(c).Gap(10).Wrap().GapY(10).Children(func() {
		if filterPill(c, "vtab-terms", fmt.Sprintf("专属词条 · %d", len(v.Snapshot.Terms)), v.vocabTab == 0, nil, "") {
			v.vocabTab = 0
		}
		if filterPill(c, "vtab-replace", fmt.Sprintf("固定纠错 · %d", len(v.Snapshot.Replacements)), v.vocabTab == 1, nil, "") {
			v.vocabTab = 1
		}
		if filterPill(c, "vtab-packs", "行业词包", v.vocabTab == 2, nil, "") {
			v.vocabTab = 2
		}
		styleLabel := "应用文风"
		if len(v.Snapshot.AppProfiles) > 0 {
			styleLabel = fmt.Sprintf("应用文风 · %d", len(v.Snapshot.AppProfiles))
		}
		if filterPill(c, "vtab-styles", styleLabel, v.vocabTab == 3, nil, "") {
			v.vocabTab = 3
		}
		ui.Box(c).Grow(1).MinWidth(10)
		if smallPill(c, "import-vocab", "导入", pillSecondary, iconDownload, false) {
			v.Actions.ImportVocabulary()
		}
		if smallPill(c, "export-vocab", "导出", pillSecondary, nil, false) {
			v.Actions.ExportVocabulary()
		}
	})
	if v.Snapshot.VocabFeedback != "" {
		feedback(c, v.Snapshot.VocabFeedback, v.Snapshot.VocabFeedbackOK)
	}
	switch v.vocabTab {
	case 1:
		v.replacements(c)
		return
	case 2:
		v.wordlists(c)
		return
	case 3:
		v.appStyles(c)
		return
	}

	group(c, "learn", "", nil, func() {
		row(c, "learn-row", func() {
			pastelBadge(c, iconSparkle, pal.badgePeach, pal.badgePeachFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "听写后自动学会新词").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "自动把常说的人名、品牌与术语收入词库，随时可在悬浮胶囊撤销。").FontSize(12).TextColor(pal.muted)
			})
			on := v.Snapshot.Learn
			if ui.Switch(c, &on).Label("自动加入新词").Changed() && v.Actions.SetLearn != nil {
				v.Actions.SetLearn(on)
			}
		})
		row(c, "edit-learn-row", func() {
			pastelBadge(c, iconBook, pal.badgeBlue, pal.badgeBlueFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "插字后改字自动学习").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "插入后 10 秒内若手动退格改字，自动学会专名、沉淀高频纠错与各应用文风（失焦即停，不监听日常打字）。").FontSize(12).TextColor(pal.muted)
			})
			on := v.Snapshot.EditLearn
			if ui.Switch(c, &on).Label("开启插字后改字学习").Changed() && v.Actions.SetEditLearn != nil {
				v.Actions.SetEditLearn(on)
			}
		})
	})

	group(c, "editor", "添加专属词条", nil, func() {
		row(c, "input", func() {
			in := ui.TextInput(c, &v.term).Placeholder("输入常用人名、品牌或专业术语").Grow(1).Label("术语")
			ui.Row(c).Gap(8).Shrink(0).Children(func() {
				ui.Text(c, "锁定").FontSize(13).TextColor(pal.subtle).SingleLine()
				ui.Switch(c, &v.locked).Label("锁定")
			})
			empty := strings.TrimSpace(v.term) == ""
			if (smallPill(c, "save-term", "保存", pillPrimary, iconPlus, empty) || in.Submitted()) && !empty {
				v.Actions.Put("", vocabulary.Term{Term: v.term, Source: "manual", Weight: 50, Locked: v.locked})
				v.term, v.locked = "", false
			}
		})
	})

	group(c, "terms", fmt.Sprintf("词条列表 · %d", len(v.Snapshot.Terms)), nil, func() {
		if len(v.Snapshot.Terms) == 0 {
			row(c, "none", func() {
				ui.Text(c, "暂无词条：添加常用术语或开启自动学习后会自动沉淀。").FontSize(13).TextColor(pal.muted)
			})
		}
		for _, t := range v.Snapshot.Terms {
			key := t.NormalizedTerm
			if key == "" {
				key = vocabulary.Normalize(t.Term)
			}
			editingThis := v.editing != "" && v.editing == t.Term
			r := row(c, key, func() {
				if editingThis {
					in := ui.TextInput(c.Key("edit-term-input"), &v.editTerm).Placeholder("输入常用人名、品牌或专业术语").Grow(1).Label("编辑术语").AutoFocus()
					ui.Row(c).Gap(8).Shrink(0).Children(func() {
						ui.Text(c, "锁定").FontSize(13).TextColor(pal.subtle).SingleLine()
						ui.Switch(c.Key("edit-lock"), &v.editLocked).Label("锁定编辑词条")
					})
					if smallPill(c, "cancel-edit", "取消", pillGhost, nil, false) || in.Shortcut(0, ui.KeyEscape) {
						v.editing, v.editTerm, v.editLocked = "", "", false
					}
					empty := strings.TrimSpace(v.editTerm) == ""
					if (smallPill(c, "update-term", "更新", pillPrimary, iconCheck, empty) || in.Submitted()) && !empty {
						v.Actions.Put(v.editing, vocabulary.Term{Term: v.editTerm, Source: "manual", Weight: 50, Locked: v.editLocked})
						v.editing, v.editTerm, v.editLocked = "", "", false
					}
					return
				}
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
					ui.Text(c, t.Term).FontSize(14).FontWeight(550).SingleLine()
					if t.Locked {
						ui.Icon(c, iconLock).Size(12, 12).TextColor(pal.orange).Label("已锁定")
					}
					if t.Source == "auto" {
						ui.Badge(c, "自动学会").Background(pal.greenSoft).TextColor(pal.green)
					} else if t.Source == "edit" {
						ui.Badge(c, "改字学会").Background(pal.badgeBlue).TextColor(pal.badgeBlueFg)
					}
				})
				if smallPill(c, "edit", "编辑", pillGhost, nil, false) {
					v.editing = t.Term
					v.editTerm = t.Term
					v.editLocked = t.Locked
				}
				if smallPill(c, "delete", "删除", pillDanger, nil, false) {
					if v.editing == t.Term {
						v.editing, v.editTerm, v.editLocked = "", "", false
					}
					v.Actions.Delete(t.Term)
				}
			})
			if editingThis {
				r.Background(pal.well)
			}
		}
	})
}

// replacements is the fixed-correction tab of Vocabulary: what recognition
// often mishears, and the exact wording it becomes automatically.
func (v *View) replacements(c *ui.Context) {
	pal := palOf(c)
	group(c, "replace-editor", "添加固定纠错", nil, func() {
		row(c, "replace-input", func() {
			inFrom := ui.TextInput(c, &v.from).Placeholder("容易听错的词").Grow(1).Basis(0).Label("原词")
			ui.Text(c, "→").FontSize(15).TextColor(pal.muted).Shrink(0)
			inTo := ui.TextInput(c, &v.to).Placeholder("固定替换成").Grow(1).Basis(0).Label("替换词")
			empty := strings.TrimSpace(v.from) == "" || strings.TrimSpace(v.to) == ""
			if (smallPill(c, "save-replace", "保存", pillPrimary, iconPlus, empty) || inFrom.Submitted() || inTo.Submitted()) && !empty {
				v.Actions.PutReplacement("", vocabulary.Replacement{From: v.from, To: v.to})
				v.from, v.to = "", ""
			}
		})
	})
	group(c, "replacements", fmt.Sprintf("固定纠错规则 · %d", len(v.Snapshot.Replacements)), nil, func() {
		if len(v.Snapshot.Replacements) == 0 {
			row(c, "none", func() {
				ui.Text(c, "暂无规则：遇到总被听错的词，配一次以后永久自动纠正。").FontSize(13).TextColor(pal.muted)
			})
		}
		for _, r := range v.Snapshot.Replacements {
			editingThis := v.editingFrom != "" && v.editingFrom == r.From
			el := row(c, "replace-"+vocabulary.Normalize(r.From), func() {
				if editingThis {
					inFrom := ui.TextInput(c.Key("edit-from"), &v.editFrom).Placeholder("容易听错的词").Grow(1).Basis(0).Label("编辑原词").AutoFocus()
					ui.Text(c, "→").FontSize(15).TextColor(pal.muted).Shrink(0)
					inTo := ui.TextInput(c.Key("edit-to"), &v.editTo).Placeholder("固定替换成").Grow(1).Basis(0).Label("编辑替换词")
					if smallPill(c, "cancel-replace", "取消", pillGhost, nil, false) || inFrom.Shortcut(0, ui.KeyEscape) || inTo.Shortcut(0, ui.KeyEscape) {
						v.editingFrom, v.editFrom, v.editTo = "", "", ""
					}
					empty := strings.TrimSpace(v.editFrom) == "" || strings.TrimSpace(v.editTo) == ""
					if (smallPill(c, "update-replace", "更新", pillPrimary, iconCheck, empty) || inFrom.Submitted() || inTo.Submitted()) && !empty {
						v.Actions.PutReplacement(v.editingFrom, vocabulary.Replacement{From: v.editFrom, To: v.editTo})
						v.editingFrom, v.editFrom, v.editTo = "", "", ""
					}
					return
				}
				ui.Row(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
					ui.Text(c, r.From).FontSize(14).TextColor(pal.subtle).SingleLine().Shrink(1)
					ui.Text(c, "→").FontSize(14).TextColor(pal.muted).Shrink(0)
					ui.Text(c, r.To).FontSize(14).FontWeight(550).SingleLine().Shrink(1)
					if r.Auto {
						ui.Badge(c, "自动归纳").Background(pal.badgeBlue).TextColor(pal.badgeBlueFg)
					}
				})
				if smallPill(c, "edit-replace", "编辑", pillGhost, nil, false) {
					v.editingFrom, v.editFrom, v.editTo = r.From, r.From, r.To
				}
				if smallPill(c, "delete-replace", "删除", pillDanger, nil, false) {
					if v.editingFrom == r.From {
						v.editingFrom, v.editFrom, v.editTo = "", "", ""
					}
					v.Actions.DeleteReplacement(r.From)
				}
			})
			if editingThis {
				el.Background(pal.well)
			}
		}
	})
}

// asrSelect is the drop-down of the recognition engines, a capsule matching
// the segmented controls.
func (v *View) asrSelect(c *ui.Context) {
	pal := palOf(c)
	list := asrEngines()
	current := list[0]
	for _, e := range list {
		if e.ID == asr.Normalize(v.ASR).Engine {
			current = e
		}
	}
	id := current.ID
	sel := ui.SelectBase(c.Key("asr-select"), &id)
	sel.Trigger.Height(34).PaddingX(14).Gap(10).Radius(999).Shrink(0).Border(1, pal.pillBorder).Label("选择识别引擎").
		Background(pick(sel.Trigger.Hovered(), pal.pillHover, pal.tile)).Children(func() {
		ui.Text(c, current.Label).FontSize(12.5).FontWeight(550).SingleLine()
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(pal.muted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(5).Gap(2).Radius(18).Background(pal.tile).Border(1, pal.cardBorder).Shadow(0, 10, 28, 0, pal.popoverShadow)
		for _, ch := range list {
			item := sel.Item(ch.ID).Height(32).PaddingX(12).Gap(8).Radius(12)
			if item.Highlighted() {
				item.Background(pal.segTrack)
			}
			item.Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(pick(ch.ID == current.ID, pal.text, ui.Transparent))
				ui.Text(c, ch.Label).FontSize(12.5).FontWeight(500).SingleLine()
			})
		}
	})
	if sel.Trigger.Changed() {
		for _, ch := range list {
			if ch.ID == id {
				v.chooseASR(ch.Config)
				if !v.ASR.Online() {
					v.Actions.ConfigureASR(v.ASR, "")
				}
			}
		}
	}
}

// asrEngines are the entries of the engine drop-down: one per provider, with
// local engines first followed by online providers. The models of a provider
// share its card rather than being listed as separate engines.
func asrEngines() []asr.Choice {
	var local, online []asr.Choice
	add := func(list *[]asr.Choice, ch asr.Choice) {
		if i := slices.IndexFunc(*list, func(o asr.Choice) bool { return o.ID == ch.Config.Engine }); i >= 0 {
			(*list)[i].Label = ch.Config.Provider()
			return
		}
		ch.ID = ch.Config.Engine
		*list = append(*list, ch)
	}
	for _, ch := range asr.Choices {
		if ch.Config.Online() {
			add(&online, ch)
		} else {
			add(&local, ch)
		}
	}
	return append(local, online...)
}

// asrModels are the choices of engine when it offers more than one.
func asrModels(engine string) []asr.Choice {
	var out []asr.Choice
	for _, ch := range asr.Choices {
		if ch.Config.Engine == engine {
			out = append(out, ch)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// asrModelRow chooses among the models of the drafted provider; its key
// field below serves them all.
func (v *View) asrModelRow(c *ui.Context, models []asr.Choice) {
	labels := make([]string, len(models))
	i := 0
	for j, m := range models {
		_, labels[j], _ = strings.Cut(m.Label, " · ")
		if m.Config == v.ASR {
			i = j
		}
	}
	row(c, "asr-model", func() {
		label(c, "模型")
		if segmented(c, "asr-model-seg", &i, labels) {
			v.chooseASR(models[i].Config)
			if !v.ASR.Online() && v.Actions.ConfigureASR != nil {
				v.Actions.ConfigureASR(v.ASR, "")
			}
		}
	})
}

// chooseASR drafts the engine next. A model of the same provider keeps the
// typed key; another provider never gets it, but brings back what was
// drafted for it before: its typed key, model and Omni address.
func (v *View) chooseASR(next asr.Config) {
	if next.Engine == v.ASR.Engine {
		if next.Engine != asr.EngineOmni && next.Engine != asr.EngineOpenAI {
			v.ASR = next
		}
		return
	}
	if v.asrSecrets == nil {
		v.asrSecrets, v.asrDrafts = map[string]string{}, map[string]asr.Config{}
	}
	v.asrSecrets[v.ASR.Engine], v.asrDrafts[v.ASR.Engine] = v.asrSecret, v.ASR
	v.asrSecret = v.asrSecrets[next.Engine]
	if draft, ok := v.asrDrafts[next.Engine]; ok {
		next = draft
	} else if v.Snapshot.ASR.Engine == next.Engine {
		next = v.Snapshot.ASR
	}
	v.ASR = next
	v.syncOmni()
}

// keyPlaceholder is the hint of an empty API key field: that account
// already holds a key, which an empty field keeps, or else none. It asks
// the app once to look account up; "" is an account not complete yet.
func (v *View) keyPlaceholder(account, none string) string {
	if account == "" {
		return none
	}
	saved, known := v.Snapshot.SavedKeys[account]
	if !known && !v.keyChecks[account] && v.Actions.CheckKey != nil {
		if v.keyChecks == nil {
			v.keyChecks = map[string]bool{}
		}
		v.keyChecks[account] = true
		v.Actions.CheckKey(account)
	}
	if saved {
		return "已保存，留空沿用"
	}
	return none
}

// asrAccount is the keychain account of the key of an online engine, or ""
// while the draft cannot be saved, such as Omni without a workspace.
func asrAccount(c asr.Config) string {
	c = asr.Normalize(c)
	if !c.Online() || c.Validate() != nil {
		return ""
	}
	return asr.KeyAccount(c)
}

// endpointAccount is the keychain account of the refinement key: the
// endpoint itself, once it is one.
func endpointAccount(endpoint string) string {
	if refinement.CheckRemote(refinement.Config{Endpoint: endpoint, Model: "-"}) != nil {
		return ""
	}
	return endpoint
}

// syncOmni drafts the region and workspace from the Omni address.
func (v *View) syncOmni() {
	v.omniWorkspace, v.omniRegion = "", 0
	if v.ASR.Engine != asr.EngineOmni || strings.TrimSpace(v.ASR.Endpoint) == "" {
		return
	}
	ws, region, ok := asr.ParseOmniEndpoint(v.ASR.Endpoint)
	if !ok {
		v.omniRegion = len(asr.OmniRegions)
		return
	}
	v.omniWorkspace = ws
	for i, r := range asr.OmniRegions {
		if r.ID == region {
			v.omniRegion = i
		}
	}
}

// omniFields is the form of Alibaba Cloud Omni Realtime: a region and the
// workspace ID make its address, or the address is typed in full.
func (v *View) omniFields(c *ui.Context) {
	custom := len(asr.OmniRegions)
	labels := []string{}
	for _, r := range asr.OmniRegions {
		labels = append(labels, r.Label)
	}
	labels = append(labels, "自定义")
	row(c, "asr-region", func() {
		label(c, "地域")
		if segmented(c, "asr-region-seg", &v.omniRegion, labels) && v.omniRegion != custom {
			v.ASR.Endpoint = asr.OmniEndpoint(strings.TrimSpace(v.omniWorkspace), asr.OmniRegions[v.omniRegion].ID)
		}
	})
	if v.omniRegion == custom {
		field(c, "WebSocket 地址", func() {
			ui.TextInput(c, &v.ASR.Endpoint).Placeholder("wss://{工作空间 ID}.cn-beijing.maas.aliyuncs.com/api-ws/v1/realtime").Grow(1).Label("WebSocket 地址")
		})
	} else {
		field(c, "工作空间", func() {
			if ui.TextInput(c, &v.omniWorkspace).Placeholder("工作空间 ID").Grow(1).Label("工作空间 ID").Changed() {
				v.ASR.Endpoint = asr.OmniEndpoint(strings.TrimSpace(v.omniWorkspace), asr.OmniRegions[v.omniRegion].ID)
			}
		})
		if v.ASR.Endpoint != "" {
			field(c, "连接地址", func() {
				ui.Text(c, v.ASR.Endpoint).FontSize(12).TextColor(palOf(c).muted).SingleLine().Grow(1).MinWidth(0)
			})
		}
	}
	field(c, "模型", func() {
		ui.TextInput(c, &v.ASR.Model).Placeholder(asr.Normalize(asr.Config{Engine: asr.EngineOmni}).Model).Grow(1).Label("识别模型")
	})
}

// openAIFields is the form of an OpenAI-compatible transcription service:
// transport mode (HTTP non-streaming or WebSocket streaming), an HTTPS base or
// full transcription URL, and the model name.
func (v *View) openAIFields(c *ui.Context) {
	mode := 0
	if v.ASR.Stream {
		mode = 1
	}
	row(c, "asr-openai-mode", func() {
		label(c, "传输模式")
		if segmented(c, "asr-openai-mode-seg", &mode, []string{"非流式（HTTP）", "流式（WebSocket）"}) {
			v.ASR.Stream = mode == 1
		}
	})
	field(c, "端点", func() {
		ui.TextInput(c, &v.ASR.Endpoint).Placeholder("https://provider.example/v1").Grow(1).Label("识别端点")
	})
	field(c, "模型", func() {
		ui.TextInput(c, &v.ASR.Model).Placeholder("qwen3-asr-1.7b").Grow(1).Label("识别模型")
	})
}

// clearSecret forgets the typed API key once it was handed over to be
// saved; without an endpoint, which keys it, it stays for another try.
func (v *View) clearSecret() {
	if strings.TrimSpace(v.Config.Endpoint) != "" {
		v.secret = ""
	}
}

// feedback shows how the last action of the page ended: green when it
// succeeded, red when it needs attention.
func feedback(c *ui.Context, text string, ok bool) {
	pal := palOf(c)
	fg, bg, glyph := pal.red, pal.redSoft, iconWarn
	if ok {
		fg, bg, glyph = pal.green, pal.greenFeedback, iconCheck
	}
	ui.Row(c.Key("feedback")).Padding(12, 16).Gap(10).Radius(18).Background(bg).Border(1, pal.cardBorder).Children(func() {
		ui.Icon(c, glyph).Size(15, 15).TextColor(fg).Shrink(0).AlignSelf(ui.Start)
		ui.Text(c, text).FontSize(13).LineHeight(1.5).TextColor(pal.text).Grow(1).MinWidth(0).Selectable()
	})
}

func pickText(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func label(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(14).FontWeight(550).Grow(1).MinWidth(0)
}

func field(c *ui.Context, name string, input func()) {
	row(c, name, func() {
		ui.Text(c, name).FontSize(13).TextColor(palOf(c).subtle).Width(84).Shrink(0)
		input()
	})
}

// segmented is a high-contrast capsule segmented control.
func segmented(c *ui.Context, key string, selected *int, labels []string) bool {
	return segmentedLabeled(c, key, selected, labels, nil)
}

func segmentedLabeled(c *ui.Context, key string, selected *int, labels, accessLabels []string) bool {
	pal := palOf(c)
	seg := ui.SegmentedBase(c.Key(key), selected, len(labels))
	seg.Track.Padding(4).Gap(3).Radius(999).Background(pal.segTrack).Border(1, pal.cardBorder).Shrink(0).Children(func() {
		for i, l := range labels {
			acc := l
			if i < len(accessLabels) && accessLabels[i] != "" {
				acc = accessLabels[i]
			}
			s := seg.Segment(i).Height(30).PaddingX(13).Radius(999).Label(acc)
			switch {
			case i == *selected:
				s.Background(pal.segActiveBg).TextColor(pal.segActiveFg)
			case s.Hovered():
				s.Background(pal.pill).TextColor(pal.text)
			default:
				s.TextColor(pal.muted)
			}
			s.Children(func() { ui.Text(c, l).FontSize(12.5).FontWeight(550).SingleLine() })
		}
	})
	return seg.Track.Changed()
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

func fallback(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// firmwareStatus is the one case worth a callout; matching versions are
// already visible in the version rows.
func firmwareStatus(device, bundled string) string {
	switch firmware.Relate(device, bundled) {
	case firmware.Older:
		return "设备固件低于随附版本，建议安装。"
	case firmware.Equal, firmware.Newer:
		return ""
	}
	if bundled == "" {
		return "无法读取随附固件版本，请重新安装 伊言。"
	}
	return ""
}

func pick2(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
