package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
)

// wordlists renders the built-in public dictionary packs. Toggles apply and
// persist immediately without requiring a separate Save button.
func (v *View) wordlists(c *ui.Context) {
	pal := palOf(c)
	group(c, "public-wordlists", "内置行业词包", func() {
		ui.Text(c, "开箱默认启用，切换即自动生效").FontSize(12).TextColor(pal.muted).SingleLine()
	}, func() {
		for _, source := range wordlists.Catalog() {
			row(c, "pack-"+source.ID, func() {
				name, toggle, desc := "通用基础词库", "启用通用基础词库", "覆盖日常高频专名、常用表达与易混同音词"
				bg, fg := pal.badgeYellow, pal.badgeYellowFg
				disabled := &v.Packs.BaseDisabled
				if source.ID == "it" {
					name, toggle, desc = "IT 行业包", "启用 IT 行业包", "覆盖编程语言、云服务、开源工具与研发术语"
					bg, fg = pal.badgeBlue, pal.badgeBlueFg
					disabled = &v.Packs.ITDisabled
				}
				pastelBadge(c, iconBook, bg, fg)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%s · %s 词", name, formatInt(source.Terms))).FontSize(14).FontWeight(550).SingleLine()
					ui.Text(c, desc).FontSize(12).TextColor(pal.muted).SingleLine()
				})
				enabled := !*disabled
				if ui.Switch(c, &enabled).Label(toggle).Changed() {
					*disabled = !enabled
					if v.Actions.ConfigurePacks != nil {
						v.Actions.ConfigurePacks(v.Packs)
					}
				}
			})
		}
	})
	s := v.Snapshot
	if s.PacksFeedback != "" && s.PacksFeedbackFor == v.Packs {
		feedback(c, s.PacksFeedback, s.PacksFeedbackOK)
	}
}
