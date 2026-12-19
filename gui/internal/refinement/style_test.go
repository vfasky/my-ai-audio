package refinement

import (
	"strings"
	"testing"
)

func TestPromptInjectsStylePreferenceAndBM25ExamplesExceptInNamesMode(t *testing.T) {
	ev := Evidence{
		Personal: []string{"Go Voice"},
		Text:     "把 go voice 的接口改一下",
		AppStyle: "中英文之间不加空格；单句结尾省略句号",
		Examples: []EditExample{
			{Before: "检查一下 API 的返回值。", After: "检查一下API的返回值"},
		},
	}

	for _, mode := range []string{"light", "structured"} {
		p := PromptEvidence(ev.Text, ev, mode)
		if !strings.Contains(p, StyleRule) || !strings.Contains(p, ExamplesRule) {
			t.Fatalf("%s missing style or examples rule: %s", mode, p)
		}
		if !strings.Contains(p, `"style_preference":"中英文之间不加空格；单句结尾省略句号"`) ||
			!strings.Contains(p, `"user_edit_examples":[{"before":"检查一下 API 的返回值。","after":"检查一下API的返回值"}]`) {
			t.Fatalf("%s missing style payload: %s", mode, p)
		}
	}

	// Names-only mode must preserve original formatting and omit style rewrites.
	namesPrompt := PromptEvidence(ev.Text, ev, "names")
	if strings.Contains(namesPrompt, StyleRule) || strings.Contains(namesPrompt, "style_preference") || strings.Contains(namesPrompt, "user_edit_examples") {
		t.Fatalf("names mode leaked style/examples: %s", namesPrompt)
	}
}

func TestIsCommonBaseWordDistinguishesEverydayWordsFromMisheardNames(t *testing.T) {
	if !IsCommonBaseWord("一致") {
		t.Fatal("expected 一致 to be recognized as a common base word")
	}
	if IsCommonBaseWord("施玉宝") || IsCommonBaseWord("够我四") {
		t.Fatal("expected rare misrecognitions not to be common base words")
	}
}
