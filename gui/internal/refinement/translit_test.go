package refinement

import (
	"slices"
	"testing"
)

func TestPhrasePolyphonesPreventFalseHomophonesAndTranslitRecallsOutsideTop100(t *testing.T) {
	// Phrase-level polyphone: "银行" is disambiguated to "yin hang", so "银杭" matches
	// with pinyin "yin hang", while "银形" (yin xing) no longer falsely matches "银行".
	spans := Spans("去银杭转账，不要银形卡", []string{"银行"})
	if len(spans) != 1 || spans[0].Heard != "银杭" || spans[0].Pinyin != "yin hang" {
		t.Fatalf("expected only 银杭 -> 银行 (yin hang), got %+v", spans)
	}

	// Cross-language transliteration recall beyond Top 100 hints.
	terms := make([]string, 0, 1500)
	for i := 0; i < 1496; i++ {
		terms = append(terms, "测试词条"+string(rune(0x4e00+i)))
	}
	terms = append(terms, "Claude", "Vite", "Plaud", "Go Voice")
	lex := NewLexicon(terms)

	text := "今天用克劳德和维特写代码，再用够我四口述"
	got, err := lex.Retrieve(text, terms[:100])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Claude", "Vite", "Go Voice"} {
		if !slices.Contains(got, want) {
			t.Errorf("expected %s recalled via transliteration outside Top 100, got %v", want, got)
		}
	}
	cands := Candidates(text, got)
	for _, want := range []string{"Claude", "Vite", "Go Voice"} {
		if !slices.ContainsFunc(cands, func(c Candidate) bool { return c.Term == want && c.Match == "translit" && c.Score >= 0.8 }) {
			t.Errorf("expected translit candidate with score >= 0.8 for %s, got %+v", want, cands)
		}
	}
}
