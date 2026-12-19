package learning

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
)

func TestExtractSpansWordBoundaryAndContinuationStripping(t *testing.T) {
	cases := []struct {
		name      string
		orig      string
		editedWin string
		wantClean string
		wantPairs []SpanPair
	}{
		{
			name:      "single-char Han homophone expands to 2-char noun and strips trailing typing",
			orig:      "今天我们讨论一言的架构。",
			editedWin: "今天我们讨论伊言的架构。顺便看下测试结果",
			wantClean: "今天我们讨论伊言的架构。",
			wantPairs: []SpanPair{{Heard: "一言", Edited: "伊言"}},
		},
		{
			name:      "3-char proper noun with shared final character",
			orig:      "请打开施玉宝后台",
			editedWin: "请打开私域宝后台",
			wantClean: "请打开私域宝后台",
			wantPairs: []SpanPair{{Heard: "施玉宝", Edited: "私域宝"}},
		},
		{
			name:      "Chinese transliteration replaced by English brand",
			orig:      "今天用克劳德写代码",
			editedWin: "今天用 Claude 写代码",
			wantClean: "今天用 Claude 写代码",
			wantPairs: []SpanPair{{Heard: "克劳德", Edited: "Claude"}},
		},
		{
			name:      "multi-word English casing fix",
			orig:      "测试一下 go voice 的体验",
			editedWin: "测试一下 Go Voice 的体验",
			wantClean: "测试一下 Go Voice 的体验",
			wantPairs: []SpanPair{{Heard: "go voice", Edited: "Go Voice"}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clean, pairs, ok := ExtractSpans(c.orig, c.editedWin)
			if !ok || clean != c.wantClean || !slices.Equal(pairs, c.wantPairs) {
				t.Fatalf("got ok=%v clean=%q pairs=%+v; want clean=%q pairs=%+v",
					ok, clean, pairs, c.wantClean, c.wantPairs)
			}
		})
	}

	// Wholesale replacement with an unrelated sentence must be ignored.
	if _, _, ok := ExtractSpans("今天下午三点去会议室讨论产品方案", "完全重写成另一段不相关的备忘录文字"); ok {
		t.Fatal("expected wholesale rewrite to be rejected")
	}
}

func TestObserveEditPhoneticLearningAndRecurringPromotion(t *testing.T) {
	var ls Store
	var vs vocabulary.Store
	now := time.Now()
	const cursorApp = "com.todesktop.230313mzl4w4u92"

	isCommon := func(w string) bool {
		return w == "一致" // High-frequency everyday word should not become a blind global Replacement.
	}

	// 1st correction of "施玉宝" -> "私域宝": learns term "私域宝", does not promote replacement yet.
	out1 := ls.ObserveEdit("请打开施玉宝后台", "请打开私域宝后台", cursorApp, "Cursor", &vs, isCommon, now)
	if !slices.Equal(out1.LearnedTerms, []string{"私域宝"}) || len(out1.PromotedRules) != 0 {
		t.Fatalf("1st edit: %+v", out1)
	}
	if len(vs.Replacements) != 0 {
		t.Fatalf("premature replacement promotion on 1st edit: %+v", vs.Replacements)
	}

	// 2nd correction of "施玉宝" -> "私域宝": promotes recurring non-common error pair into Replacements!
	out2 := ls.ObserveEdit("登录施玉宝看报表", "登录私域宝看报表", cursorApp, "Cursor", &vs, isCommon, now)
	if len(out2.PromotedRules) != 1 || vs.Correct("施玉宝") != "私域宝" {
		t.Fatalf("2nd edit did not promote replacement: out=%+v repls=%+v", out2, vs.Replacements)
	}

	// Common word "一致" -> "伊智" twice: learns "伊智" into vocabulary, but protects common word from blind Replacement.
	ls.ObserveEdit("联系一致科技", "联系伊智科技", cursorApp, "Cursor", &vs, isCommon, now)
	ls.ObserveEdit("找一致科技沟通", "找伊智科技沟通", cursorApp, "Cursor", &vs, isCommon, now)
	if vs.Correct("大家意见一致") != "大家意见一致" {
		t.Fatal("common word 一致 should not be blindly replaced without context")
	}

	// Undo rolls back both vocabulary and error-pair state.
	vs.Unlearn([]string{"私域宝"})
	ls.RollbackTerms([]string{"私域宝"})
	if vs.Correct("施玉宝") != "施玉宝" || len(ls.ErrorPairs) != 1 {
		t.Fatalf("rollback incomplete: repls=%+v pairs=%+v", vs.Replacements, ls.ErrorPairs)
	}
}

func TestBM25RetrievalAndPerAppStyleConsolidation(t *testing.T) {
	var ls Store
	var vs vocabulary.Store
	now := time.Now()
	const cursorApp = "com.todesktop.230313mzl4w4u92"
	const mailApp = "com.apple.mail"

	// Three consistent formatting edits in Cursor: remove CJK-ASCII spaces and trailing period.
	var lastOut Outcome
	for _, sample := range [][2]string{
		{"把 Go 接口改一下。", "把Go接口改一下"},
		{"检查一下 API 的返回值。", "检查一下API的返回值"},
		{"更新 Docker 镜像配置。", "更新Docker镜像配置"},
	} {
		lastOut = ls.ObserveEdit(sample[0], sample[1], cursorApp, "Cursor", &vs, nil, now)
	}

	style := ls.ActiveStyleForApp(cursorApp)
	if !strings.Contains(style, "中英文之间不加空格") || !strings.Contains(style, "省略句号") {
		t.Fatalf("expected deterministic Cursor style habits, got %q", style)
	}
	if lastOut.ConsolidateAppID != cursorApp || lastOut.ConsolidationPrompt == "" {
		t.Fatalf("expected LLM consolidation prompt on 3rd edit, got %+v", lastOut)
	}

	// Add an unrelated Mail edit.
	ls.ObserveEdit("收到邮件请回复", "收到邮件后请及时回复。", mailApp, "邮件", &vs, nil, now)

	// BM25 retrieves Cursor exemplars first when querying inside Cursor.
	ex := ls.RetrieveExemplars("修改一下 API 接口的参数。", cursorApp, 2)
	if len(ex) != 2 || ex[0].AppID != cursorApp {
		t.Fatalf("BM25 retrieval: %+v", ex)
	}

	// Apply LLM consolidated summary, then verify user manual edit locks it from auto-overwrite.
	if !ls.ApplyConsolidatedStyle(cursorApp, "Cursor", "中英紧贴无空格，单句不加句号", now) {
		t.Fatal("expected consolidated style applied")
	}
	if err := ls.PutAppProfile(AppProfile{
		AppID:       cursorApp,
		AppName:     "Cursor",
		Style:       "自定义规则：保留技术词原样",
		AutoLearned: false,
		Enabled:     true,
	}); err != nil {
		t.Fatal(err)
	}
	if ls.ApplyConsolidatedStyle(cursorApp, "Cursor", "自动覆盖尝试", now) {
		t.Fatal("manual app profile must not be overwritten by auto consolidation")
	}

	path := filepath.Join(t.TempDir(), "learning.json")
	if err := ls.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || loaded.ActiveStyleForApp(cursorApp) != "自定义规则：保留技术词原样" {
		t.Fatalf("persistence failed: %+v %v", loaded, err)
	}
}
