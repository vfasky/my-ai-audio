package phonetics

import (
	"math"
	"strings"
	"unicode"
)

var mandarinInitials = []string{
	"zh", "ch", "sh",
	"b", "p", "m", "f",
	"d", "t", "n", "l",
	"g", "k", "h",
	"j", "q", "x",
	"r", "z", "c", "s",
	"y", "w",
}

// SplitSyllable splits a tone-free pinyin syllable into (initial, final),
// normalizing y-/w- zero-initial spellings so phonetic finals compare cleanly.
func SplitSyllable(s string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", ""
	}
	for _, init := range mandarinInitials {
		if strings.HasPrefix(s, init) {
			fin := s[len(init):]
			switch init {
			case "y":
				switch fin {
				case "u", "ue", "uan", "un":
					return "", "v" + fin[1:]
				case "i", "in", "ing":
					return "", fin
				default:
					return "", "i" + fin
				}
			case "w":
				if fin == "u" {
					return "", "u"
				}
				return "", "u" + fin
			case "j", "q", "x":
				if strings.HasPrefix(fin, "u") {
					fin = "v" + fin[1:]
				}
			}
			return init, fin
		}
	}
	return "", s
}

func initialConfusionCost(a, b string) float64 {
	if a == b {
		return 0
	}
	if a > b {
		a, b = b, a
	}
	switch [2]string{a, b} {
	case [2]string{"z", "zh"}, [2]string{"c", "ch"}, [2]string{"s", "sh"}, [2]string{"l", "n"}:
		return 0.12
	case [2]string{"f", "h"}, [2]string{"l", "r"}, [2]string{"n", "r"}:
		return 0.18
	case [2]string{"b", "p"}, [2]string{"d", "t"}, [2]string{"g", "k"}, [2]string{"j", "q"},
		[2]string{"c", "z"}, [2]string{"ch", "zh"}, [2]string{"q", "x"}, [2]string{"s", "x"}, [2]string{"sh", "x"}:
		return 0.28
	}
	return 0.55
}

func finalConfusionCost(a, b string) float64 {
	if a == b {
		return 0
	}
	// Apical -i after z/c/s/zh/ch/sh/r vs regular finals is handled at syllable level,
	// normalize ve/ue and ien/in variants here.
	a = normalizeFinal(a)
	b = normalizeFinal(b)
	if a == b {
		return 0.05
	}
	if a > b {
		a, b = b, a
	}
	switch [2]string{a, b} {
	case [2]string{"an", "ang"}, [2]string{"en", "eng"}, [2]string{"in", "ing"},
		[2]string{"ian", "iang"}, [2]string{"uan", "uang"}, [2]string{"un", "ong"}:
		return 0.12
	case [2]string{"o", "uo"}, [2]string{"e", "ie"}, [2]string{"ei", "ui"},
		[2]string{"iu", "ou"}, [2]string{"u", "v"}, [2]string{"ue", "ve"},
		[2]string{"ai", "ei"}, [2]string{"ao", "ou"}, [2]string{"i", "v"},
		[2]string{"en", "in"}, [2]string{"eng", "ing"}, [2]string{"an", "ian"}:
		return 0.22
	}
	return 0.55
}

func normalizeFinal(f string) string {
	switch f {
	case "iou":
		return "iu"
	case "uei":
		return "ui"
	case "uen":
		return "un"
	case "ue":
		return "ve"
	}
	return f
}

// SyllableCost returns the acoustic substitution distance in [0, 1] between two
// tone-free Mandarin syllables.
func SyllableCost(a, b string) float64 {
	if a == b {
		return 0
	}
	if FoldSound(a) == FoldSound(b) {
		return 0.12
	}
	ia, fa := SplitSyllable(a)
	ib, fb := SplitSyllable(b)
	cost := initialConfusionCost(ia, ib) + finalConfusionCost(fa, fb)
	if cost > 1.0 {
		return 1.0
	}
	return cost
}

// SyllableDistance computes the weighted edit distance over two syllable
// sequences, allowing low-cost acoustic confusions and slightly discounted
// syllable elision (0.85) for fast speech.
func SyllableDistance(a, b []string) float64 {
	if len(a) == 0 {
		return float64(len(b)) * 0.85
	}
	if len(b) == 0 {
		return float64(len(a)) * 0.85
	}
	const gapCost = 0.85
	prev := make([]float64, len(b)+1)
	curr := make([]float64, len(b)+1)
	for j := 1; j <= len(b); j++ {
		prev[j] = float64(j) * gapCost
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = float64(i) * gapCost
		for j := 1; j <= len(b); j++ {
			sub := prev[j-1] + SyllableCost(a[i-1], b[j-1])
			del := prev[j] + gapCost
			ins := curr[j-1] + gapCost
			curr[j] = min(sub, min(del, ins))
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

// SyllableSimilarity returns a normalized similarity in [0, 1] between two
// syllable sequences.
func SyllableSimilarity(a, b []string) float64 {
	n := max(len(a), len(b))
	if n == 0 {
		return 0
	}
	dist := SyllableDistance(a, b)
	sim := 1.0 - dist/float64(n)
	if sim < 0 {
		return 0
	}
	return math.Round(sim*1000) / 1000
}

// Similarity returns a unified phonetic/orthographic similarity score in [0, 1]
// between heard and target, supporting Han-Han (with phrase polyphone awareness
// and character heteronym fallback), Latin-Latin, and Han-Latin transliteration.
func Similarity(heard, target string) float64 {
	heard = strings.TrimSpace(heard)
	target = strings.TrimSpace(target)
	if heard == "" || target == "" {
		return 0
	}
	if strings.EqualFold(heard, target) {
		return 1
	}
	best := SyllableSimilarity(PrimarySyllables(heard), PrimarySyllables(target))

	hr, tr := []rune(heard), []rune(target)
	if allHan(hr) && allHan(tr) && len(hr) == len(tr) {
		// Compare against phrase-disambiguated target readings while allowing
		// any valid character reading on the ASR-heard span.
		tReadings, _ := TermReadings(target)
		total := 0.0
		ok := true
		for i, r := range hr {
			hOpts := RuneReadings(r)
			tOpts := tReadings[i]
			if len(hOpts) == 0 || len(tOpts) == 0 {
				ok = false
				break
			}
			minCost := 1.0
			for _, hs := range hOpts {
				for _, ts := range tOpts {
					if c := SyllableCost(hs, ts); c < minCost {
						minCost = c
					}
				}
			}
			total += minCost
		}
		if ok {
			charSim := 1.0 - total/float64(len(hr))
			if charSim > best {
				best = math.Round(charSim*1000) / 1000
			}
		}
	}

	if hasASCIIAlpha(heard) && hasASCIIAlpha(target) {
		if ortho := asciiNormalizedSimilarity(heard, target); ortho > best {
			best = ortho
		}
	}
	return best
}

func hasASCIIAlpha(s string) bool {
	for _, r := range s {
		if isASCIIAlpha(r) {
			return true
		}
	}
	return false
}

func asciiNormalizedSimilarity(a, b string) float64 {
	ca := compactLowerAlnum(a)
	cb := compactLowerAlnum(b)
	if ca == "" || cb == "" {
		return 0
	}
	if ca == cb {
		return 1
	}
	ra, rb := []rune(ca), []rune(cb)
	n := max(len(ra), len(rb))
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j-1]+cost, min(prev[j]+1, curr[j-1]+1))
		}
		prev, curr = curr, prev
	}
	sim := 1.0 - float64(prev[len(rb)])/float64(n)
	if sim < 0 {
		return 0
	}
	return math.Round(sim*1000) / 1000
}

func compactLowerAlnum(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}
