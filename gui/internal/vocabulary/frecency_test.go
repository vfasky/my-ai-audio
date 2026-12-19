package vocabulary

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLogicalTickFrecencyAndWeekendInvariance(t *testing.T) {
	var s Store
	_ = s.Put(Term{Term: "DefaultTerm", Source: "manual", Weight: 50}, false)
	_ = s.Put(Term{Term: "ActiveProject", Source: "auto", Weight: LearnedWeight}, true)

	// Before any usage, static weight wins (50 > 30).
	if top := s.Top(2); !slices.Equal(top, []string{"DefaultTerm", "ActiveProject"}) {
		t.Fatalf("initial order: %v", top)
	}

	// Simulate active usage of ActiveProject across 3 dictations.
	t0 := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if !s.RecordUsage("今天我们在推进 ActiveProject 的联调", "", t0.Add(time.Duration(i)*time.Minute)) {
			t.Fatal("expected usage recorded")
		}
	}
	if top := s.Top(2); !slices.Equal(top, []string{"ActiveProject", "DefaultTerm"}) {
		t.Fatalf("expected ActiveProject promoted by frecency, got %v", top)
	}

	// Weekend invariance: wall-clock jumps 72 hours with zero dictations; score must not decay.
	scoreBeforeWeekend := s.Terms[1].Score(s.Tick, "")
	path := filepath.Join(t.TempDir(), "vocabulary.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Terms[1].Score(loaded.Tick, ""); got != scoreBeforeWeekend {
		t.Fatalf("weekend wall-clock altered logical frecency: got %v, want %v", got, scoreBeforeWeekend)
	}

	// After 500 unrelated dictation ticks without mentioning ActiveProject, it decays back below DefaultTerm.
	for i := 0; i < 500; i++ {
		loaded.RecordUsage("今天讨论其他日常安排", "", t0.Add(72*time.Hour))
	}
	if top := loaded.Top(2); !slices.Equal(top, []string{"DefaultTerm", "ActiveProject"}) {
		t.Fatalf("expected inactive auto term to decay below weight 50, got %v", top)
	}
}

func TestPerAppContextRankingAndLockedPriority(t *testing.T) {
	var s Store
	_ = s.Put(Term{Term: "PinnedBrand", Source: "manual", Weight: 40, Locked: true}, false)
	_ = s.Put(Term{Term: "Supabase", Source: "manual", Weight: 50}, false)
	_ = s.Put(Term{Term: "周报纪要", Source: "manual", Weight: 50}, false)

	now := time.Now()
	const cursorApp = "com.todesktop.230313mzl4w4u92"
	const feishuApp = "com.electron.lark"

	s.RecordUsage("在项目里接入 Supabase 数据库", cursorApp, now)
	s.RecordUsage("在群里同步一下今天的周报纪要", feishuApp, now)
	s.RecordUsage("继续跟进周报纪要的待办", feishuApp, now)

	// Globally, 周报纪要 was used twice vs Supabase once, while PinnedBrand stays #1 because Locked=true.
	if got := s.Contextual(3); !slices.Equal(got, []string{"PinnedBrand", "周报纪要", "Supabase"}) {
		t.Fatalf("global contextual: %v", got)
	}
	// Inside Cursor, per-app memory boosts Supabase ahead of 周报纪要.
	if got := s.ContextualForApp(3, cursorApp); !slices.Equal(got, []string{"PinnedBrand", "Supabase", "周报纪要"}) {
		t.Fatalf("cursor contextual: %v", got)
	}
	// Inside Feishu, 周报纪要 leads.
	if got := s.ContextualForApp(3, feishuApp); !slices.Equal(got, []string{"PinnedBrand", "周报纪要", "Supabase"}) {
		t.Fatalf("feishu contextual: %v", got)
	}
}

func TestLearnFromEditAndUnlearnAutoReplacement(t *testing.T) {
	var s Store
	now := time.Now()
	if !s.LearnFromEdit("Claude", "com.apple.Terminal", now) {
		t.Fatal("expected Claude added from edit")
	}
	if s.LearnFromEdit("claude", "com.apple.Terminal", now) {
		t.Fatal("expected duplicate edit to reinforce rather than re-add")
	}
	if len(s.Terms) != 1 || s.Terms[0].Source != "edit" || s.Terms[0].Commits <= 2.0 {
		t.Fatalf("unexpected term state: %+v", s.Terms)
	}
	if err := s.PutReplacement("", Replacement{From: "克劳德", To: "Claude", Auto: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutReplacement("", Replacement{From: "老规则", To: "ManualTarget", Auto: false}); err != nil {
		t.Fatal(err)
	}
	// Undo removes both the edit-learned term and its auto-promoted replacement, leaving manual rules intact.
	s.Unlearn([]string{"Claude"})
	if len(s.Terms) != 0 || len(s.Replacements) != 1 || s.Replacements[0].From != "老规则" {
		t.Fatalf("after unlearn: terms=%+v repls=%+v", s.Terms, s.Replacements)
	}
	if s.LearnFromEdit("Claude", "com.apple.Terminal", now) {
		t.Fatal("ignored term must not be re-learned from edit")
	}
}
