package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/hotkey"
	"github.com/vfasky/my-ai-audio/gui/internal/permission"
	"github.com/vfasky/my-ai-audio/gui/internal/shortcut"
)

var appearanceChoices = []struct {
	id, label string
}{
	{AppearanceSystem, "跟随系统"},
	{AppearanceLight, "浅色"},
	{AppearanceDark, "深色"},
}

var appearanceLabels = []string{"跟随系统", "浅色", "深色"}

func appearanceIndex(mode string) int {
	for i, ch := range appearanceChoices {
		if ch.id == mode {
			return i
		}
	}
	return 0
}

// general holds everyday preferences that take effect immediately: Mac
// microphone hotkey fallback, login launch, and interface appearance.
func (v *View) general(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot
	v.hotkey(c)
	v.historyShortcut(c)
	group(c, "startup-appearance", "启动与外观", nil, func() {
		row(c, "open-at-login", func() {
			pastelBadge(c, iconPower, pal.badgeMint, pal.badgeMintFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "登录时打开").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "开机自动静默驻留菜单栏，随时开口就说").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			on := s.OpenAtLogin
			if ui.Switch(c, &on).Label("登录时打开伊言").Changed() {
				v.Actions.SetOpenAtLogin(on)
			}
		})
		row(c, "appearance-mode", func() {
			pastelBadge(c, iconSun, pal.badgeYellow, pal.badgeYellowFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "外观").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "浅色通透磨砂与深色曜石风格即时切换").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			i := appearanceIndex(NormalizeAppearance(s.Appearance))
			if segmented(c, "appearance-seg", &i, appearanceLabels) && v.Actions.SetAppearance != nil {
				v.Actions.SetAppearance(appearanceChoices[i].id)
			}
		})
	})
	if s.LoginApproval {
		ui.Row(c.Key("login-approval")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconWarn).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, "需在“系统设置 › 通用 › 登录项”中允许伊言。").FontSize(13).TextColor(pal.warnText).Grow(1)
			if smallPill(c, "login-items", "打开登录项", pillPrimary, iconArrow, false) {
				v.Actions.OpenLoginItems()
			}
		})
	} else if s.LoginFeedback != "" {
		feedback(c, s.LoginFeedback, s.LoginFeedbackOK)
	}
}

// customSegment is the segment that opens the modifier picker.
var customSegment = len(hotkey.Choices)

// hotkey chooses the chord held to record with the Mac microphone: a preset,
// a custom combination of modifiers, or off.
func (v *View) hotkey(c *ui.Context) {
	s := v.Snapshot
	current := hotkey.Normalize(s.Hotkey)
	labels := make([]string, 0, len(hotkey.Choices)+2)
	for _, ch := range hotkey.Choices {
		labels = append(labels, ch.Label)
	}
	labels = append(labels, "自定义", "关闭")
	i := len(labels) - 1
	if hotkey.IsCustom(current) && !v.hotkeyCustom {
		// A custom chord saved earlier: open the picker on it.
		v.hotkeyCustom = true
		v.hotkeyDraft, _ = hotkey.Parse(current)
	}
	switch {
	case current == hotkey.Off:
	case hotkey.IsCustom(current) || v.hotkeyCustom:
		i = customSegment
	default:
		for j, ch := range hotkey.Choices {
			if ch.ID == current {
				i = j
			}
		}
	}
	custom := i == customSegment
	if !custom {
		v.hotkeyCustom = false
	}
	pal := palOf(c)
	group(c, "hotkey", "Mac 麦克风兜底热键", nil, func() {
		row(c, "hotkey-chord", func() {
			pastelBadge(c, iconMic, pal.badgePeach, pal.badgePeachFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "按住说话").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "未佩戴工牌时，按住热键直接用电脑麦克风听写").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			if segmented(c, "hotkey-seg", &i, labels) {
				v.chooseHotkey(i, current)
			}
		})
		if custom {
			row(c, "hotkey-mods", func() {
				label(c, "组合键")
				draft := v.hotkeyDraft
				for _, k := range hotkey.Keys {
					if modChip(c, "hotkey-mod-"+k.Name, k.Symbol, draft&k.Mod != 0) {
						v.toggleHotkeyMod(k.Mod)
					}
				}
			})
		}
	})
	if custom && v.hotkeyDraft.Count() < hotkey.MinKeys {
		notice(c, "hotkey-min", "至少选择两个修饰键，才不会和平时的打字冲突。", true)
	}
	if !hotkey.Enabled(current) {
		return
	}
	if s.HotkeyBusy {
		ui.Row(c.Key("hotkey-busy")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconWarn).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, "另一个伊言正在使用热键，退出后自动接管。").
				FontSize(13).TextColor(pal.warnText).Grow(1)
		})
	}
	switch st := s.Permissions[permission.Microphone]; st {
	case permission.Granted:
	case permission.Denied, permission.Restricted:
		ui.Row(c.Key("mic-denied")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconWarn).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, "麦克风未授权").FontSize(13).TextColor(pal.warnText).Grow(1)
			if smallPill(c, "mic-settings", "打开系统设置", pillPrimary, iconArrow, false) {
				v.Actions.OpenSettings(permission.Microphone)
			}
		})
	default:
		ui.Row(c.Key("mic-request")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
			Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
			ui.Icon(c, iconShield).Size(16, 16).TextColor(pal.orange)
			ui.Text(c, "需要麦克风权限").FontSize(13).TextColor(pal.warnText).Grow(1)
			if smallPill(c, "mic-request", "授权麦克风", pillPrimary, nil, false) {
				v.Actions.RequestPermission(permission.Microphone)
			}
		})
	}
}

// chooseHotkey applies the segment i of the chord control. Custom starts from
// the chord in use, so that opening it never changes the shortcut by itself.
func (v *View) chooseHotkey(i int, current string) {
	switch {
	case i < len(hotkey.Choices):
		v.hotkeyCustom = false
		v.Actions.SetHotkey(hotkey.Choices[i].ID)
	case i == customSegment:
		v.hotkeyCustom = true
		m, ok := hotkey.Parse(current)
		if !ok {
			m, _ = hotkey.Parse(hotkey.Default)
		}
		v.hotkeyDraft = m
		v.Actions.SetHotkey(hotkey.ID(m))
	default:
		v.hotkeyCustom = false
		v.Actions.SetHotkey(hotkey.Off)
	}
}

// toggleHotkeyMod flips one modifier of the custom chord; the chord is saved
// once it has enough modifiers, and the previous one stays active until then.
func (v *View) toggleHotkeyMod(m hotkey.Mods) {
	v.hotkeyDraft ^= m
	if id := hotkey.ID(v.hotkeyDraft); id != "" {
		v.Actions.SetHotkey(id)
	}
}

// modChip is a toggle for one modifier key.
func modChip(c *ui.Context, key, symbol string, on bool) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Height(28).Width(40).Radius(14).Shrink(0).Justify(ui.Center).Label(symbol)
	switch {
	case on:
		b.Background(pal.chipOnBg).TextColor(pal.chipOnFg)
	case b.Hovered():
		b.Background(pal.pillHover).Border(1, pal.pillBorder).TextColor(pal.text)
	default:
		b.Background(pal.pill).Border(1, pal.pillBorder).TextColor(pal.muted)
	}
	b.Children(func() { ui.Text(c, symbol).FontSize(14).FontWeight(500).SingleLine() })
	return b.Clicked()
}

// historyCustomSegment is the segment that opens the custom shortcut recorder.
var historyCustomSegment = len(shortcut.Choices)

// historyShortcut chooses the global keyboard shortcut that opens the History
// page from any app: a preset, a recorded custom shortcut, or off.
func (v *View) historyShortcut(c *ui.Context) {
	s := v.Snapshot
	current := shortcut.Normalize(s.HistoryShortcut)
	labels := make([]string, 0, len(shortcut.Choices)+2)
	accessLabels := make([]string, 0, len(shortcut.Choices)+2)
	for _, ch := range shortcut.Choices {
		labels = append(labels, ch.Label)
		accessLabels = append(accessLabels, ch.Label)
	}
	labels = append(labels, "自定义", "关闭")
	accessLabels = append(accessLabels, "自定义打开记录快捷键", "关闭打开记录快捷键")

	if shortcut.IsCustom(current) && !v.historyShortcutCustom {
		v.historyShortcutCustom = true
	}
	i := len(labels) - 1
	switch {
	case v.historyShortcutCustom || shortcut.IsCustom(current):
		i = historyCustomSegment
	case current == shortcut.Off:
	default:
		for j, ch := range shortcut.Choices {
			if ch.ID == current {
				i = j
			}
		}
	}
	custom := i == historyCustomSegment
	if !custom {
		v.historyShortcutCustom = false
		v.setHistoryShortcutRecording(false)
		v.historyShortcutInvalid = ""
	}

	pal := palOf(c)
	group(c, "history-shortcut", "快捷打开", nil, func() {
		row(c, "history-shortcut-row", func() {
			pastelBadge(c, iconBarChart, pal.badgeBlue, pal.badgeBlueFg)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "快速打开记录").FontSize(14).FontWeight(550).SingleLine()
				ui.Text(c, "在任意应用中按下快捷键，立即打开记录页").FontSize(12).TextColor(pal.muted).SingleLine()
			})
			if segmentedLabeled(c, "history-shortcut-seg", &i, labels, accessLabels) {
				v.chooseHistoryShortcut(i, current)
			}
		})
		if custom {
			row(c, "history-shortcut-custom", func() {
				label(c, "快捷键")
				if v.historyShortcutRecording {
					capture := ui.Row(c.Key("history-shortcut-capture")).Height(32).PaddingX(14).Radius(16).
						Background(pal.blueSoft).Border(1.5, pal.blue).Center().Focusable().AutoFocus().
						Label("录入打开记录快捷键").
						HandleInput(func(ev ui.InputEvent) bool {
							if ev.Kind == ui.InputText {
								return true
							}
							if ev.Kind != ui.InputKeyDown || ev.Repeat {
								return false
							}
							if ev.Key == ui.KeyEscape || ev.PhysicalKey == ui.KeyEscape {
								v.cancelHistoryShortcutRecording(current)
								return true
							}
							k := ev.Key
							if k == ui.KeyUnknown {
								k = ev.PhysicalKey
							}
							if k == ui.KeyUnknown {
								return true
							}
							id, ok := shortcut.FromUI(ev.Mods, k)
							if !ok {
								v.historyShortcutInvalid = "请搭配 ⌘、⌃ 或 ⌥ 修饰键，并避免系统保留快捷键。"
								return true
							}
							v.historyShortcutInvalid = ""
							v.historyShortcutCustom = !shortcut.IsPreset(id)
							v.setHistoryShortcutRecording(false)
							if v.Actions.SetHistoryShortcut != nil {
								v.Actions.SetHistoryShortcut(id)
							}
							return true
						})
					capture.Children(func() {
						ui.Text(c, "请按下新的快捷键…（按 Esc 取消）").FontSize(12.5).FontWeight(550).TextColor(pal.blue).SingleLine()
					})
					ui.Box(c).Grow(1)
					if smallPill(c, "history-shortcut-cancel", "取消", pillGhost, nil, false) {
						v.cancelHistoryShortcutRecording(current)
					}
				} else {
					keyLabel := shortcut.Label(current)
					chip := ui.ButtonBase(c.Key("history-shortcut-current")).Height(30).PaddingX(14).Radius(15).
						Shrink(0).Center().Label("当前快捷键 " + keyLabel)
					chip.Background(pick(chip.Hovered(), pal.pillHover, pal.pill)).Border(1, pal.pillBorder).TextColor(pal.text)
					chip.Children(func() {
						ui.Text(c, keyLabel).FontSize(12.5).FontWeight(600).SingleLine()
					})
					ui.Box(c).Grow(1)
					if chip.Clicked() || smallPill(c, "history-shortcut-record", "重新录制", pillSecondary, nil, false) {
						v.historyShortcutInvalid = ""
						v.setHistoryShortcutRecording(true)
					}
				}
			})
		}
	})
	if v.historyShortcutInvalid != "" {
		notice(c, "history-shortcut-invalid", v.historyShortcutInvalid, true)
	} else if shortcut.Enabled(current) && s.HistoryShortcutError != "" {
		notice(c, "history-shortcut-error", s.HistoryShortcutError, true)
	}
}

func (v *View) setHistoryShortcutRecording(recording bool) {
	if v.historyShortcutRecording == recording {
		return
	}
	v.historyShortcutRecording = recording
	if v.Actions.SetHistoryShortcutRecording != nil {
		v.Actions.SetHistoryShortcutRecording(recording)
	}
}

func (v *View) cancelHistoryShortcutRecording(current string) {
	v.setHistoryShortcutRecording(false)
	v.historyShortcutInvalid = ""
	if current == shortcut.Off {
		v.historyShortcutCustom = false
	}
}

func (v *View) chooseHistoryShortcut(i int, current string) {
	v.historyShortcutInvalid = ""
	switch {
	case i < len(shortcut.Choices):
		v.historyShortcutCustom = false
		v.setHistoryShortcutRecording(false)
		if v.Actions.SetHistoryShortcut != nil {
			v.Actions.SetHistoryShortcut(shortcut.Choices[i].ID)
		}
	case i == historyCustomSegment:
		v.historyShortcutCustom = true
		v.setHistoryShortcutRecording(true)
	default:
		v.historyShortcutCustom = false
		v.setHistoryShortcutRecording(false)
		if v.Actions.SetHistoryShortcut != nil {
			v.Actions.SetHistoryShortcut(shortcut.Off)
		}
	}
}
