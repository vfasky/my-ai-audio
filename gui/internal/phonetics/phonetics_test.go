package phonetics

import (
	"slices"
	"testing"
)

func TestPhrasePolyphoneDisambiguation(t *testing.T) {
	cases := []struct {
		term string
		want string
	}{
		{"银行", "yin hang"},
		{"行业", "hang ye"},
		{"行动", "xing dong"},
		{"重庆", "chong qing"},
		{"重要", "zhong yao"},
		{"声调", "sheng diao"},
		{"调整", "tiao zheng"},
	}
	for _, c := range cases {
		rds, spelled := TermReadings(c.term)
		if spelled != c.want {
			t.Errorf("%s: got %q, want %q (readings=%v)", c.term, spelled, c.want, rds)
		}
		for i, rd := range rds {
			if len(rd) != 1 {
				t.Errorf("%s[%d]: expected single disambiguated reading, got %v", c.term, i, rd)
			}
		}
	}
}

func TestWeightedPhoneticAndTransliterationSimilarity(t *testing.T) {
	highPairs := [][2]string{
		{"一言", "伊言"},
		{"飞输", "飞书"},
		{"施玉宝", "私域宝"},
		{"银杭", "银行"},
		{"克劳德", "Claude"},
		{"普劳德", "Plaud"},
		{"维特", "Vite"},
		{"够我四", "Go Voice"},
		{"clod", "Claude"},
		{"govoice", "Go Voice"},
	}
	for _, p := range highPairs {
		sim := Similarity(p[0], p[1])
		if sim < 0.62 {
			t.Errorf("Similarity(%q, %q) = %.3f; want >= 0.62 (syls: %v vs %v)",
				p[0], p[1], sim, PrimarySyllables(p[0]), PrimarySyllables(p[1]))
		}
	}

	lowPairs := [][2]string{
		{"今天天气", "数据库架构"},
		{"会议记录", "Claude"},
		{"银行", "飞书"},
	}
	for _, p := range lowPairs {
		sim := Similarity(p[0], p[1])
		if sim > 0.35 {
			t.Errorf("Similarity(%q, %q) = %.3f; want <= 0.35", p[0], p[1], sim)
		}
	}
}

func TestSymSpellFuzzyLookup(t *testing.T) {
	idx := NewSymSpell(2)
	for _, term := range []string{"Claude", "Supabase", "Go Voice"} {
		idx.Add(term, term)
		idx.Add(PhoneticKey(term), term)
	}

	// Phonetic SymSpell recalls "Claude" from both "clod" and "克劳德" within distance 1.
	for _, q := range []string{"claud", PhoneticKey("clod"), PhoneticKey("克劳德")} {
		matches := idx.Lookup(q, 2)
		if !slices.ContainsFunc(matches, func(m SymMatch) bool { return m.Value == "Claude" }) {
			t.Fatalf("expected Claude for %q, got %+v", q, matches)
		}
	}
	matches := idx.Lookup("supabse", 1)
	if len(matches) == 0 || matches[0].Value != "Supabase" || matches[0].Distance != 1 {
		t.Fatalf("expected Supabase at distance 1, got %+v", matches)
	}
	matches = idx.Lookup(PhoneticKey("够我四"), 1)
	if !slices.ContainsFunc(matches, func(m SymMatch) bool { return m.Value == "Go Voice" }) {
		t.Fatalf("expected Go Voice for 够我四, got %+v", matches)
	}
}
