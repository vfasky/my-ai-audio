package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaterui "github.com/egoist/mygo/plugins/updater/native"
	nativeui "github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/asr"
	"github.com/vfasky/my-ai-audio/gui/internal/device"
	"github.com/vfasky/my-ai-audio/gui/internal/firmware"
	"github.com/vfasky/my-ai-audio/gui/internal/hotkey"
	"github.com/vfasky/my-ai-audio/gui/internal/jev"
	"github.com/vfasky/my-ai-audio/gui/internal/learning"
	"github.com/vfasky/my-ai-audio/gui/internal/permission"
	"github.com/vfasky/my-ai-audio/gui/internal/phonetics"
	"github.com/vfasky/my-ai-audio/gui/internal/platform/bridge"
	"github.com/vfasky/my-ai-audio/gui/internal/platform/filelock"
	"github.com/vfasky/my-ai-audio/gui/internal/platform/keychain"
	"github.com/vfasky/my-ai-audio/gui/internal/protocol"
	"github.com/vfasky/my-ai-audio/gui/internal/refinement"
	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
	"github.com/vfasky/my-ai-audio/gui/internal/shortcut"
	appui "github.com/vfasky/my-ai-audio/gui/internal/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
	"github.com/vfasky/my-ai-audio/gui/internal/xasr"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type settings struct {
	Peripheral string            `json:"peripheral"`
	Refinement refinement.Config `json:"refinement"`
	ASR        asr.Config        `json:"asr"`
	Jev        jev.Config        `json:"jev"`
	Packs      wordlists.Config  `json:"vocabulary_packs"`
	// Hotkey is the modifier chord held to record with the Mac microphone,
	// or hotkey.Off.
	Hotkey string `json:"hotkey"`
	// HistoryShortcut is the global shortcut that opens the History page,
	// or shortcut.Off.
	HistoryShortcut string `json:"history_shortcut,omitempty"`
	// LearnOff stops adding new words of dictations to the vocabulary.
	LearnOff bool `json:"learn_off,omitempty"`
	// EditLearnOff disables the 10-second post-paste Accessibility edit observer.
	EditLearnOff bool `json:"edit_learn_off,omitempty"`
	// OnlineHotwords opts into sending top personal vocabulary terms to online ASR.
	OnlineHotwords bool `json:"online_hotwords,omitempty"`
	// XASRMirror selects the X-ASR model download source ("auto" by default).
	XASRMirror string `json:"xasr_mirror,omitempty"`
	// XASRHotwordsOff disables local vocabulary hotword biasing in X-ASR.
	XASRHotwordsOff bool `json:"xasr_hotwords_off,omitempty"`
	// Appearance is "system", "light", or "dark".
	Appearance string `json:"appearance,omitempty"`
}
type mainWindow interface {
	Show()
	Hide()
	Restore()
	Focus()
	SetAlwaysOnTop(bool)
	IsVisible() bool
	IsMinimized() bool
}

type application struct {
	ctx               context.Context
	stop              context.CancelFunc
	window            *mygo.Window
	testWindow        mainWindow
	view              appui.View
	coordinator       device.Coordinator
	installer         *firmware.Process
	installState      firmware.State
	installPaths      firmware.Paths
	installerStarting bool
	installerTried    bool
	bluetooth, speech *bridge.Process
	config            settings
	store             vocabulary.Store
	learning          learning.Store
	directory         string
	currentAppID      string
	currentAppName    string
	sessionAppID      string
	sessionAppName    string
	observeEditsSent  string
	subscribed        bool
	hello             *protocol.Control
	quitting          bool
	refineCancel      context.CancelFunc
	localReply        chan string
	terms             []string // recognition hints, at most 100
	correctionTerms   []string // complete vocabulary frozen when recording starts
	sessionPacks      wordlists.Config
	permissions       permission.Set
	// online recognizes the session onlineID when an online engine is
	// chosen; SpeechBridge still inserts its text.
	online   *asr.Session
	onlineID uint32
	// xasrEngine keeps the local offline X-ASR model resident in memory, and
	// xasrSession streams audio for session xasrID when X-ASR is chosen.
	xasrDownloader   *xasr.Downloader
	xasrEngine       *xasr.Engine
	xasrSession      *xasr.Session
	xasrID           uint32
	xasrDownloadSnap xasr.DownloadSnapshot
	xasrEngineSnap   xasr.EngineStatus
	// onboarded is set once the first complete permission report decided
	// whether to open the permissions page.
	onboarded bool
	// The dictation capsule: a panel shown without the keyboard during a
	// session, lingering briefly after one ends without inserting.
	hud       *mygo.Window
	hudShown  bool
	hudUntil  time.Time
	escapeSet bool
	tray      *mygo.Tray
	// atLogin: the system started go-voice at login, so it stays in the
	// menu bar unless the onboarding needs the window.
	atLogin bool
	// live is set on the UI thread when a session is active, so the session
	// timer goroutine sleeps completely while idle.
	live         atomic.Bool
	bleStreaming atomic.Bool
	liveWake     chan struct{}
	inPost       bool
	paint        paintKind
	// hotkeyLock is held while this copy of go-voice watches the hotkey:
	// the debug and release builds share the settings, and both recording
	// one hold would insert it twice. hotkeySent is the chord SpeechBridge
	// was last given.
	hotkeyLock *filelock.Lock
	hotkeySent string
	// historyShortcutRegistered is the accelerator currently registered with
	// mygo.GlobalShortcut; historyShortcutPaused temporarily releases it while
	// the user records a new shortcut in settings.
	historyShortcutRegistered string
	historyShortcutPaused     bool
	// aiTerms are the new terms refinement named for session aiTermsID;
	// aiTermsOK: refinement succeeded and was asked for them, so they, not
	// the local rule, decide what the session learns.
	aiTerms   []string
	aiTermsID uint32
	aiTermsOK bool
	// history keeps the dictations of the last days.
	history         *dictations
	statusUntil     time.Time
	lastCoordStatus string
}

type paintKind uint8

const (
	paintView paintKind = 1 << iota
	paintSession
	paintCatalog
)

// Run starts the app; icon is the packaged PNG app icon shown in the sidebar
// and tray the menu-bar template icon.
func Run(icon, logo, tray []byte) {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &application{
		ctx: ctx, stop: cancel,
		config:      settings{Refinement: refinement.Default()},
		permissions: permission.Set{},
		liveWake:    make(chan struct{}, 1),
	}
	// Start without a Dock icon (LSUIElement in mygo.json) so login-item
	// launches stay quietly in the menu bar; show the Dock icon whenever an
	// app window is open or minimized, and hide it again when closed.
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	// Keep the main window and any auxiliary app window (such as the native
	// updater window) floating above normal windows while visible, and keep
	// the Dock icon aligned with non-panel window visibility.
	mygo.App.OnWindowCreated(func(w *mygo.Window) {
		if !w.IsPanel() {
			w.SetAlwaysOnTop(true)
			w.OnShow(a.syncDock)
			w.OnHide(a.syncDock)
			w.OnClosed(a.syncDock)
		}
	})
	mygo.App.OnActivate(func(_ bool) { a.showMain() })
	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.showMain() })
	// Signed updates in MyGo's native update window: a daily background
	// check, release notes, download and relaunch. Only release builds with
	// the update feed and public key of mygo.json update themselves
	// (docs/updates.md); debug builds never do.
	mygo.Use(updaterui.New(updater.Options{Language: "zh-Hans", Icon: icon}))
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(appMenu())
		if bitmap, err := nativeui.DecodeBitmap(logo); err == nil {
			a.view.AppIcon = bitmap
		}
		a.atLogin = mygo.App.WasOpenedAtLogin()
		a.initialize()
		if !a.atLogin {
			setDockVisible(true)
		}
		a.window = mygo.NewWindow(mainWindowOptions(a.atLogin, nativeui.View(a.view.Draw)))
		// Hide rather than close, except while quitting: a prevented close
		// would cancel the quit. Closing hides the window and removes the
		// Dock icon, while minimizing keeps the window in the Dock.
		a.window.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.closeMain()
		})
		if !a.atLogin {
			a.window.Focus()
		}
		a.startTray(tray)
		a.applyHistoryShortcut()
		// The capsule is drawn without a shadow, and the panel has none either:
		// macOS would trace one around the transparent window's alpha.
		a.hud = mygo.NewWindow(mygo.WindowOptions{
			Title: "伊言听写", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableResize: true, DisableShadow: true, Width: appui.HUDWidth, Height: appui.HUDHeight,
			Content: nativeui.View(a.view.DrawHUD),
		})
		a.hud.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.effects(a.coordinator.Cancel("已取消"))
			a.hideHUD()
		})
		a.startNative()
	})
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		a.quitting = true
		a.effects(a.coordinator.Cancel("Application exiting"))
		a.flushHistory()
		if a.installer != nil {
			a.installer.Close()
			select {
			case <-a.installer.Done():
			case <-time.After(600 * time.Millisecond):
			}
		}
		a.bindEscape(false)
		a.unbindHistoryShortcut()
		a.closeXASR()
		if a.xasrDownloader != nil {
			a.xasrDownloader.Cancel()
		}
		if a.xasrEngine != nil {
			a.xasrEngine.Unload("")
		}
		a.hotkeyLock.Release()
		a.hotkeyLock = nil
		cancel()
		if a.bluetooth != nil {
			a.bluetooth.Close()
		}
		if a.speech != nil {
			a.speech.Close()
		}
	})
	_ = mygo.App.Run()
}

// startTray puts go-voice in the menu bar: settings, the update check, and
// quit.
func (a *application) startTray(icon []byte) {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           icon,
		IconIsTemplate: true,
		ToolTip:        "伊言",
		Menu:           a.trayMenu(),
	})
	if err != nil {
		a.view.Snapshot.Status = "菜单栏图标不可用"
		return
	}
	a.tray = tray
}

// trayMenu is the menu of the menu-bar icon: the latest dictations to
// copy, settings, the update check, and quit.
func (a *application) trayMenu() *mygo.Menu {
	historyItem := &mygo.MenuItem{Label: "历史记录…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showHistory() }}
	if shortcut.Enabled(a.config.HistoryShortcut) {
		historyItem.Accelerator = a.config.HistoryShortcut
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "最近记录", Submenu: a.recentMenu()},
		historyItem,
		mygo.Separator(),
		{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { a.checkForUpdates() }},
		mygo.Separator(),
		{Label: "退出 伊言", Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
}
func appMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleFileMenu},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

func mainWindowOptions(atLogin bool, content mygo.Content) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "伊言", Width: 1120, Height: 840, MinWidth: 920, MinHeight: 660, Hidden: atLogin,
		AlwaysOnTop:     true,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		TitleBarHeight:  appui.TitleBarHeight,
		BackgroundColor: "light-dark(#EFF3FA, #0A0D16)",
		Content:         content,
	}
}

func (a *application) mainWin() mainWindow {
	if a.testWindow != nil {
		return a.testWindow
	}
	if a.window != nil {
		return a.window
	}
	return nil
}

func (a *application) syncDock() {
	if a.quitting {
		return
	}
	visible := hasVisibleAppWindow()
	if !visible {
		if w := a.mainWin(); w != nil && w.IsVisible() {
			visible = true
		}
	}
	setDockVisible(visible)
}

func (a *application) closeMain() {
	if w := a.mainWin(); w != nil {
		w.Hide()
	}
	a.stopIdleInstaller()
	a.syncDock()
}

func (a *application) missingRequiredPermissions() []permission.Name {
	return a.permissions.MissingFor(a.config.ASR.UsesAppleSpeech())
}

func (a *application) showMain() {
	w := a.mainWin()
	if w == nil {
		return
	}
	a.readLoginItemAsync()
	if len(a.missingRequiredPermissions()) > 0 || (hotkey.Enabled(a.config.Hotkey) && a.permissions[permission.Microphone] != permission.Granted) {
		a.queryPermissions()
	}
	setDockVisible(true)
	w.SetAlwaysOnTop(true)
	w.Show()
	w.Restore()
	w.Focus()
}

// The system's login item, appearance, global shortcuts, and Dock tile of go-voice; tests replace them.
var (
	setOpenAtLogin           = func(open bool) error { return mygo.App.SetOpenAtLogin(open) }
	openAtLogin              = func() bool { return mygo.App.OpenAtLogin() }
	setThemeSource           = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }
	registerGlobalShortcut   = func(acc string, fn func()) error { return mygo.GlobalShortcut.Register(acc, fn) }
	unregisterGlobalShortcut = func(acc string) { mygo.GlobalShortcut.Unregister(acc) }
	setDockVisible           = func(visible bool) {
		if visible {
			if mygo.App.ActivationPolicy() != mygo.ActivationPolicyRegular {
				mygo.App.Dock.Show()
			}
			return
		}
		if mygo.App.ActivationPolicy() != mygo.ActivationPolicyAccessory {
			mygo.App.Dock.Hide()
		}
	}
	hasVisibleAppWindow = func() bool {
		for _, w := range mygo.Windows() {
			if !w.IsPanel() && !w.IsDestroyed() && w.IsVisible() {
				return true
			}
		}
		return false
	}
)

func (a *application) applyAppearance() {
	switch appui.NormalizeAppearance(a.config.Appearance) {
	case appui.AppearanceLight:
		setThemeSource(mygo.ThemeLight)
	case appui.AppearanceDark:
		setThemeSource(mygo.ThemeDark)
	default:
		setThemeSource(mygo.ThemeSystem)
	}
}

func (a *application) setAppearance(mode string) {
	a.config.Appearance = appui.NormalizeAppearance(mode)
	a.saveSettings()
	a.applyAppearance()
	a.refresh()
	if a.hud != nil && a.hudShown {
		a.hud.Invalidate()
	}
}

const loginItemsURL = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"

// setLoginItem adds go-voice to the login items, or removes it, then shows
// what the system now has: a new login item may wait for approval.
func (a *application) setLoginItem(open bool) {
	err := setOpenAtLogin(open)
	s := &a.view.Snapshot
	s.OpenAtLogin = openAtLogin()
	s.LoginApproval = open && !s.OpenAtLogin && loginNeedsApproval(err)
	s.LoginFeedback, s.LoginFeedbackOK = loginMessage(open, err)
	a.refresh()
}

// readLoginItem catches up with changes made in System Settings, such as
// allowing a login item that waited for approval.
func (a *application) readLoginItem() {
	a.applyLoginItem(openAtLogin())
}

func (a *application) readLoginItemAsync() {
	if a.window == nil {
		a.readLoginItem()
		return
	}
	go func() {
		open := openAtLogin()
		a.post(func() { a.applyLoginItem(open) })
	}()
}

func (a *application) applyLoginItem(open bool) {
	s := &a.view.Snapshot
	changed := s.OpenAtLogin != open
	s.OpenAtLogin = open
	if s.LoginApproval && s.OpenAtLogin {
		s.LoginApproval = false
		s.LoginFeedback, s.LoginFeedbackOK = loginMessage(true, nil)
		changed = true
	}
	if changed {
		a.mark(paintView)
	}
}

// loginNeedsApproval: MyGo registered the login item, but the user has to
// allow it in System Settings > General > Login Items.
func loginNeedsApproval(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Login Items")
}

// loginMessage says in the interface's language how a change of the login
// item ended.
func loginMessage(open bool, err error) (string, bool) {
	switch {
	case err == nil && open:
		return "已开启：下次登录 Mac 时伊言会在菜单栏后台启动。", true
	case err == nil:
		return "已关闭登录时打开。", true
	case loginNeedsApproval(err):
		return "已添加到登录项，等待在系统设置中允许。", false
	case strings.Contains(err.Error(), "app bundle"):
		return "无法更改：请启动打包后的 go-voice.app，而不是直接运行可执行文件。", false
	}
	verb := "无法关闭"
	if open {
		verb = "无法开启"
	}
	return verb + "登录时打开：" + strings.TrimPrefix(err.Error(), "mygo: "), false
}

// checkForUpdates opens the update window, or says why this build cannot
// update itself.
func (a *application) checkForUpdates() {
	mygo.App.Focus()
	var parent *mygo.Window
	if a.window != nil && a.window.IsVisible() && !a.window.IsMinimized() {
		parent = a.window
	}
	// Enabled probes the install location, and Message is modal: keep both
	// off the main thread.
	go func() {
		if mygo.Updater.Enabled() {
			updater.CheckForUpdates()
			return
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  parent,
			Type:    mygo.MessageInfo,
			Title:   "检查更新",
			Message: "此版本无法自动更新",
			Detail:  updatesUnavailableDetail(mygo.App.Version(), mygo.IsDev()),
		})
	}()
}

// updatesUnavailableDetail explains why a build does not update itself:
// debug builds never do, and release builds need to write where they are
// installed.
func updatesUnavailableDetail(version string, development bool) string {
	if development || version == "" {
		return "开发版不会自动更新。请从 GitHub Releases 安装正式版。"
	}
	return "当前版本 " + version + "。伊言无法写入当前安装位置，请将它移到“应用程序”或 ~/Applications 后再检查更新。"
}
func (a *application) post(fn func()) {
	mygo.RunOnMain(func() {
		if a.quitting {
			return
		}
		a.inPost = true
		fn()
		a.inPost = false
		a.flush()
	})
}
func (a *application) mark(p paintKind) { a.paint |= p }
func (a *application) flush() {
	if a.paint == 0 {
		return
	}
	if a.paint&paintCatalog != 0 {
		a.syncCatalog()
		a.paint |= paintSession | paintView
	}
	if a.paint&paintSession != 0 {
		a.syncSession()
		a.paint |= paintView
	}
	if a.paint&paintView != 0 {
		a.present()
	}
	a.paint = 0
}
func (a *application) initialize() {
	a.installState = firmware.Initial()
	base, e := os.UserConfigDir()
	if e != nil {
		a.setStatus("无法访问应用数据目录")
		base = ""
	}
	a.directory = filepath.Join(base, "MyGo-GoVoice")
	vocabularyPath := filepath.Join(a.directory, "vocabulary.json")
	a.store, e = vocabulary.Load(vocabularyPath)
	if e != nil {
		a.setStatus("词库加载失败")
	} else if _, statErr := os.Stat(vocabularyPath); os.IsNotExist(statErr) {
		// First run: start from the vocabulary that ships with the app.
		a.store = vocabulary.Defaults()
	}
	if b, e := os.ReadFile(filepath.Join(a.directory, "settings.json")); e == nil && len(b) < 16384 {
		var s settings
		if json.Unmarshal(b, &s) == nil {
			a.config = s
		}
	}
	if ls, err := learning.Load(filepath.Join(a.directory, "learning.json")); err == nil {
		a.learning = ls
	}
	a.loadHistory()
	a.config.ASR = asr.Normalize(a.config.ASR)
	a.config.XASRMirror = xasr.NormalizeMirror(a.config.XASRMirror)
	a.config.Jev = jev.Normalize(a.config.Jev)
	a.config.Hotkey = hotkey.Normalize(a.config.Hotkey)
	a.config.HistoryShortcut = shortcut.Normalize(a.config.HistoryShortcut)
	a.config.Appearance = appui.NormalizeAppearance(a.config.Appearance)
	a.initXASR()
	a.applyAppearance()
	a.applyASR()
	a.readLoginItemAsync()
	a.initInstallerMetaAsync()
	go func() {
		_ = phonetics.Warmup()
		_ = segmentation.Warmup()
	}()
	a.view.Actions = appui.Actions{
		EnsureInstaller: a.ensureInstaller,
		FirmwareScan: func() {
			if a.installer == nil && !a.installerTried {
				a.ensureInstaller()
			}
			if a.installState.Scan() {
				a.sendInstaller(firmware.Request{Type: "scan"})
				a.refresh()
			}
		},
		FirmwareSelect:  func(id string) { a.installState.Select(id); a.refresh() },
		FirmwareInstall: a.installFirmware,
		Scan:            func() { a.sendBluetooth(map[string]any{"type": "scan"}) },
		Select: func(id string) {
			if a.installState.Busy() {
				return
			}
			a.effects(a.coordinator.Disconnect())
			a.subscribed = false
			a.hello = nil
			a.config.Peripheral = id
			a.saveSettings()
			a.sendBluetooth(map[string]any{"type": "set-preferred-device", "deviceId": id})
			a.mark(paintSession)
			a.flush()
		},
		Forget: func() {
			a.effects(a.coordinator.Disconnect())
			a.config.Peripheral = ""
			a.subscribed = false
			a.hello = nil
			a.saveSettings()
			a.sendBluetooth(map[string]any{"type": "set-preferred-device", "deviceId": nil})
			a.mark(paintSession)
			a.flush()
		},
		Cancel: func() { a.effects(a.coordinator.Cancel("已取消")) },
		Commit: func() {
			// The panel took the keyboard when clicked: hide it first so the
			// paste reaches the app the user dictated into.
			a.hideHUD()
			if a.refineCancel != nil {
				a.refineCancel()
				a.refineCancel = nil
			}
			a.localReply = nil
			a.effects(a.coordinator.Commit())
		},
		Warmup: func() {
			if a.coordinator.Active {
				return
			}
			if a.config.ASR.IsXASR() {
				if a.xasrEngine != nil {
					a.xasrEngine.PreloadAsync(a.config.ASR.Model)
				}
				return
			}
			a.sendSpeech(map[string]any{"type": "warmup"})
		},
		RequestPermission: a.requestPermission,
		OpenSettings: func(n permission.Name) {
			if e := mygo.Shell.OpenExternal(permission.SettingsURL(n)); e != nil {
				a.setStatus("无法打开系统设置")
			}
		},
		Put: func(previous string, t vocabulary.Term) {
			if e := a.store.Update(previous, t); e != nil {
				a.setStatus(vocabularyError(e))
			} else {
				a.saveVocabulary()
			}
			a.refresh()
		},
		Delete: func(term string) { _ = a.store.Delete(term, false); a.saveVocabulary(); a.refresh() },
		PutReplacement: func(previous string, r vocabulary.Replacement) {
			if e := a.store.PutReplacement(previous, r); e != nil {
				a.setStatus(vocabularyError(e))
			} else {
				a.saveVocabulary()
			}
			a.refresh()
		},
		DeleteReplacement: func(from string) { a.store.DeleteReplacement(from); a.saveVocabulary(); a.refresh() },
		ImportVocabulary:  a.importVocabulary,
		UndoLearned:       a.undoLearned,
		SetLearn: func(on bool) {
			a.config.LearnOff = !on
			a.saveSettings()
			a.refresh()
		},
		SetEditLearn: func(on bool) {
			a.config.EditLearnOff = !on
			a.saveSettings()
			a.applyEditObservation()
			a.refresh()
		},
		SetOnlineHotwords: func(on bool) {
			a.config.OnlineHotwords = on
			a.saveSettings()
			a.refresh()
		},
		SetXASRMirror: func(mirror string) {
			a.config.XASRMirror = xasr.NormalizeMirror(mirror)
			a.saveSettings()
			a.refresh()
		},
		SetXASRHotwords: func(on bool) {
			a.config.XASRHotwordsOff = !on
			a.saveSettings()
			a.refresh()
		},
		DownloadXASR: a.downloadXASR,
		CancelXASR: func() {
			if a.xasrDownloader != nil {
				a.xasrDownloader.Cancel()
			}
		},
		DeleteXASR: a.deleteXASRModel,
		PutAppProfile: func(p learning.AppProfile) {
			if err := a.learning.PutAppProfile(p); err != nil {
				a.setStatus("应用文风规则无效，未保存")
			} else {
				a.saveLearning()
			}
			a.refresh()
		},
		ToggleAppProfile: func(appID string, enabled bool) {
			a.learning.SetAppProfileEnabled(appID, enabled)
			a.saveLearning()
			a.refresh()
		},
		DeleteAppProfile: func(appID string) {
			a.learning.DeleteAppProfile(appID)
			a.saveLearning()
			a.refresh()
		},
		Quit:           func() { mygo.App.Quit() },
		SetOpenAtLogin: a.setLoginItem,
		SetAppearance:  a.setAppearance,
		OpenLoginItems: func() {
			if e := mygo.Shell.OpenExternal(loginItemsURL); e != nil {
				a.setStatus("无法打开系统设置")
			}
		},
		ConfigurePacks:              a.configurePacks,
		DeleteHistory:               a.deleteHistory,
		ClearHistory:                a.clearHistory,
		CorrectHistory:              a.correctHistory,
		DismissStatus:               func() { a.clearStatus(); a.mark(paintView); a.flush() },
		SetHotkey:                   a.setHotkey,
		SetHistoryShortcut:          a.setHistoryShortcut,
		SetHistoryShortcutRecording: a.setHistoryShortcutRecording,
		ExportVocabulary:            a.exportVocabulary,
		ConfigureASR:                a.configureASR,
		TestASR:                     a.testASR,
		DeleteASRKey:                a.deleteASRKey,
		CheckKey:                    a.checkKey,
		ConfigureJev:                a.configureJev,
		TestJev:                     a.testJev,
		DeleteJevKey:                a.deleteJevKey,
		Configure: func(c refinement.Config, key string) {
			a.config.Refinement = c
			saved := a.writeSettings()
			if key == "" || saved != nil {
				msg, ok := settingsMessage(c, saved, false, nil)
				a.setFeedback(c, msg, ok)
				a.refresh()
				return
			}
			go func() {
				e := (keychain.Store{}).Set(ctxOrBackground(a.ctx), c.Endpoint, key)
				a.post(func() {
					if e == nil {
						a.noteKey(c.Endpoint, true)
					}
					msg, ok := settingsMessage(c, nil, true, e)
					a.setFeedback(c, msg, ok)
				})
			}()
		},
		Credential: func(endpoint, secret string) {
			c := a.view.Config
			if msg, ok := credentialPrecheck(endpoint, secret); !ok {
				a.setFeedback(c, msg, false)
				a.refresh()
				return
			}
			go func() {
				e := (keychain.Store{}).Set(ctxOrBackground(a.ctx), endpoint, secret)
				a.post(func() {
					if e != nil {
						a.setFeedback(c, "API key 存入钥匙串失败，请重试或检查钥匙串访问权限。", false)
					} else {
						a.noteKey(endpoint, true)
						a.setFeedback(c, "API key 已存入钥匙串。", true)
					}
				})
			}()
		},
		TestRemote: func(c refinement.Config, key string) {
			if a.view.Snapshot.Testing {
				return
			}
			a.view.Snapshot.Testing, a.view.Snapshot.Feedback = true, ""
			a.refresh()
			go func() {
				out, err := refinement.Test(ctxOrBackground(a.ctx), c, key, keychain.Store{})
				a.post(func() {
					a.view.Snapshot.Testing = false
					msg, ok := remoteTestMessage(out, err)
					a.setFeedback(c, msg, ok)
				})
			}()
		},
		DeleteCredential: func(endpoint string) {
			c := a.view.Config
			if strings.TrimSpace(endpoint) == "" {
				a.setFeedback(c, "请先填写端点：API key 按端点保存在钥匙串中。", false)
				a.refresh()
				return
			}
			go func() {
				e := (keychain.Store{}).Delete(ctxOrBackground(a.ctx), endpoint)
				a.post(func() {
					if e != nil {
						a.setFeedback(c, "没有删除：钥匙串中没有此端点的 API key，或无法访问钥匙串。", false)
					} else {
						a.noteKey(endpoint, false)
						a.setFeedback(c, "已从钥匙串删除此端点的 API key。", true)
					}
				})
			}()
		},
	}
	a.refresh()
}

// setFeedback shows the result of an action of the refinement page for the
// draft c it acted on.
func (a *application) setFeedback(c refinement.Config, msg string, ok bool) {
	s := &a.view.Snapshot
	s.Feedback, s.FeedbackOK, s.FeedbackFor = msg, ok, c
	a.mark(paintView)
}

// settingsMessage tells how saving the refinement settings c ended: the
// settings file, the typed API key when there was one, and what the remote
// engine still lacks.
func settingsMessage(c refinement.Config, saved error, typedKey bool, key error) (string, bool) {
	if saved != nil {
		return "保存设置失败：无法写入 ~/Library/Application Support/MyGo-GoVoice/。", false
	}
	msg := "设置已保存。"
	if typedKey {
		if key != nil {
			return "设置已保存，但 API key 存入钥匙串失败，请重试。", false
		}
		msg = "设置已保存，API key 已存入钥匙串。"
	}
	if c.Engine == "remote" && refinement.CheckRemote(c) != nil {
		return msg + "远端润色还需要以 https:// 开头的端点和模型名称。", false
	}
	return msg, true
}

// credentialPrecheck refuses to save a key without one or without the
// endpoint that keys it in the keychain.
func credentialPrecheck(endpoint, secret string) (string, bool) {
	switch {
	case strings.TrimSpace(endpoint) == "":
		return "请先填写端点：API key 按端点保存在钥匙串中。", false
	case secret == "":
		return "请先输入 API key。", false
	}
	return "", true
}

// remoteTestMessage tells the user how the connection test of the
// OpenAI-compatible interface ended, and what to check when it failed.
func remoteTestMessage(res refinement.TestResult, err error) (string, bool) {
	var status *refinement.StatusError
	switch {
	case err == nil:
		out := res.Text
		if r := []rune(out); len(r) > 60 {
			out = string(r[:60]) + "…"
		}
		thinking := "已请求关闭思考模式"
		if !res.ThinkingOff {
			thinking = "该服务不接受关闭思考的参数，按模型默认方式调用"
		}
		return fmt.Sprintf("连接成功（%.1f 秒，%s），润色示例：%s", res.Elapsed.Seconds(), thinking, out), true
	case errors.Is(err, refinement.ErrConfig):
		return "请填写以 https:// 开头的端点（不含查询参数）和模型名称。", false
	case errors.Is(err, refinement.ErrKey):
		return "没有可用的 API key：请在上方输入，或先保存到钥匙串。", false
	case errors.Is(err, context.DeadlineExceeded):
		return "连接超时（30 秒）：请检查端点地址和网络。", false
	case errors.Is(err, refinement.ErrResponse):
		return "已连接，但返回内容不符合所选接口格式：请确认接口类型（Chat Completions 或 Responses）。", false
	case errors.As(err, &status):
		switch code := status.Code; {
		case code == 401 || code == 403:
			return fmt.Sprintf("API key 无效或没有权限（HTTP %d）。", code), false
		case code == 404:
			return "找不到接口或模型（HTTP 404）：请检查端点是否包含 /v1 等版本路径，以及模型名称。", false
		case code == 429:
			return "请求过于频繁或额度不足（HTTP 429）。", false
		case code >= 500:
			return fmt.Sprintf("服务端出错（HTTP %d），请稍后再试。", code), false
		default:
			return fmt.Sprintf("服务拒绝了请求（HTTP %d）：请检查模型名称和接口类型。", code), false
		}
	}
	return "无法连接到端点：请检查地址、网络或代理设置。", false
}

func ctxOrBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
func (a *application) saveSettings() {
	if a.writeSettings() != nil {
		a.setStatus("保存设置失败")
	}
}

// writeSettings replaces settings.json atomically.
func (a *application) writeSettings() error {
	if e := os.MkdirAll(a.directory, 0700); e != nil {
		return e
	}
	b, _ := json.Marshal(a.config)
	tmp := filepath.Join(a.directory, "settings.json.tmp")
	if e := os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(a.directory, "settings.json"))
}
func (a *application) saveVocabulary() {
	if a.directory == "" {
		return
	}
	if e := a.store.Save(filepath.Join(a.directory, "vocabulary.json")); e != nil {
		a.setStatus("词库保存失败")
	}
}
func (a *application) saveLearning() {
	if a.directory == "" {
		return
	}
	if e := a.learning.Save(filepath.Join(a.directory, "learning.json")); e != nil {
		a.setStatus("学习数据保存失败")
	}
}
func (a *application) refresh() {
	a.paint = paintCatalog | paintSession | paintView
	a.flush()
}
func (a *application) syncCatalog() {
	s := &a.view.Snapshot
	s.Terms = append([]vocabulary.Term(nil), a.store.Terms...)
	s.Packs = a.config.Packs
	s.Replacements = append([]vocabulary.Replacement(nil), a.store.Replacements...)
	s.AppProfiles = append([]learning.AppProfile(nil), a.learning.AppProfiles...)
	s.CurrentAppID = a.currentAppID
	s.CurrentAppName = a.currentAppName
	s.Permissions = make(permission.Set, len(a.permissions))
	for n, st := range a.permissions {
		s.Permissions[n] = st
	}
}
func (a *application) syncSession() {
	s := &a.view.Snapshot
	s.Install = a.installState
	s.SpeechActive = a.coordinator.Active
	c := &a.coordinator
	s.Selected = a.config.Peripheral
	s.Ready = c.Ready
	s.Phase = c.Phase
	s.Meter = c.Meter
	s.Partial = c.Partial
	s.Original = c.Original
	s.Refined = c.Refined
	s.Config = a.config.Refinement
	s.ASR = a.config.ASR
	s.Jev = a.config.Jev
	s.Hotkey = a.config.Hotkey
	s.HistoryShortcut = a.config.HistoryShortcut
	s.Appearance = a.config.Appearance
	s.Learn = !a.config.LearnOff
	s.EditLearn = !a.config.EditLearnOff
	s.OnlineHotwords = a.config.OnlineHotwords
	s.XASRMirror = xasr.NormalizeMirror(a.config.XASRMirror)
	s.XASRHotwords = !a.config.XASRHotwordsOff
	s.XASRDownload = a.xasrDownloadSnap
	s.XASREngine = a.xasrEngineSnap
	s.CanCommit = c.CanCommit()
	s.Limit, s.Limited = c.LimitDuration(), c.Limited
	if c.Status != a.lastCoordStatus {
		a.lastCoordStatus = c.Status
		if msg := appui.DisplayStatus(c.Status); msg != "" {
			a.setStatus(msg)
		}
	}
	a.setLiveState(c.Active, c.Stream != nil)
}

const statusLinger = 4 * time.Second

func (a *application) clearStatus() {
	a.lastCoordStatus = ""
	a.statusUntil = time.Time{}
	a.view.Snapshot.Status = ""
}

func (a *application) setStatus(raw string) {
	msg := appui.DisplayStatus(raw)
	a.view.Snapshot.Status = msg
	if msg == "" {
		a.statusUntil = time.Time{}
		return
	}
	a.statusUntil = time.Now().Add(statusLinger)
	deadline := a.statusUntil
	if a.window != nil {
		time.AfterFunc(statusLinger+50*time.Millisecond, func() {
			a.post(func() {
				a.expireStatus(time.Now(), deadline)
			})
		})
	}
}

func (a *application) expireStatus(now, deadline time.Time) {
	if a.statusUntil.IsZero() || (!deadline.IsZero() && a.statusUntil != deadline) || now.Before(a.statusUntil) {
		return
	}
	a.statusUntil = time.Time{}
	if a.view.Snapshot.Status != "" {
		a.view.Snapshot.Status = ""
		a.mark(paintView)
	}
}

func joinStatus(note, status string) string {
	n := strings.TrimSpace(note)
	s := appui.DisplayStatus(status)
	switch {
	case n == "":
		return s
	case s == "":
		return n
	default:
		return n + " " + s
	}
}

func (a *application) setLiveState(active, bleStream bool) {
	a.bleStreaming.Store(active && bleStream)
	was := a.live.Swap(active)
	if active && !was && a.liveWake != nil {
		select {
		case a.liveWake <- struct{}{}:
		default:
		}
	}
}
func (a *application) present() {
	if a.window != nil && a.window.IsVisible() {
		// A live dictation capsule does not need to rebuild hidden settings pages.
		sessionOnly := a.paint&paintCatalog == 0 && a.hudShown && a.view.Page != appui.VoicePage && a.view.Page != appui.HistoryPage
		if !sessionOnly {
			a.window.Invalidate()
		}
	}
	a.syncHUD()
}

const hudLinger = 1500 * time.Millisecond

// syncHUD shows the capsule while a session records and processes, hides it
// before insertion, and keeps a cancelled or failed session's reason briefly.
func (a *application) syncHUD() {
	if a.hud == nil {
		return
	}
	c := &a.coordinator
	switch {
	case c.Active && c.Phase != "inserting":
		a.hudUntil = time.Time{}
		a.view.Snapshot.Learned = nil
		a.showHUD()
		a.bindEscape(true)
	case a.hudShown && c.Active:
		a.hideHUD()
	case a.hudShown:
		a.bindEscape(false)
		a.unbindHistoryShortcut()
		if a.hudUntil.IsZero() {
			a.lingerHUD(hudLinger)
		} else if time.Now().After(a.hudUntil) {
			a.hideHUD()
		}
	}
	if a.hudShown {
		a.hud.Invalidate()
	}
}

// lingerHUD hides the capsule after d, unless something shows it again.
func (a *application) lingerHUD(d time.Duration) {
	a.hudUntil = time.Now().Add(d)
	deadline := a.hudUntil
	time.AfterFunc(d+50*time.Millisecond, func() {
		a.post(func() {
			if !a.hudShown || a.hudUntil.IsZero() || a.hudUntil != deadline || time.Now().Before(a.hudUntil) {
				return
			}
			a.hideHUD()
		})
	})
}

// learnLinger is how long the capsule offers to undo the words it learned.
const learnLinger = 4 * time.Second

// learn adds the new words of an inserted dictation to the vocabulary and
// offers to undo it in the capsule. With refined, the words come from the
// refinement's answer; otherwise the local rule finds Latin names.
func (a *application) learn(text string, refined bool) {
	if a.config.LearnOff || text == "" {
		return
	}
	var words []string
	if refined {
		words = a.store.Accept(a.aiTerms, text, vocabulary.MaxLearned)
	} else {
		words = a.store.NewTerms(text, vocabulary.MaxLearned)
	}
	a.aiTerms, a.aiTermsOK = nil, false
	added := a.store.Learn(words)
	if len(added) == 0 {
		return
	}
	a.saveVocabulary()
	a.view.Snapshot.Learned = added
	a.showHUD()
	a.lingerHUD(learnLinger)
	a.mark(paintCatalog)
}

// undoLearned removes the words the last dictation added, and keeps them
// from being learned again.
func (a *application) undoLearned() {
	if len(a.view.Snapshot.Learned) == 0 {
		return
	}
	words := append([]string(nil), a.view.Snapshot.Learned...)
	a.store.Unlearn(words)
	a.learning.RollbackTerms(words)
	a.saveVocabulary()
	a.saveLearning()
	a.hideHUD()
	a.refresh()
}

// showHUD shows the capsule on the display with the pointer.
func (a *application) showHUD() {
	if a.hud == nil || a.hudShown {
		return
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	a.hud.SetPosition(d.WorkArea.X+(d.WorkArea.Width-appui.HUDWidth)/2, d.WorkArea.Y+d.WorkArea.Height-appui.HUDHeight-8)
	a.hud.ShowInactive()
	a.hudShown = true
}

// flashHUD shows why the hotkey did not start, for as long as a failed
// session's reason.
func (a *application) flashHUD(reason string) {
	a.coordinator.Status = reason
	a.lastCoordStatus = reason
	a.setStatus(reason)
	a.hudUntil = time.Time{}
	a.showHUD()
	a.mark(paintSession)
}

func (a *application) hideHUD() {
	a.bindEscape(false)
	a.hudUntil = time.Time{}
	a.view.Snapshot.Learned = nil
	if a.hud != nil && a.hudShown {
		a.hud.Hide()
	}
	a.hudShown = false
}

// bindEscape claims Escape system-wide only while a session runs, so the
// capsule cancels it without taking the keyboard from the target app.
func (a *application) bindEscape(on bool) {
	switch {
	case on && !a.escapeSet:
		a.escapeSet = mygo.GlobalShortcut.Register("Escape", func() {
			a.post(func() { a.effects(a.coordinator.Cancel("已取消")) })
		}) == nil
	case !on && a.escapeSet:
		mygo.GlobalShortcut.Unregister("Escape")
		a.escapeSet = false
	}
}
func nativePath(exe, name string) string {
	return filepath.Join(filepath.Dir(exe), "..", "Resources", "native", name+".app", "Contents", "MacOS", name)
}

func (a *application) initInstallerMetaAsync() {
	go func() {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		paths := firmware.BundlePaths(exe)
		ver := firmware.ReadVersion(paths.Manifest)
		a.post(func() {
			a.installPaths = paths
			if a.view.Snapshot.BundledFirmware != ver {
				a.view.Snapshot.BundledFirmware = ver
				a.mark(paintView)
			}
		})
	}()
}

func (a *application) startNative() {
	go a.maintenanceLoop()
	go a.sessionLoop()
	go func() {
		exe, _ := os.Executable()
		var (
			mu                   sync.Mutex
			attached             bool
			earlySpeech, earlyBT []bridge.Event
			sp, bt               *bridge.Process
			spErr, btErr         error
			wg                   sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			sp, spErr = bridge.Start(a.ctx, nativePath(exe, "SpeechBridge"), func(event bridge.Event) {
				mu.Lock()
				if !attached {
					earlySpeech = append(earlySpeech, event)
					mu.Unlock()
					return
				}
				mu.Unlock()
				a.post(func() { a.onSpeech(event) })
			})
		}()
		go func() {
			defer wg.Done()
			bt, btErr = bridge.Start(a.ctx, nativePath(exe, "BluetoothHelper"), func(event bridge.Event) {
				mu.Lock()
				if !attached {
					earlyBT = append(earlyBT, event)
					mu.Unlock()
					return
				}
				mu.Unlock()
				a.post(func() { a.onBluetooth(event) })
			})
		}()
		wg.Wait()
		a.post(func() {
			if a.quitting {
				if sp != nil {
					sp.Close()
				}
				if bt != nil {
					bt.Close()
				}
				return
			}
			mu.Lock()
			attached = true
			spBatch, btBatch := earlySpeech, earlyBT
			earlySpeech, earlyBT = nil, nil
			mu.Unlock()

			a.speech = sp
			a.bluetooth = bt
			if spErr != nil {
				a.setStatus("语音组件启动失败")
				a.mark(paintView)
			}
			if btErr != nil {
				a.setStatus("蓝牙组件启动失败")
				a.mark(paintView)
			}
			if bt != nil && a.config.Peripheral != "" {
				a.sendBluetooth(map[string]any{"type": "set-preferred-device", "deviceId": a.config.Peripheral})
			}
			if sp != nil {
				if a.config.ASR.UsesAppleSpeech() {
					a.sendSpeech(map[string]any{"type": "warmup"})
				}
				a.applyHotkey()
				a.applyEditObservation()
			}
			a.queryPermissions()
			for _, ev := range btBatch {
				a.onBluetooth(ev)
			}
			for _, ev := range spBatch {
				a.onSpeech(ev)
			}
		})
	}()
}

func (a *application) maintenanceLoop() {
	// Grants change in System Settings without telling the app: re-read them
	// only when required grants are still missing or the user has the relevant
	// settings/permissions window open, avoiding background IPC/XPC wakeups.
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.post(func() {
				if a.view.Snapshot.HotkeyBusy {
					a.applyHotkey()
				}
				visible := a.window != nil && a.window.IsVisible() && !a.window.IsMinimized()
				if a.view.Snapshot.LoginApproval || (visible && a.view.PollsLogin()) {
					a.readLoginItemAsync()
				}
				reqMissing := !a.onboarded || len(a.missingRequiredPermissions()) > 0
				optVisible := visible && a.view.PollsPermissions() &&
					(a.permissions[permission.Automation] != permission.Granted ||
						(hotkey.Enabled(a.config.Hotkey) && a.permissions[permission.Microphone] != permission.Granted))
				if reqMissing || optVisible {
					a.queryPermissions()
				}
			})
		}
	}
}

func (a *application) sessionLoop() {
	if a.liveWake == nil {
		return
	}
	for {
		if !a.live.Load() {
			select {
			case <-a.ctx.Done():
				return
			case <-a.liveWake:
			}
		}
		interval := 100 * time.Millisecond
		if a.bleStreaming.Load() {
			interval = 40 * time.Millisecond
		}
		timer := time.NewTimer(interval)
		select {
		case <-a.ctx.Done():
			timer.Stop()
			return
		case now := <-timer.C:
			if !a.live.Load() {
				continue
			}
			a.post(func() {
				if !a.coordinator.Active {
					a.setLiveState(false, false)
					return
				}
				if e := a.coordinator.Tick(now); len(e) > 0 {
					a.effects(e)
				}
			})
		}
	}
}

func (a *application) ensureInstaller() {
	if a.installer != nil || a.installerStarting || a.installerTried || a.quitting {
		return
	}
	a.installerStarting = true
	a.installerTried = true
	paths := a.installPaths
	go func() {
		if paths.Helper == "" {
			exe, err := os.Executable()
			if err != nil {
				a.post(func() { a.installerStarting = false })
				return
			}
			paths = firmware.BundlePaths(exe)
		}
		ver := firmware.ReadVersion(paths.Manifest)
		p, err := firmware.Start(a.ctx, paths.Helper)
		a.post(func() {
			a.installerStarting = false
			a.installPaths = paths
			if ver != "" {
				a.view.Snapshot.BundledFirmware = ver
			}
			if err != nil {
				return
			}
			if a.quitting {
				p.Close()
				return
			}
			a.installer = p
			go a.watchInstaller(p)
		})
	}()
}

func (a *application) stopIdleInstaller() {
	if a.installer == nil || a.installState.Busy() || a.installState.Phase == "scanning" {
		return
	}
	p := a.installer
	a.installer = nil
	a.installerTried = false
	a.installState = firmware.Initial()
	a.view.ResetInstallerCheck()
	a.mark(paintSession)
	p.Close()
}

func (a *application) watchInstaller(p *firmware.Process) {
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	timeout := timer.C
	var mu sync.Mutex
	var queued []firmware.Event
	scheduled := false
	apply := func() {
		mu.Lock()
		batch := queued
		queued = nil
		scheduled = false
		mu.Unlock()
		if a.installer != p {
			return
		}
		for _, event := range batch {
			if a.installState.Apply(event) {
				a.view.Snapshot.Devices = nil
				a.sendBluetooth(map[string]any{"type": "scan"})
			}
		}
		a.mark(paintSession)
	}
	enqueue := func(e firmware.Event) {
		mu.Lock()
		queued = append(queued, e)
		if scheduled {
			mu.Unlock()
			return
		}
		scheduled = true
		mu.Unlock()
		a.post(apply)
	}
	stopTimeout := func() {
		if timeout == nil {
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timeout = nil
	}
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-p.Done():
			for {
				select {
				case e := <-p.Events():
					enqueue(e)
				default:
					a.post(func() {
						if a.installer != p {
							return
						}
						a.installState.Unavailable()
						a.installer = nil
						a.mark(paintSession)
					})
					return
				}
			}
		case e := <-p.Events():
			stopTimeout()
			enqueue(e)
		case <-timeout:
			timeout = nil
			a.post(func() {
				if a.installer != p {
					return
				}
				if !a.installState.HelperReady && a.installState.Phase == "unavailable" {
					p.Close()
					a.installer = nil
					a.mark(paintSession)
				}
			})
		}
	}
}
func (a *application) sendInstaller(r firmware.Request) {
	if a.installer == nil {
		a.installState.Unavailable()
		a.mark(paintSession)
		return
	}
	if err := a.installer.Send(r); err != nil {
		a.installer.Close()
		a.installer = nil
		a.installState.Unavailable()
		a.mark(paintSession)
	}
}
func (a *application) installFirmware() {
	if !a.installState.Install(a.coordinator.Active) {
		return
	}
	// Forget the BLE preference before installing so restart cannot silently bind it.
	a.effects(a.coordinator.Disconnect())
	a.subscribed = false
	a.hello = nil
	a.config.Peripheral = ""
	a.saveSettings()
	a.view.Snapshot.Connection = "已断开，正在安装固件"
	a.sendBluetooth(map[string]any{"type": "set-preferred-device", "deviceId": nil})
	a.sendInstaller(firmware.Request{Type: "install", Port: a.installState.Selected, FirmwarePath: a.installPaths.Firmware, ManifestPath: a.installPaths.Manifest})
	a.refresh()
}
func (a *application) sendBluetooth(v any) {
	if a.bluetooth != nil {
		if e := a.bluetooth.Send(v); e != nil {
			a.bluetooth.Close()
			a.bluetooth = nil
			a.effects(a.coordinator.Disconnect())
			a.setStatus("蓝牙服务连接中断")
			a.mark(paintView)
			if !a.inPost {
				a.flush()
			}
		}
	}
}
func (a *application) sendSpeech(v any) {
	if a.speech != nil {
		if e := a.speech.Send(v); e != nil {
			a.speech.Close()
			a.speech = nil
			a.effects(a.coordinator.Cancel("语音服务连接中断"))
			a.setStatus("语音服务连接中断")
			a.mark(paintView)
			if !a.inPost {
				a.flush()
			}
		}
	}
}
func (a *application) queryPermissions() {
	a.sendBluetooth(map[string]any{"type": "permissions"})
	a.sendSpeech(map[string]any{"type": "permissions"})
}

// requestPermission shows the system request while one can still appear,
// otherwise System Settings. Bluetooth asks on its own when the helper starts.
func (a *application) requestPermission(n permission.Name) {
	if n == permission.Bluetooth || !permission.Prompts(a.permissions[n]) {
		a.view.Actions.OpenSettings(n)
		return
	}
	a.sendSpeech(map[string]any{"type": "request-permission", "text": string(n)})
}

// onPermission records a helper report. The first time every grant has been
// reported, a missing required one opens the permissions page; a session that
// started without Speech ends with a clear reason rather than a timeout.
func (a *application) onPermission(e bridge.Event) {
	n, st, ok := permission.Parse(e.Permission, e.State)
	if !ok {
		return
	}
	prev, had := a.permissions[n]
	a.permissions[n] = st
	if !had || prev != st {
		a.mark(paintCatalog)
	}
	// Online and X-ASR recognition do not need the macOS Speech grant.
	if n == permission.Speech && st != permission.Granted && a.coordinator.Active && a.online == nil && a.xasrSession == nil && a.config.ASR.UsesAppleSpeech() {
		a.effects(a.coordinator.Cancel("语音识别未授权：请到“权限”页授权后重试"))
	}
	if n == permission.Microphone && (st == permission.Denied || st == permission.Restricted) && a.coordinator.Active && a.coordinator.Mic {
		a.effects(a.coordinator.Cancel(micDenied))
	}
	if a.onboarded {
		return
	}
	for _, name := range []permission.Name{permission.Bluetooth, permission.Speech, permission.Accessibility} {
		if _, reported := a.permissions[name]; !reported {
			return
		}
	}
	a.onboarded = true
	if len(a.missingRequiredPermissions()) > 0 && !a.installState.Busy() {
		a.view.Page = appui.PermissionsPage
		// Started at login without its window: the user must see what is missing.
		if a.atLogin {
			a.showMain()
		}
	}
}

func (a *application) onBluetooth(e bridge.Event) {
	if e.Type == "permission" {
		a.onPermission(e)
		return
	}
	if a.installState.Busy() {
		return
	}
	switch e.Type {
	case "discovered":
		for _, d := range a.view.Snapshot.Devices {
			if d.ID == e.DeviceID {
				return
			}
		}
		if len(a.view.Snapshot.Devices) < 64 {
			a.view.Snapshot.Devices = append(a.view.Snapshot.Devices, appui.Device{ID: e.DeviceID, Name: e.DeviceName})
			a.mark(paintView)
		}
	case "connected":
		a.view.Snapshot.Connection = "Connected; ATT payload ≥182 B"
		a.mark(paintView)
	case "subscribed":
		a.subscribed = true
		if a.hello != nil {
			a.effects(a.coordinator.Control(*a.hello, time.Now()))
		}
	case "control":
		v, err := protocol.ParseControl(e.Payload)
		if err != nil {
			a.effects(a.coordinator.Cancel("Invalid BLE control"))
			return
		}
		if v.Type == "hello" {
			a.hello = &v
			a.view.Snapshot.Firmware = v.Firmware
			a.mark(paintView)
			if !a.subscribed {
				return
			}
		}
		a.effects(a.coordinator.Control(v, time.Now()))
	case "audio":
		a.effects(a.coordinator.Audio(protocol.Frame{SessionID: e.SessionID, Sequence: e.Sequence, Payload: e.Payload}, time.Now()))
	case "error", "disconnected":
		a.subscribed = false
		a.hello = nil
		a.view.Snapshot.Connection = "Disconnected"
		a.mark(paintView)
		a.effects(a.coordinator.Disconnect())
	}
}
func (a *application) onSpeech(e bridge.Event) {
	if e.Type == "permission" {
		a.onPermission(e)
		return
	}
	if e.Type == "model" {
		a.view.Snapshot.Model = e.Message
		a.mark(paintView)
		return
	}
	if e.Type == "disconnected" {
		a.effects(a.coordinator.Cancel("Speech bridge exited"))
		return
	}
	switch e.Type {
	case "target":
		if e.AppID != "" {
			changed := a.currentAppID != e.AppID || a.currentAppName != e.AppName
			a.currentAppID, a.currentAppName = e.AppID, e.AppName
			a.view.Snapshot.CurrentAppID, a.view.Snapshot.CurrentAppName = e.AppID, e.AppName
			if e.SessionID != 0 && a.coordinator.Active && a.coordinator.Generation == e.SessionID {
				a.sessionAppID, a.sessionAppName = e.AppID, e.AppName
			}
			if changed {
				a.mark(paintView)
			}
		}
		return
	case "user-edit":
		a.onUserEdit(e)
		return
	case "style-summary":
		if !a.config.EditLearnOff && a.learning.ApplyConsolidatedStyle(e.AppID, "", e.Text, time.Now()) {
			a.saveLearning()
			a.mark(paintCatalog)
		}
		return
	case "hotkey":
		a.onHotkey(e.Text)
		return
	case "mic":
		a.effects(a.coordinator.MicAudio(e.SessionID, e.Payload, time.Now()))
		return
	case "mic-end":
		a.effects(a.coordinator.MicEnd(e.SessionID, time.Now()))
		return
	case "mic-error":
		if a.coordinator.Active && a.coordinator.Mic && a.coordinator.Generation == e.SessionID {
			a.effects(a.coordinator.Cancel("无法使用麦克风：请检查输入设备，或到“权限”页授权麦克风"))
		}
		return
	}
	if e.Type == "refined" && e.SessionID == a.coordinator.Generation && a.localReply != nil {
		select {
		case a.localReply <- e.Text:
		default:
		}
		return
	}
	if e.Type == "partial" || e.Type == "final" {
		// Known misrecognitions become their terms before anything shows,
		// inserts or refines the text.
		e.Text = a.store.Correct(e.Text)
	}
	inserted, refined := "", false
	if e.Type == "inserted" && a.coordinator.Active && a.coordinator.Phase == "inserting" && e.SessionID == a.coordinator.Generation {
		inserted = a.coordinator.Refined
		refined = a.aiTermsOK && a.aiTermsID == e.SessionID
	}
	a.effects(a.coordinator.Speech(e.Type, e.SessionID, e.Text, time.Now()))
	if inserted != "" && !a.coordinator.Active {
		if a.store.RecordUsage(inserted, a.sessionAppID, time.Now()) {
			a.saveVocabulary()
			a.mark(paintCatalog)
		}
		a.learn(inserted, refined)
	}
}

func (a *application) applyEditObservation() {
	mode := "on"
	if a.config.EditLearnOff {
		mode = "off"
	}
	if mode != a.observeEditsSent {
		a.observeEditsSent = mode
		a.sendSpeech(map[string]any{"type": "observe-edits", "text": mode})
	}
}

func (a *application) onUserEdit(e bridge.Event) {
	if a.config.EditLearnOff || e.Original == "" || e.Text == "" {
		return
	}
	appID := e.AppID
	if appID == "" {
		appID = a.currentAppID
	}
	appName := e.AppName
	if appName == "" {
		appName = a.currentAppName
	}
	apply := func() {
		var vocabTarget *vocabulary.Store
		if !a.config.LearnOff {
			vocabTarget = &a.store
		}
		out := a.learning.ObserveEdit(e.Original, e.Text, appID, appName, vocabTarget, refinement.IsCommonBaseWord, time.Now())
		if len(out.LearnedTerms) > 0 || len(out.PromotedRules) > 0 {
			a.saveVocabulary()
			a.mark(paintCatalog)
		}
		if out.RecordedExemplar || len(out.LearnedTerms) > 0 || len(out.PromotedRules) > 0 {
			a.saveLearning()
			a.mark(paintCatalog)
		}
		if len(out.LearnedTerms) > 0 && !a.coordinator.Active {
			a.view.Snapshot.Learned = out.LearnedTerms
			a.showHUD()
			a.lingerHUD(learnLinger)
			a.mark(paintView)
		}
		if out.ConsolidationPrompt != "" {
			a.consolidateAppStyleAsync(out.ConsolidateAppID, out.ConsolidateAppName, out.ConsolidationPrompt)
		}
	}
	if a.window == nil {
		apply()
		return
	}
	packs := a.config.Packs
	go func() {
		refinement.WarmupLocal(packs)
		a.post(apply)
	}()
}

func (a *application) consolidateAppStyleAsync(appID, appName, prompt string) {
	if appID == "" || prompt == "" {
		return
	}
	cfg := a.config.Refinement
	if cfg.Engine == "remote" && refinement.CheckRemote(cfg) == nil {
		go func() {
			summary, err := refinement.SummarizeStyle(ctxOrBackground(a.ctx), cfg, prompt, keychain.Store{})
			if err != nil || summary == "" {
				return
			}
			a.post(func() {
				if !a.config.EditLearnOff && a.learning.ApplyConsolidatedStyle(appID, appName, summary, time.Now()) {
					a.saveLearning()
					a.mark(paintCatalog)
				}
			})
		}()
		return
	}
	a.sendSpeech(map[string]any{"type": "style-summary", "text": prompt, "terms": []string{appID}})
}

// jsonFiles is the filter of the vocabulary file dialogs.
var jsonFiles = []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}

// importVocabulary merges a JSON file the user picks into the vocabulary.
func (a *application) importVocabulary() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: "导入词库", ButtonLabel: "导入", Filters: jsonFiles})
		if err != nil || len(paths) == 0 {
			return
		}
		b, err := readLimited(paths[0], 2*1024*1024)
		a.post(func() {
			if err != nil {
				a.setVocabFeedback("无法读取文件："+filepath.Base(paths[0]), false)
				return
			}
			res, err := a.store.Import(b)
			if err != nil {
				a.setVocabFeedback("导入失败：这不是 伊言导出的词库 JSON 文件。", false)
				return
			}
			a.saveVocabulary()
			a.setVocabFeedback(importMessage(res), true)
		})
	}()
}

// exportVocabulary writes the terms and replacements to a JSON file the
// user picks.
func (a *application) exportVocabulary() {
	b, err := a.store.Export()
	if err != nil {
		a.setVocabFeedback("导出失败。", false)
		return
	}
	terms, replacements := len(a.store.Terms), len(a.store.Replacements)
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, Title: "导出词库", ButtonLabel: "导出", DefaultPath: "go-voice-vocabulary.json", Filters: jsonFiles})
		if err != nil || path == "" {
			return
		}
		err = os.WriteFile(path, b, 0o644)
		a.post(func() {
			if err != nil {
				a.setVocabFeedback("导出失败：无法写入 "+filepath.Base(path), false)
				return
			}
			a.setVocabFeedback(fmt.Sprintf("已导出 %d 个词条、%d 条替换词到 %s。", terms, replacements, filepath.Base(path)), true)
		})
	}()
}

func (a *application) setVocabFeedback(msg string, ok bool) {
	a.view.Snapshot.VocabFeedback, a.view.Snapshot.VocabFeedbackOK = msg, ok
	a.mark(paintView)
}

// importMessage tells what an import added, updated and skipped.
func importMessage(r vocabulary.ImportResult) string {
	msg := fmt.Sprintf("已导入：新增 %d 个词条、%d 条替换词", r.TermsAdded, r.ReplacementsAdded)
	if r.TermsUpdated+r.ReplacementsUpdated > 0 {
		msg += fmt.Sprintf("，更新 %d 个词条、%d 条替换词", r.TermsUpdated, r.ReplacementsUpdated)
	}
	if r.Skipped > 0 {
		msg += fmt.Sprintf("，跳过 %d 条无效或冲突的内容", r.Skipped)
	}
	return msg + "。"
}

// readLimited reads a file of at most limit bytes.
func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("file too large")
	}
	return b, err
}

// vocabularyError says why a term was not saved.
func vocabularyError(e error) string {
	switch {
	case errors.Is(e, vocabulary.ErrReplacementTaken):
		return "这个原词已经有替换词了，请编辑原来那一条"
	case errors.Is(e, vocabulary.ErrReplacementIsTerm):
		return "原词是词库中的词条，不能被替换"
	case errors.Is(e, vocabulary.ErrInvalidReplacement):
		return "替换词无效：原词和替换词都要填写且不能相同，原词最多 64 字"
	}
	return "词条无效，未保存"
}
func (a *application) effects(effects []device.Effect) {
	for _, e := range effects {
		switch e.Type {
		case "host_ready":
			a.sendBluetooth(map[string]any{"type": "host_ready"})
		case "host_state":
			a.sendBluetooth(map[string]any{"type": "host_state", "state": e.State})
		case "start":
			a.clearStatus()
			a.beginHistory(e.ID)
			a.aiTerms, a.aiTermsID, a.aiTermsOK = nil, 0, false
			a.sessionAppID, a.sessionAppName = a.currentAppID, a.currentAppName
			a.terms = a.store.ContextualForApp(100, a.sessionAppID)
			a.correctionTerms = a.store.CorrectionTermsForApp(a.sessionAppID)
			a.sessionPacks = a.config.Packs
			a.warmupOnline()
			prewarmFlag := ""
			if a.config.Refinement.Mode != "off" && a.config.Refinement.Engine != "remote" {
				prewarmFlag = "prewarm"
			}
			if a.config.ASR.Online() {
				a.startOnline(e.ID, prewarmFlag)
			} else if a.config.ASR.IsXASR() {
				a.startXASR(e.ID, prewarmFlag)
			} else {
				cmd := map[string]any{"type": "start", "sessionId": e.ID, "terms": a.terms}
				if prewarmFlag != "" {
					cmd["text"] = prewarmFlag
				}
				a.sendSpeech(cmd)
			}
		case "pcm":
			if a.online != nil && a.onlineID == e.ID {
				a.online.PCM(e.PCM)
			} else if a.xasrSession != nil && a.xasrID == e.ID {
				a.xasrSession.PCM(e.PCM)
			} else {
				a.sendLocalPCM(e.ID, e.Sequence, e.PCM)
			}
		case "finish":
			if a.online != nil && a.onlineID == e.ID {
				a.online.Finish()
			} else if a.xasrSession != nil && a.xasrID == e.ID {
				a.xasrSession.Finish()
			} else {
				a.sendSpeech(map[string]any{"type": "finish", "sessionId": e.ID, "text": e.Text})
			}
		case "cancel":
			a.noteCancel(e.ID)
			a.closeOnline()
			a.closeXASR()
			if a.refineCancel != nil {
				a.refineCancel()
				a.refineCancel = nil
			}
			a.localReply = nil
			a.sendSpeech(map[string]any{"type": "cancel", "sessionId": e.ID})
		case "refine":
			a.refine(e)
		case "mic_start":
			a.sendSpeech(map[string]any{"type": "mic-start", "sessionId": e.ID})
		case "mic_stop":
			a.sendSpeech(map[string]any{"type": "mic-stop", "sessionId": e.ID})
		case "insert":
			// Never paste while the capsule could hold the keyboard.
			a.hideHUD()
			a.sendSpeech(map[string]any{"type": "insert", "sessionId": e.ID, "text": e.Text})
		default:
			a.sendSpeech(map[string]any{"type": e.Type, "sessionId": e.ID, "text": e.Text})
		}
	}
	a.trackHistory()
	a.setLiveState(a.coordinator.Active, a.coordinator.Stream != nil)
	a.mark(paintSession)
	if !a.inPost {
		a.flush()
	}
}

func encodePCM(id, seq uint32, pcm []byte) []byte {
	b := make([]byte, 0, 64+base64.StdEncoding.EncodedLen(len(pcm)))
	b = append(b, `{"type":"pcm","sessionId":`...)
	b = strconv.AppendUint(b, uint64(id), 10)
	b = append(b, `,"sequence":`...)
	b = strconv.AppendUint(b, uint64(seq), 10)
	b = append(b, `,"payloadBase64":"`...)
	b = base64.StdEncoding.AppendEncode(b, pcm)
	return append(b, '"', '}', '\n')
}

func (a *application) sendLocalPCM(id, seq uint32, pcm []byte) {
	if a.speech == nil {
		return
	}
	if e := a.speech.SendLine(encodePCM(id, seq, pcm)); e != nil {
		a.speech.Close()
		a.speech = nil
		a.effects(a.coordinator.Cancel("语音服务连接中断"))
		a.setStatus("语音服务连接中断")
	}
}
func (a *application) refine(e device.Effect) {
	if utf8.RuneCountInString(e.Text) > refinement.MaxRunes && (a.config.Refinement.Mode != "off" || a.config.Jev.Enabled) {
		// A long recording: the model steps would only time out or decline
		// it, so insert the recognized text, with the replacements, now.
		a.setStatus(longTextStatus)
		a.effects(a.coordinator.Speech("refinement_done", e.ID, a.store.Correct(e.Text), time.Now()))
		return
	}
	if a.config.Refinement.Mode == "off" && !a.config.Jev.Enabled && !a.store.NeedsSegmentation(e.Text) {
		// No refinement: insert the recognized text, with the vocabulary's
		// replacements, at once.
		a.effects(a.coordinator.Speech("refinement_done", e.ID, a.store.Correct(e.Text), time.Now()))
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.refineCancel = cancel
	reply := make(chan string, 1)
	a.localReply = reply
	cfg := a.config.Refinement
	hints := append([]string(nil), a.terms...)
	allTerms := append([]string(nil), a.correctionTerms...)
	packs := a.sessionPacks
	speech := a.speech
	judge := a.config.Jev
	learn := !a.config.LearnOff
	corrections := a.store.Snapshot()
	learningSnap := a.learning.Snapshot()
	targetAppID := a.sessionAppID
	go func() {
		prepared := e.Text
		if corrections.NeedsSegmentation(prepared) {
			prepared = corrections.CorrectSegmented(prepared)
		}
		var evidence refinement.Evidence
		publicNote := ""
		if cfg.Mode != "off" || judge.Enabled {
			var err error
			evidence, err = refinement.PrepareEvidence(ctx, prepared, allTerms, hints, packs)
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, refinement.ErrVocabularyLimit) {
				a.post(func() {
					if ctx.Err() != nil {
						return
					}
					a.setStatus("词库候选过多或文字过长，已保留本地纠正结果。")
					a.effects(a.coordinator.Speech("refinement_done", e.ID, prepared, time.Now()))
				})
				return
			}
			if err != nil {
				publicNote = "公共词库暂不可用，已继续使用个人词库。 "
			}
			if cfg.Mode != "off" && cfg.Mode != "names" {
				evidence.AppStyle = learningSnap.ActiveStyleForApp(targetAppID)
				for _, ex := range learningSnap.RetrieveExemplars(prepared, targetAppID, 3) {
					evidence.Examples = append(evidence.Examples, refinement.EditExample{
						Before: ex.Original,
						After:  ex.Edited,
					})
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		// Jev judges the spans that sound like a term first; refinement
		// then leaves the ones it kept and decides the uncertain.
		text, keep, note := judgeVocabulary(ctx, judge, prepared, evidence)
		note = publicNote + note
		if cfg.Mode == "off" {
			if text != prepared {
				text = corrections.CorrectSegmented(text)
			}
			a.post(func() {
				if ctx.Err() != nil {
					return
				}
				if msg := strings.TrimSpace(note); msg != "" {
					a.setStatus(msg)
				}
				a.effects(a.coordinator.Speech("refinement_done", e.ID, text, time.Now()))
			})
			return
		}
		res := refinement.Refine(ctx, cfg, text, evidence, keychain.Store{}, func(ctx context.Context, prompt string) (string, error) {
			if speech == nil {
				return "", errors.New("speech unavailable")
			}
			if err := speech.Send(map[string]any{"type": "refine", "sessionId": e.ID, "text": prompt}); err != nil {
				return "", err
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case result := <-reply:
				return result, nil
			}
		}, learn, keep...)
		// Native segmentation and correction stay on this worker.
		out := corrections.CorrectSegmented(res.Text)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			// After Commit the ASR original was inserted, without these terms.
			if learn && res.Refined && a.coordinator.Phase == "refining" && a.coordinator.Generation == e.ID {
				a.aiTerms, a.aiTermsID, a.aiTermsOK = res.NewTerms, e.ID, true
			}
			if msg := joinStatus(note, res.Status); msg != "" {
				a.setStatus(msg)
			}
			a.effects(a.coordinator.Speech("refinement_done", e.ID, out, time.Now()))
		})
	}()
}

// longTextStatus says why a long dictation went in without refinement.
var longTextStatus = fmt.Sprintf("文字超过 %d 字，已跳过 AI 润色，直接插入原文。", refinement.MaxRunes)

const (
	micDenied    = "麦克风未授权：请到“权限”页打开麦克风后重试"
	micRequested = "请在系统弹窗中允许伊言使用麦克风，然后再按住热键"
)

// onHotkey records with the Mac microphone while the chord is held:
// SpeechBridge reports it held long enough (down), let go (up), or another
// key pressed meanwhile (abort), which means a shortcut rather than speech.
func (a *application) onHotkey(state string) {
	c := &a.coordinator
	now := time.Now()
	switch state {
	case "down":
		if c.Active || !hotkey.Enabled(a.config.Hotkey) {
			return
		}
		switch st := a.permissions[permission.Microphone]; st {
		case permission.Denied, permission.Restricted:
			a.flashHUD(micDenied)
			return
		case permission.Undetermined:
			// The user asked for the microphone just now: this is the
			// moment for the system's request, not in a running session.
			a.sendSpeech(map[string]any{"type": "request-permission", "text": string(permission.Microphone)})
			a.flashHUD(micRequested)
			return
		}
		a.effects(c.MicStart(now))
	case "up":
		a.effects(c.MicRelease(now))
	case "abort":
		if c.MicHeld() {
			a.effects(c.Cancel("已取消：按住热键时按下了其他键"))
		}
	}
}

// lockHotkey takes the hotkey for this copy of go-voice; tests replace it.
var lockHotkey = func(directory string) (*filelock.Lock, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	return filelock.TryLock(filepath.Join(directory, "hotkey.lock"))
}

// applyHotkey gives SpeechBridge the chord when this copy of go-voice owns
// the hotkey, and turns it off otherwise. While another copy owns it, the
// permission ticker calls this again, so the hotkey moves here once that
// copy quits.
func (a *application) applyHotkey() {
	chord := hotkey.Off
	busy := false
	if hotkey.Enabled(a.config.Hotkey) {
		if a.hotkeyLock == nil {
			lock, err := lockHotkey(a.directory)
			if err == nil {
				a.hotkeyLock = lock
			}
		}
		if a.hotkeyLock != nil {
			chord = a.config.Hotkey
		} else {
			busy = true
		}
	} else {
		a.hotkeyLock.Release()
		a.hotkeyLock = nil
	}
	if a.view.Snapshot.HotkeyBusy != busy {
		a.view.Snapshot.HotkeyBusy = busy
		a.mark(paintView)
	}
	if chord != a.hotkeySent {
		a.hotkeySent = chord
		a.sendSpeech(map[string]any{"type": "hotkey", "text": chord})
	}
}

// setHotkey saves the chord and hands it to SpeechBridge; turning it off
// ends a microphone session.
func (a *application) setHotkey(id string) {
	a.config.Hotkey = hotkey.Normalize(id)
	a.saveSettings()
	a.applyHotkey()
	if !hotkey.Enabled(a.config.Hotkey) && a.coordinator.Mic {
		a.effects(a.coordinator.Cancel("已关闭麦克风热键"))
	}
	if hotkey.Enabled(a.config.Hotkey) {
		a.queryPermissions()
	}
	a.refresh()
}

// applyHistoryShortcut keeps mygo.GlobalShortcut aligned with the configured
// shortcut for opening the History page, pausing it while the user records a
// new combination.
func (a *application) applyHistoryShortcut() {
	want := ""
	if !a.historyShortcutPaused {
		if norm := shortcut.Normalize(a.config.HistoryShortcut); shortcut.Enabled(norm) {
			want = norm
		}
	}
	if want == a.historyShortcutRegistered {
		if want == "" && a.view.Snapshot.HistoryShortcutError != "" {
			a.view.Snapshot.HistoryShortcutError = ""
			a.mark(paintView)
		}
		return
	}
	a.unbindHistoryShortcut()
	errMsg := ""
	if want != "" {
		if err := registerGlobalShortcut(want, func() {
			if a.window != nil {
				a.post(a.onHistoryShortcut)
				return
			}
			a.onHistoryShortcut()
		}); err != nil {
			errMsg = fmt.Sprintf("快捷键 %s 注册失败，可能已被其他应用占用，请更换组合。", shortcut.Label(want))
		} else {
			a.historyShortcutRegistered = want
		}
	}
	if a.view.Snapshot.HistoryShortcutError != errMsg {
		a.view.Snapshot.HistoryShortcutError = errMsg
		a.mark(paintView)
	}
}

func (a *application) onHistoryShortcut() {
	if a.quitting {
		return
	}
	a.showHistory()
}

func (a *application) unbindHistoryShortcut() {
	if a.historyShortcutRegistered != "" {
		unregisterGlobalShortcut(a.historyShortcutRegistered)
		a.historyShortcutRegistered = ""
	}
}

func (a *application) setHistoryShortcut(id string) {
	a.config.HistoryShortcut = shortcut.Normalize(id)
	a.historyShortcutPaused = false
	a.saveSettings()
	a.applyHistoryShortcut()
	a.updateTray()
	a.refresh()
}

func (a *application) setHistoryShortcutRecording(recording bool) {
	if a.historyShortcutPaused == recording {
		return
	}
	a.historyShortcutPaused = recording
	a.applyHistoryShortcut()
	a.flush()
}

// applyASR gives an online engine time to connect, a little longer than its
// own start timeout so that its reason ends the session, and bounds the
// recording by what the engine accepts.
func (a *application) applyASR() {
	a.coordinator.MaxDuration = a.config.ASR.MaxDuration()
	a.coordinator.StartTimeout = 0
	if a.config.ASR.Online() {
		a.coordinator.StartTimeout = asr.StartTimeout + 500*time.Millisecond
	} else if a.config.ASR.IsXASR() {
		a.coordinator.StartTimeout = 10 * time.Second
	}
}

// warmupOnline pre-warms TLS/HTTP2 connections and local dictionary indexes
// while the user is speaking so post-speech processing starts immediately.
func (a *application) warmupOnline() {
	ctx := ctxOrBackground(a.ctx)
	if a.config.Refinement.Mode != "off" || a.config.Jev.Enabled {
		packs := a.sessionPacks
		go refinement.WarmupLocal(packs)
	}
	if a.config.ASR.Online() && !a.config.ASR.Streaming() && a.config.ASR.Validate() == nil {
		c := a.config.ASR
		go asr.Warmup(ctx, c)
	}
	if c := a.config.Refinement; c.Mode != "off" && c.Engine == "remote" && refinement.CheckRemote(c) == nil {
		go refinement.Warmup(ctx, c)
	}
	if c := a.config.Jev; c.Enabled {
		go jev.Warmup(ctx, c)
	}
}

// startOnline recognizes session id online. SpeechBridge only claims the
// session and the target app, so refinement and insertion work as before.
func (a *application) startOnline(id uint32, prewarmFlag string) {
	a.closeOnline()
	beginCmd := map[string]any{"type": "begin", "sessionId": id}
	if prewarmFlag != "" {
		beginCmd["text"] = prewarmFlag
	}
	a.sendSpeech(beginCmd)
	a.onlineID = id
	c := a.config.ASR
	var hotwords []string
	if a.config.OnlineHotwords && c.SupportsHotwords() && len(a.terms) > 0 {
		hotwords = append([]string(nil), a.terms[:min(len(a.terms), asr.MaxHotwords)]...)
	}
	a.online = asr.Start(ctxOrBackground(a.ctx), asr.Options{
		Config:   c,
		Hotwords: hotwords,
		Key: func(ctx context.Context) (string, error) {
			return (keychain.Store{}).Get(ctx, asr.KeyAccount(c))
		},
		OnEvent: func(e asr.Event) { a.post(func() { a.onOnline(id, e) }) },
	})
}

func (a *application) closeOnline() {
	if a.online != nil {
		a.online.Close()
		a.online = nil
	}
}

// onOnline hands an online event of session id to the coordinator as
// SpeechBridge's would be; a failure ends the session with its reason.
func (a *application) onOnline(id uint32, e asr.Event) {
	if a.online == nil || a.onlineID != id {
		return
	}
	switch e.Type {
	case "error":
		a.closeOnline()
		if a.coordinator.Active && a.coordinator.Generation == id {
			a.effects(a.coordinator.Cancel(asr.Message(e.Err)))
		}
		return
	case "final":
		a.closeOnline()
		e.Text = a.store.Correct(e.Text)
	case "partial":
		e.Text = a.store.Correct(e.Text)
	}
	a.effects(a.coordinator.Speech(e.Type, id, e.Text, time.Now()))
}

func (a *application) setASRFeedback(c asr.Config, msg string, ok bool) {
	s := &a.view.Snapshot
	s.ASRFeedback, s.ASRFeedbackOK, s.ASRFeedbackFor = msg, ok, c
	a.mark(paintView)
}

// configureASR saves the recognition engine, and a typed key to the
// keychain; for an online engine without one, it checks a key is saved.
func (a *application) configureASR(c asr.Config, key string) {
	c = asr.Normalize(c)
	if c.Online() {
		if err := c.Validate(); err != nil {
			a.setASRFeedback(c, asr.Message(err), false)
			a.refresh()
			return
		}
	}
	a.config.ASR = c
	a.applyASR()
	if a.writeSettings() != nil {
		a.setASRFeedback(c, "保存设置失败：无法写入 ~/Library/Application Support/MyGo-GoVoice/。", false)
		a.refresh()
		return
	}
	if !c.Online() {
		if c.IsXASR() {
			if a.xasrDownloader != nil {
				a.xasrDownloadSnap = a.xasrDownloader.Snapshot()
			}
			tier := xasr.NormalizeTier(c.Model)
			if a.xasrDownloadSnap.Tiers[tier].Installed {
				if a.xasrEngine != nil {
					a.xasrEngine.PreloadAsync(tier)
				}
				msg, ok := asrSettingsMessage(c, false, nil)
				a.setASRFeedback(c, msg, ok)
			} else {
				a.setASRFeedback(c, "已切换为 "+asr.ChoiceOf(c).Label+"，请点击“下载模型”完成首次准备。", true)
			}
		} else {
			if a.xasrEngine != nil {
				a.xasrEngine.Unload("")
			}
			if a.speech != nil && c.UsesAppleSpeech() {
				a.sendSpeech(map[string]any{"type": "warmup"})
			}
			msg, ok := asrSettingsMessage(c, false, nil)
			a.setASRFeedback(c, msg, ok)
		}
		a.refresh()
		return
	}
	if a.xasrEngine != nil {
		a.xasrEngine.Unload("")
	}
	go func() {
		ctx := ctxOrBackground(a.ctx)
		var err error
		if key != "" {
			err = (keychain.Store{}).Set(ctx, asr.KeyAccount(c), key)
		} else {
			_, err = (keychain.Store{}).Get(ctx, asr.KeyAccount(c))
		}
		a.post(func() {
			// A failed write tells nothing about a key saved before.
			if key == "" || err == nil {
				a.noteKey(asr.KeyAccount(c), err == nil)
			}
			msg, ok := asrSettingsMessage(c, key != "", err)
			a.setASRFeedback(c, msg, ok)
		})
	}()
}

// checkKey looks up whether the keychain holds a key for account, without
// reading it, so that a page can say a key is saved instead of showing an
// empty field as if it had to be typed again.
func (a *application) checkKey(account string) {
	go func() {
		saved, err := (keychain.Store{}).Has(ctxOrBackground(a.ctx), account)
		a.post(func() {
			if err == nil {
				a.noteKey(account, saved)
			}
		})
	}()
}

// noteKey records whether account holds a key, for the pages to show.
func (a *application) noteKey(account string, saved bool) {
	s := &a.view.Snapshot
	if s.SavedKeys == nil {
		s.SavedKeys = map[string]bool{}
	}
	s.SavedKeys[account] = saved
	a.mark(paintView)
}

// asrSettingsMessage tells how saving the engine c ended: with a typed key
// stored or not, or for an online engine whether a key is saved (keyErr).
func asrSettingsMessage(c asr.Config, typedKey bool, keyErr error) (string, bool) {
	next := "设置已保存，识别引擎：" + asr.ChoiceOf(c).Label + "。"
	switch {
	case typedKey && keyErr != nil:
		return "设置已保存，但 API key 存入钥匙串失败，请重试。", false
	case typedKey:
		return next + "API key 已存入钥匙串。", true
	case c.Online() && keyErr != nil:
		return "设置已保存，但还没有" + c.Provider() + " 的 API key：请填写后再次保存。", false
	}
	return next, true
}

// testASR checks the engine c with the typed key, else the saved one.
func (a *application) testASR(c asr.Config, key string) {
	if a.view.Snapshot.ASRTesting {
		return
	}
	c = asr.Normalize(c)
	if err := c.Validate(); err != nil {
		a.setASRFeedback(c, asr.Message(err), false)
		a.refresh()
		return
	}
	a.view.Snapshot.ASRTesting, a.view.Snapshot.ASRFeedback = true, ""
	a.refresh()
	go func() {
		ctx := ctxOrBackground(a.ctx)
		var err error
		if key == "" {
			if key, err = (keychain.Store{}).Get(ctx, asr.KeyAccount(c)); err != nil {
				err = asr.ErrKey
			}
		}
		var res asr.TestResult
		if err == nil {
			res, err = asr.Test(ctx, c, key)
		}
		a.post(func() {
			a.view.Snapshot.ASRTesting = false
			msg, ok := asrTestMessage(c, res, err)
			a.setASRFeedback(c, msg, ok)
		})
	}()
}

func asrTestMessage(c asr.Config, res asr.TestResult, err error) (string, bool) {
	if err != nil {
		return asr.Message(err), false
	}
	return fmt.Sprintf("连接成功（%.1f 秒），可以使用%s。测试只发送了半秒静音。", res.Elapsed.Seconds(), asr.ChoiceOf(c).Label), true
}

func (a *application) deleteASRKey() {
	c := asr.Normalize(a.view.ASR)
	if err := c.Validate(); err != nil {
		a.setASRFeedback(c, asr.Message(err), false)
		a.refresh()
		return
	}
	go func() {
		err := (keychain.Store{}).Delete(ctxOrBackground(a.ctx), asr.KeyAccount(c))
		a.post(func() {
			if err != nil {
				a.setASRFeedback(c, "删除失败：无法访问钥匙串。", false)
			} else {
				a.noteKey(asr.KeyAccount(c), false)
				a.setASRFeedback(c, "已从钥匙串删除"+c.Provider()+" 的 API key。", true)
			}
		})
	}()
}

// judgeVocabulary runs the Jev check when on: the text with the likely
// terms in place, the heard words to keep, and a note when it was skipped.
func judgeVocabulary(ctx context.Context, c jev.Config, text string, evidence refinement.Evidence) (string, []string, string) {
	if !c.Enabled {
		return text, nil, ""
	}
	res, err := checkVocabulary(ctx, c, text, evidence)
	if err != nil {
		note := ""
		if ctx.Err() == nil {
			note = "Jev 词库判断已跳过：" + jev.Message(err) + " "
		}
		return text, nil, note
	}
	return res.Text, res.Keep, ""
}

// checkVocabulary has Jev at the endpoint of c judge the spans of text that
// sound like a vocabulary term, within jev.Timeout; on failure text goes on
// unchanged.
var checkVocabulary = func(ctx context.Context, c jev.Config, text string, evidence refinement.Evidence) (jev.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, jev.Timeout)
	defer cancel()
	if len(evidence.Spans(text)) == 0 {
		return jev.Result{Text: text}, nil
	}
	key, err := (keychain.Store{}).Get(ctx, jev.KeyAccount(c))
	if err != nil || key == "" {
		return jev.Result{Text: text}, jev.ErrKey
	}
	return jev.CheckEvidence(ctx, c, text, evidence, key)
}

func (a *application) setJevFeedback(c jev.Config, msg string, ok bool) {
	s := &a.view.Snapshot
	s.JevFeedback, s.JevFeedbackOK, s.JevFeedbackFor = msg, ok, c
	a.mark(paintView)
}

// configureJev saves the vocabulary check, and a typed key to the keychain
// under its endpoint; turned on without one, it checks a key is saved. An
// invalid endpoint is not saved.
func (a *application) configureJev(c jev.Config, key string) {
	c = jev.Normalize(c)
	if _, err := c.URL(); err != nil {
		a.setJevFeedback(c, "未保存："+jev.Message(err), false)
		a.refresh()
		return
	}
	a.config.Jev = c
	if a.writeSettings() != nil {
		a.setJevFeedback(c, "保存设置失败：无法写入 ~/Library/Application Support/MyGo-GoVoice/。", false)
		a.refresh()
		return
	}
	if key == "" && !c.Enabled {
		msg, ok := jevSettingsMessage(c, false, nil)
		a.setJevFeedback(c, msg, ok)
		a.refresh()
		return
	}
	go func() {
		ctx := ctxOrBackground(a.ctx)
		var err error
		if key != "" {
			err = (keychain.Store{}).Set(ctx, jev.KeyAccount(c), key)
		} else {
			_, err = (keychain.Store{}).Get(ctx, jev.KeyAccount(c))
		}
		a.post(func() {
			if key == "" || err == nil {
				a.noteKey(jev.KeyAccount(c), err == nil)
			}
			msg, ok := jevSettingsMessage(c, key != "", err)
			a.setJevFeedback(c, msg, ok)
		})
	}()
}

// jevSettingsMessage tells how saving c ended: with a typed key stored or
// not, or when turned on whether a key is saved (keyErr).
func jevSettingsMessage(c jev.Config, typedKey bool, keyErr error) (string, bool) {
	next := "设置已保存，Jev 词库判断已关闭。"
	if c.Enabled {
		next = "设置已保存，Jev 词库判断已开启（" + c.Host() + "，" + jev.Normalize(c).Model + "）。"
	}
	switch {
	case typedKey && keyErr != nil:
		return "设置已保存，但 API key 存入钥匙串失败，请重试。", false
	case typedKey:
		return next + "API key 已存入钥匙串。", true
	case c.Enabled && keyErr != nil:
		return "设置已保存，但还没有 " + c.Host() + " 的 API key：请填写后再次保存。", false
	}
	return next, true
}

// testJev judges the fixed sample at the endpoint and model of c, with the
// typed key, else the one saved for that endpoint.
func (a *application) testJev(c jev.Config, key string) {
	if a.view.Snapshot.JevTesting {
		return
	}
	draft := c
	c = jev.Normalize(c)
	a.view.Snapshot.JevTesting, a.view.Snapshot.JevFeedback = true, ""
	a.refresh()
	go func() {
		ctx := ctxOrBackground(a.ctx)
		var err error
		if _, err = c.URL(); err == nil && key == "" {
			if key, err = (keychain.Store{}).Get(ctx, jev.KeyAccount(c)); err != nil {
				err = jev.ErrKey
			}
		}
		var res jev.TestResult
		if err == nil {
			res, err = jev.Test(ctx, c, key)
		}
		a.post(func() {
			a.view.Snapshot.JevTesting = false
			msg, ok := jevTestMessage(res, err)
			a.setJevFeedback(draft, msg, ok)
		})
	}()
}

// jevTestMessage shows how Jev judged each span of the sample and what
// the thresholds make of it.
func jevTestMessage(res jev.TestResult, err error) (string, bool) {
	if err != nil {
		return jev.Message(err), false
	}
	text := []rune(jev.TestText)
	var parts []string
	for _, d := range res.Decisions {
		verdict := "交给 AI 润色判断"
		switch {
		case d.P >= jev.Replace:
			verdict = "替换为“" + d.Term + "”"
		case d.OriginalP >= jev.Replace:
			verdict = "保留原文"
		}
		from, to := max(0, d.Start-2), min(len(text), d.End+2)
		parts = append(parts, fmt.Sprintf("“%s”%.0f%%，%s", string(text[from:to]), d.P*100, verdict))
	}
	return fmt.Sprintf("连接成功（%.1f 秒）。示例句的判断：%s。测试只发送固定示例句。", res.Elapsed.Seconds(), strings.Join(parts, "；")), true
}

// deleteJevKey removes the key saved for the endpoint the tab shows.
func (a *application) deleteJevKey() {
	draft := a.view.Jev
	c := jev.Normalize(draft)
	go func() {
		err := (keychain.Store{}).Delete(ctxOrBackground(a.ctx), jev.KeyAccount(c))
		a.post(func() {
			if err != nil {
				a.setJevFeedback(draft, "删除失败：无法访问钥匙串。", false)
			} else {
				a.noteKey(jev.KeyAccount(c), false)
				a.setJevFeedback(draft, "已从钥匙串删除 "+c.Host()+" 的 API key。", true)
			}
		})
	}()
}
