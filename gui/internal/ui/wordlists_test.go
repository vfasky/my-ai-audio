package ui

import (
	"testing"

	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
)

func TestPublicWordlistsDefaultsAndInstantSave(t *testing.T) {
	var rec intents
	v := testView(&rec)
	var saved []wordlists.Config
	v.Actions.ConfigurePacks = func(c wordlists.Config) { saved = append(saved, c) }
	v.Page = VocabularyPage
	tt := newTester(v)
	if err := tt.Click("行业词包"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("通用基础词库 · 96,336 词") || !tt.HasText("IT 行业包 · 12,854 词") || v.Packs.ITDisabled || v.Packs.BaseDisabled {
		t.Fatalf("default packs: %v", tt.Texts())
	}
	// Toggling saves immediately with no redundant Save button.
	if tt.HasText("保存") {
		t.Fatalf("unexpected manual Save button: %v", tt.Texts())
	}
	if err := tt.Click("启用 IT 行业包"); err != nil || !v.Packs.ITDisabled || len(saved) != 1 || !saved[0].ITDisabled || saved[0].BaseDisabled {
		t.Fatalf("instant disable: %v %+v %+v", err, v.Packs, saved)
	}
	v.Snapshot.PacksFeedback = "词库设置已保存，下次语音生效。"
	v.Snapshot.PacksFeedbackFor = v.Packs
	v.Snapshot.PacksFeedbackOK = true
	tt.Frame()
	if !tt.HasText("词库设置已保存，下次语音生效。") {
		t.Fatal("missing save feedback")
	}
	if err := tt.Click("启用 IT 行业包"); err != nil || v.Packs.ITDisabled || len(saved) != 2 {
		t.Fatalf("instant re-enable: %v %+v", err, saved)
	}
	if tt.HasText("词库设置已保存，下次语音生效。") {
		t.Fatal("stale feedback")
	}
}
