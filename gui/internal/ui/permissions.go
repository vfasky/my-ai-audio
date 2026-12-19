package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/permission"
)

var permissionIcons = map[permission.Name]*ui.SVG{
	permission.Bluetooth:     iconBolt,
	permission.Speech:        iconWave,
	permission.Accessibility: iconCursor,
	permission.Automation:    iconSparkle,
	permission.Microphone:    iconMic,
}

func permissionTone(pal *palette, s permission.State) (fg, bg ui.Color) {
	switch s {
	case permission.Granted:
		return pal.green, pal.greenSoft
	case permission.Denied, permission.Restricted:
		return pal.dangerText, pal.redSoft
	}
	return pal.orange, pal.orangeSoft
}

// permissionBanner sends the user to the onboarding before a session can fail.
func (v *View) permissionBanner(c *ui.Context, missing []permission.Name) {
	pal := palOf(c)
	names := make([]string, len(missing))
	for i, n := range missing {
		names[i] = permission.Title(n)
	}
	ui.Row(c.Key("permission-banner")).Padding(12, 14, 12, 16).Gap(12).Radius(18).
		Background(pal.orangeSoft).Border(1, pal.peachBorder).Children(func() {
		ui.Icon(c, iconShield).Size(16, 16).TextColor(pal.orange)
		ui.Text(c, "还需授权："+strings.Join(names, "、")).FontSize(13).TextColor(pal.warnText).Grow(1)
		if smallPill(c, "goto-permissions", "前往授权", pillPrimary, nil, false) {
			v.Page = PermissionsPage
		}
	})
}

func (v *View) permissions(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot.Permissions
	needSpeech := v.Snapshot.ASR.UsesAppleSpeech()
	missing := s.MissingFor(needSpeech)
	required := 0
	for _, n := range permission.Names {
		if permission.RequiredFor(n, needSpeech) {
			required++
		}
	}
	done := len(missing) == 0
	ui.Column(c).Background(pal.card).Radius(28).Border(1, pal.cardBorder).
		Shadow(0, 12, 32, 0, pal.cardShadow).Padding(22, 24).Gap(16).Children(func() {
		ui.Row(c).Gap(16).Children(func() {
			ui.Box(c).Size(50, 50).Radius(16).Background(pick(done, pal.badgeMint, pal.badgePeach)).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconShield).Size(22, 22).TextColor(pick(done, pal.badgeMintFg, pal.badgePeachFg))
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				headline := fmt.Sprintf("必需权限已就绪 %d / %d", required-len(missing), required)
				sub := "完成剩余授权后即可随时开口听写，无需反复设置。"
				if done {
					headline = fmt.Sprintf("全部就绪 · %d / %d", required, required)
					sub = "蓝牙、语音识别与自动粘贴均已打通，直接开口说话即可。"
				}
				ui.Text(c, headline).FontSize(17.5).FontWeight(600).FontFeatures("tnum")
				ui.Text(c, sub).FontSize(12.5).TextColor(pal.muted)
			})
			if v.Page == PermissionsPage && done {
				if pill(c, "onboarding-done", "开始使用", pillPrimary, nil, iconArrow, false) {
					v.Page = VoicePage
				}
			}
		})
		ui.Progress(c, float64(required-len(missing))/float64(required)).Label("必需权限进度")
	})
	group(c, "required", "必需权限", nil, func() {
		for _, n := range permission.Names {
			if permission.RequiredFor(n, needSpeech) {
				v.permissionRow(c, n, s[n])
			}
		}
	})
	group(c, "optional", "可选增强", nil, func() {
		for _, n := range permission.Names {
			if !permission.RequiredFor(n, needSpeech) {
				v.permissionRow(c, n, s[n])
			}
		}
	})
}

func permissionBadgeColors(pal *palette, n permission.Name) (bg, fg ui.Color) {
	switch n {
	case permission.Bluetooth:
		return pal.badgeBlue, pal.badgeBlueFg
	case permission.Speech:
		return pal.badgePeach, pal.badgePeachFg
	case permission.Accessibility:
		return pal.badgeYellow, pal.badgeYellowFg
	case permission.Automation:
		return pal.badgePink, pal.badgePinkFg
	default:
		return pal.badgeMint, pal.badgeMintFg
	}
}

func (v *View) permissionRow(c *ui.Context, n permission.Name, st permission.State) {
	pal := palOf(c)
	row(c, string(n), func() {
		bgIcon, fgIcon := permissionBadgeColors(pal, n)
		pastelBadge(c, permissionIcons[n], bgIcon, fgIcon)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, permission.Title(n)).FontSize(14).FontWeight(550).SingleLine()
			purpose := permission.Purpose(n)
			if n == permission.Speech && !v.Snapshot.ASR.UsesAppleSpeech() {
				purpose = "可选。仅在使用 Apple 本地（SpeechAnalyzer）识别时需要；当前所选识别引擎不依赖此权限。"
			}
			ui.Text(c, purpose).FontSize(12).TextColor(pal.muted).LineHeight(1.4)
			if n == permission.Accessibility && st != permission.Granted {
				// macOS keeps the old grant after a re-signed build but refuses it.
				ui.Text(c, "已打开仍显示未授权：在列表中移除伊言后重新授权。").
					FontSize(11.5).TextColor(pal.warnIcon).LineHeight(1.4)
			}
		})
		fg, bg := permissionTone(pal, st)
		ui.Badge(c, permission.Label(st)).Background(bg).TextColor(fg)
		if st == permission.Granted {
			return
		}
		// Bluetooth asks when the helper starts; once answered, only System
		// Settings can change any grant.
		if n != permission.Bluetooth && permission.Prompts(st) {
			if smallPill(c, "request", "授权", pillPrimary, nil, false) {
				v.Actions.RequestPermission(n)
			}
			return
		}
		if smallPill(c, "settings", "打开系统设置", pillSecondary, iconArrow, false) {
			v.Actions.OpenSettings(n)
		}
	})
}
