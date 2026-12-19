package refinement

import (
	"math"
	"slices"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"github.com/vfasky/my-ai-audio/gui/internal/phonetics"
	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
)

// Candidate is a span of the dictation that sounds like a Chinese or
// transliterated vocabulary term: speech recognition writes a name it does not
// know as common characters of the same sound, such as 一致 or 一直 for 伊智,
// or 克劳德 for Claude.
type Candidate struct {
	Heard  string `json:"heard"`
	Term   string `json:"term"`
	Pinyin string `json:"pinyin"`
	// Match is "same" for the same pinyin, "similar" for a sound that only
	// differs in z/zh, c/ch, s/sh, n/l or a final -n/-ng, or "translit" for
	// a Chinese phonetic transliteration of a Latin vocabulary term.
	Match string `json:"match"`
	// Boundary is a segmentation hint, never permission to replace a word.
	Boundary string `json:"boundary,omitempty"`
	// Public sources are background suggestions, never personal-name protection.
	Source string `json:"source,omitempty"`
	Rank   int    `json:"rank,omitempty"`
	// Score is the continuous phonetic similarity in (0, 1].
	Score float64 `json:"score,omitempty"`
}

// maxCandidates bounds the hints of one prompt.
const maxCandidates = 24

var pinyinArgs = func() pinyin.Args {
	a := pinyin.NewArgs()
	a.Heteronym = true // every reading of a character, without tones
	return a
}()

type runeReadings struct {
	raw    []string
	folded []string
}

var pinyinMemo struct {
	mu    sync.RWMutex
	table map[rune]runeReadings
}

// cachedRuneReadings returns deduplicated tone-free readings (preserving first
// reading order) and their folded equivalents, avoiding repeated go-pinyin
// allocations across vocabulary terms and transcripts.
func cachedRuneReadings(r rune) runeReadings {
	pinyinMemo.mu.RLock()
	if pinyinMemo.table != nil {
		if v, ok := pinyinMemo.table[r]; ok {
			pinyinMemo.mu.RUnlock()
			return v
		}
	}
	pinyinMemo.mu.RUnlock()

	raw := pinyin.SinglePinyin(r, pinyinArgs)
	var dedup []string
	var folded []string
	if len(raw) > 0 {
		dedup = make([]string, 0, len(raw))
		folded = make([]string, 0, len(raw))
		for _, s := range raw {
			if !slices.Contains(dedup, s) {
				dedup = append(dedup, s)
			}
			f := foldSound(s)
			if !slices.Contains(folded, f) {
				folded = append(folded, f)
			}
		}
	}
	res := runeReadings{raw: dedup, folded: folded}

	pinyinMemo.mu.Lock()
	if pinyinMemo.table == nil {
		pinyinMemo.table = make(map[rune]runeReadings, 4096)
	}
	pinyinMemo.table[r] = res
	pinyinMemo.mu.Unlock()
	return res
}

func runePinyin(r rune) []string {
	return cachedRuneReadings(r).raw
}

// Span is a Candidate at its place in the dictation: runes Start to End.
type Span struct {
	Candidate
	Start, End int
}

// Candidates finds spans that sound like a vocabulary term, ranking complete
// word boundaries first and longer terms first within each boundary class.
// Only terms of two or more Chinese characters are compared; correctly spelled
// vocabulary terms, including shorter spans inside them, are protected.
func Candidates(text string, terms []string) []Candidate {
	candidates, _ := candidateAnalysis(text, terms)
	return candidates
}

func candidateAnalysis(text string, terms []string) ([]Candidate, []segmentation.Token) {
	return candidateEvidenceAnalysis(text, Evidence{Personal: terms, Text: text})
}

func boundaryRank(b string) int {
	switch b {
	case "word":
		return 0
	case "words":
		return 1
	default:
		return 2
	}
}

func candidateEvidenceAnalysis(text string, evidence Evidence) ([]Candidate, []segmentation.Token) {
	spans := evidence.Spans(text)
	if len(evidence.Personal) > 0 {
		for _, ts := range lexiconFor(evidence.Personal).matchTransliterations(text) {
			if !slices.ContainsFunc(spans, func(p Span) bool {
				return p.Start == ts.Start && p.End == ts.End && p.Term == ts.Term
			}) {
				spans = append(spans, ts)
			}
		}
	}
	var tokens []segmentation.Token
	if (len(evidence.Personal) > 0 || len(evidence.Public) > 0) && len([]rune(text)) <= 8000 {
		tokens, _ = evidence.Tokens(text)
	}
	if len(tokens) > 0 {
		for i := range spans {
			if spans[i].Boundary == "" || text != evidence.Text {
				spans[i].Boundary = segmentation.Boundary(tokens, spans[i].Start, spans[i].End)
			}
		}
		slices.SortStableFunc(spans, func(a, b Span) int {
			if (a.Source == "") != (b.Source == "") {
				if a.Source == "" {
					return -1
				}
				return 1
			}
			return boundaryRank(a.Boundary) - boundaryRank(b.Boundary)
		})
	}
	out := make([]Candidate, 0, min(len(spans), maxCandidates))
	seen := make(map[[2]string]bool, min(len(spans), maxCandidates))
	for _, s := range spans {
		k := [2]string{s.Heard, s.Term}
		if seen[k] {
			continue
		}
		seen[k] = true
		cand := s.Candidate
		if cand.Score == 0 {
			cand.Score = math.Round(phonetics.Similarity(cand.Heard, cand.Term)*100) / 100
		}
		out = append(out, cand)
		if len(out) == maxCandidates {
			break
		}
	}
	return out, tokens
}

// Spans is Candidates at every place they occur, so that each can be
// judged and replaced on its own.
func Spans(text string, terms []string) []Span {
	spans, _, _ := lexiconFor(terms).match(text)
	return spans
}

// soundMatch compares the readings of a span with those of a term
// character by character: "same" when every pair shares a reading,
// "similar" when every pair does after folding similar sounds.
func soundMatch(span, term [][]string) string {
	same := true
	for i := range term {
		if len(span[i]) == 0 || len(term[i]) == 0 {
			return ""
		}
		if !sharesExact(span[i], term[i]) {
			same = false
			if !sharesFolded(span[i], term[i]) {
				return ""
			}
		}
	}
	if same {
		return "same"
	}
	return "similar"
}

func sharesExact(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func sharesFolded(a, b []string) bool {
	for _, x := range a {
		fx := foldSound(x)
		for _, y := range b {
			if fx == foldSound(y) {
				return true
			}
		}
	}
	return false
}

// foldSound merges the sounds that speech recognition and many speakers
// confuse: z/zh, c/ch, s/sh, n/l, and the finals -an/-ang, -en/-eng and
// -in/-ing.
func foldSound(s string) string {
	if len(s) >= 2 && s[1] == 'h' && (s[0] == 'z' || s[0] == 'c' || s[0] == 's') {
		s = string(s[0]) + s[2:]
	} else if len(s) >= 1 && s[0] == 'l' {
		s = "n" + s[1:]
	}
	if n := len(s); n >= 3 && s[n-1] == 'g' && s[n-2] == 'n' {
		if c := s[n-3]; c == 'a' || c == 'e' || c == 'i' {
			s = s[:n-1]
		}
	}
	return s
}

func allHan(r []rune) bool {
	for _, c := range r {
		if !unicode.Is(unicode.Han, c) {
			return false
		}
	}
	return true
}
