package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/learning"
)

// appStyles renders the per-application writing style preferences tab under
// Vocabulary, letting users inspect, toggle, edit, add, or remove style rules
// synthesized from their post-insertion edits.
func (v *View) appStyles(c *ui.Context) {
	pal := palOf(c)
	s := v.Snapshot

	group(c, "app-style-editor", "添加应用专属文风", func() {
		if s.CurrentAppID != "" && v.styleAppID != s.CurrentAppID {
			label := "填入当前应用"
			if s.CurrentAppName != "" {
				label = "填入「" + s.CurrentAppName + "」"
			}
			if smallPill(c, "fill-current-app", label, pillGhost, nil, false) {
				v.styleAppID = s.CurrentAppID
				v.styleAppName = s.CurrentAppName
			}
		}
	}, func() {
		row(c, "style-app-meta", func() {
			ui.TextInput(c.Key("style-app-name"), &v.styleAppName).Placeholder("应用名称（如 Cursor、微信）").Basis(180).Shrink(0).Label("应用名称")
			ui.TextInput(c.Key("style-app-id"), &v.styleAppID).Placeholder("Bundle ID（如 com.tencent.xinWeChat）").Grow(1).Label("应用 Bundle ID")
		})
		row(c, "style-app-rule", func() {
			inRule := ui.TextInput(c.Key("style-rule-input"), &v.styleRule).Placeholder("文风偏好（如：中英文之间不加空格，单句结尾省略句号）").Grow(1).Label("应用文风偏好")
			empty := strings.TrimSpace(v.styleAppID) == "" || strings.TrimSpace(v.styleRule) == ""
			if (smallPill(c, "save-app-style", "保存", pillPrimary, iconPlus, empty) || inRule.Submitted()) && !empty {
				if v.Actions.PutAppProfile != nil {
					v.Actions.PutAppProfile(learning.AppProfile{
						AppID:       v.styleAppID,
						AppName:     v.styleAppName,
						Style:       v.styleRule,
						AutoLearned: false,
						Enabled:     true,
					})
				}
				v.styleAppID, v.styleAppName, v.styleRule = "", "", ""
			}
		})
	})

	group(c, "app-styles-list", fmt.Sprintf("应用文风偏好 · %d", len(s.AppProfiles)), nil, func() {
		if len(s.AppProfiles) == 0 {
			row(c, "no-app-styles", func() {
				ui.Text(c, "暂无规则：在不同应用中修改几次标点、空格或句式后会自动归纳，也可在上方手动指定。").FontSize(13).TextColor(pal.muted)
			})
		}
		for _, p := range s.AppProfiles {
			editingThis := v.editingStyleApp != "" && v.editingStyleApp == p.AppID
			el := row(c, "app-style-"+p.AppID, func() {
				if editingThis {
					ui.TextInput(c.Key("edit-style-name"), &v.editStyleAppName).Placeholder("应用名称").Basis(150).Shrink(0).Label("编辑应用名称")
					inRule := ui.TextInput(c.Key("edit-style-rule"), &v.editStyleText).Placeholder("文风偏好规则").Grow(1).Label("编辑文风偏好").AutoFocus()
					if smallPill(c, "cancel-style-edit", "取消", pillGhost, nil, false) || inRule.Shortcut(0, ui.KeyEscape) {
						v.editingStyleApp, v.editStyleAppName, v.editStyleText = "", "", ""
					}
					empty := strings.TrimSpace(v.editStyleText) == ""
					if (smallPill(c, "update-style-edit", "更新", pillPrimary, iconCheck, empty) || inRule.Submitted()) && !empty {
						if v.Actions.PutAppProfile != nil {
							v.Actions.PutAppProfile(learning.AppProfile{
								AppID:       p.AppID,
								AppName:     v.editStyleAppName,
								Style:       v.editStyleText,
								AutoLearned: false,
								Enabled:     p.Enabled,
							})
						}
						v.editingStyleApp, v.editStyleAppName, v.editStyleText = "", "", ""
					}
					return
				}
				pastelBadge(c, iconSparkle, pal.badgeMint, pal.badgeMintFg)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						title := p.AppName
						if title == "" {
							title = p.AppID
						}
						ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine()
						if p.AppName != "" && p.AppName != p.AppID {
							ui.Text(c, p.AppID).FontSize(11.5).TextColor(pal.faint).SingleLine()
						}
						if p.AutoLearned {
							ui.Badge(c, "自动归纳").Background(pal.greenSoft).TextColor(pal.green)
						}
					})
					ui.Text(c, p.Style).FontSize(12.5).TextColor(pal.subtle)
				})
				enabled := p.Enabled
				if ui.Switch(c.Key("toggle-style-"+p.AppID), &enabled).Label("启用 " + p.AppName + " 文风").Changed() {
					if v.Actions.ToggleAppProfile != nil {
						v.Actions.ToggleAppProfile(p.AppID, enabled)
					}
				}
				if smallPill(c, "edit-style", "编辑", pillGhost, nil, false) {
					v.editingStyleApp = p.AppID
					v.editStyleAppName = p.AppName
					v.editStyleText = p.Style
				}
				if smallPill(c, "delete-style", "删除", pillDanger, nil, false) {
					if v.editingStyleApp == p.AppID {
						v.editingStyleApp, v.editStyleAppName, v.editStyleText = "", "", ""
					}
					if v.Actions.DeleteAppProfile != nil {
						v.Actions.DeleteAppProfile(p.AppID)
					}
				}
			})
			if editingThis {
				el.Background(pal.well)
			}
		}
	})
}
