package phonetics

import (
	"strings"
	"unicode"
)

// knownEnglishSyllables maps common irregular English tech terms and brand
// names to their customary Chinese spoken/transliterated syllable sequences.
var knownEnglishSyllables = map[string][]string{
	"claude":     {"ke", "lao", "de"},
	"plaud":      {"pu", "lao", "de"},
	"vite":       {"wei", "te"},
	"vue":        {"wei"},
	"cursor":     {"ke", "se"},
	"supabase":   {"su", "pa", "bei", "si"},
	"openai":     {"ou", "pen", "ai"},
	"docker":     {"dao", "ke"},
	"react":      {"rui", "ai", "ke", "te"},
	"swift":      {"si", "wei", "fu", "te"},
	"python":     {"pai", "sen"},
	"github":     {"gi", "te", "ha", "bu"},
	"git":        {"gi", "te"},
	"linux":      {"li", "na", "ke", "si"},
	"macos":      {"mai", "ke", "ou", "ai", "si"},
	"mac":        {"mai", "ke"},
	"iphone":     {"ai", "feng"},
	"ipad":       {"ai", "pai", "de"},
	"apple":      {"ai", "po"},
	"google":     {"gu", "ge"},
	"chrome":     {"ke", "luo", "mu"},
	"slack":      {"si", "lai", "ke"},
	"notion":     {"nou", "shen"},
	"figma":      {"fei", "ge", "ma"},
	"feishu":     {"fei", "shu"},
	"lark":       {"la", "ke"},
	"wechat":     {"wei", "cha", "te"},
	"doubao":     {"dou", "bao"},
	"deepseek":   {"di", "pu", "si", "ke"},
	"qwen":       {"qian", "wen"},
	"ollama":     {"ou", "la", "ma"},
	"whisper":    {"wei", "si", "pe"},
	"voice":      {"wo", "si"},
	"go":         {"gou"},
	"govoice":    {"gou", "wo", "si"},
	"mygo":       {"mai", "gou"},
	"token":      {"tou", "ken"},
	"agent":      {"ei", "zhen", "te"},
	"model":      {"mo", "dou"},
	"prompt":     {"pu", "lang", "pu", "te"},
	"rust":       {"la", "si", "te"},
	"node":       {"nou", "de"},
	"nodejs":     {"nou", "de"},
	"nextjs":     {"nai", "ke", "si", "te"},
	"vercel":     {"wo", "se", "er"},
	"cloudflare": {"ke", "lao", "de", "fu", "lai", "er"},
}

var letterNames = map[byte][]string{
	'a': {"ei"}, 'b': {"bi"}, 'c': {"si"}, 'd': {"di"}, 'e': {"yi"},
	'f': {"ai", "fu"}, 'g': {"ji"}, 'h': {"ei", "chi"}, 'i': {"ai"},
	'j': {"zhei"}, 'k': {"kei"}, 'l': {"ai", "er"}, 'm': {"ai", "mu"},
	'n': {"en"}, 'o': {"ou"}, 'p': {"pi"}, 'q': {"kiu"}, 'r': {"a"},
	's': {"ai", "si"}, 't': {"ti"}, 'u': {"you"}, 'v': {"wei"},
	'w': {"da", "bu", "liu"}, 'x': {"ai", "ke", "si"}, 'y': {"wai"}, 'z': {"zi"},
}

// EnglishSyllables approximates an English word or CamelCase identifier as a
// sequence of Mandarin pinyin-like syllables so cross-language transliterations
// (e.g. "克劳德" <-> "Claude", "够我四" <-> "Go Voice") can be compared in a
// unified phonetic space.
func EnglishSyllables(word string) []string {
	word = strings.TrimSpace(word)
	if word == "" {
		return nil
	}
	lower := strings.ToLower(word)
	if known, ok := knownEnglishSyllables[lower]; ok {
		return append([]string(nil), known...)
	}
	parts := splitCamelOrAcronym(word)
	if len(parts) > 1 {
		var out []string
		for _, p := range parts {
			out = append(out, englishPartSyllables(p)...)
		}
		return out
	}
	return englishPartSyllables(word)
}

func englishPartSyllables(part string) []string {
	lower := strings.ToLower(part)
	if known, ok := knownEnglishSyllables[lower]; ok {
		return append([]string(nil), known...)
	}
	// Short all-uppercase acronyms (such as GPT, API, SDK) are spoken letter by letter.
	if len(part) <= 4 && isAllUpper(part) && !hasVowel(lower) {
		var out []string
		for i := 0; i < len(lower); i++ {
			out = append(out, letterNames[lower[i]]...)
		}
		return out
	}
	if len(part) <= 3 && isAllUpper(part) {
		var out []string
		for i := 0; i < len(lower); i++ {
			out = append(out, letterNames[lower[i]]...)
		}
		return out
	}
	return g2pApproximate(lower)
}

func splitCamelOrAcronym(s string) []string {
	runes := []rune(s)
	if len(runes) <= 1 {
		return []string{s}
	}
	var parts []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev, cur := runes[i-1], runes[i]
		if unicode.IsLower(prev) && unicode.IsUpper(cur) {
			parts = append(parts, string(runes[start:i]))
			start = i
		} else if i+1 < len(runes) && unicode.IsUpper(prev) && unicode.IsUpper(cur) && unicode.IsLower(runes[i+1]) {
			parts = append(parts, string(runes[start:i]))
			start = i
		}
	}
	parts = append(parts, string(runes[start:]))
	return parts
}

func isAllUpper(s string) bool {
	if len(s) < 2 {
		return false
	}
	for _, r := range s {
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func hasVowel(s string) bool {
	for i := 0; i < len(s); i++ {
		if isEngVowel(s[i]) {
			return true
		}
	}
	return false
}

func isEngVowel(c byte) bool {
	return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u' || c == 'y'
}

// g2pApproximate converts a lowercase alphabetic English word into approximate
// Mandarin syllables via greedy grapheme rules (digraphs, vowel nuclei, codas,
// and silent trailing -e).
func g2pApproximate(w string) []string {
	if len(w) == 1 {
		return append([]string(nil), letterNames[w[0]]...)
	}
	// Strip silent trailing 'e' when preceded by a consonant and an earlier vowel (e.g. claude, vite, node).
	silentE := len(w) >= 4 && w[len(w)-1] == 'e' && !isEngVowel(w[len(w)-2]) && hasVowel(w[:len(w)-2])
	work := w
	if silentE {
		work = w[:len(w)-1]
	}

	var out []string
	for i := 0; i < len(work); {
		if strings.HasPrefix(work[i:], "tion") || strings.HasPrefix(work[i:], "sion") {
			out = append(out, "shen")
			i += 4
			continue
		}
		// Match consonant onset.
		initPinyin, step := matchEngOnset(work, i)
		i += step
		if i >= len(work) {
			if coda := codaSyllable(initPinyin); coda != "" {
				out = append(out, coda)
			}
			break
		}
		if !isEngVowel(work[i]) {
			if coda := codaSyllable(initPinyin); coda != "" {
				out = append(out, coda)
			}
			continue
		}
		// Match vowel nucleus + optional nasal/rhotic coda.
		finPinyin, vStep := matchEngNucleus(work, i, silentE && i+2 >= len(work))
		i += vStep
		// Absorb nasal coda 'n' or 'ng' when not followed by another vowel.
		if i < len(work) && work[i] == 'n' {
			if i+1 < len(work) && work[i+1] == 'g' && (i+2 >= len(work) || !isEngVowel(work[i+2])) {
				finPinyin = addNasal(finPinyin, true)
				i += 2
			} else if i+1 >= len(work) || !isEngVowel(work[i+1]) {
				finPinyin = addNasal(finPinyin, false)
				i++
			}
		} else if i < len(work) && work[i] == 'r' && (i+1 >= len(work) || !isEngVowel(work[i+1])) {
			if initPinyin == "" && (finPinyin == "e" || finPinyin == "a") {
				finPinyin = "er"
			}
			i++
		}
		out = append(out, composeApproxSyllable(initPinyin, finPinyin))
	}
	if len(out) == 0 {
		return []string{w}
	}
	return out
}

func matchEngOnset(w string, i int) (string, int) {
	rem := w[i:]
	for _, pair := range []struct {
		g, p string
	}{
		{"sh", "sh"}, {"ch", "ch"}, {"th", "si"}, {"ph", "f"}, {"qu", "ku"},
		{"wh", "w"}, {"ck", "k"}, {"gh", "g"}, {"tr", "ch"}, {"dr", "zh"},
	} {
		if strings.HasPrefix(rem, pair.g) {
			return pair.p, len(pair.g)
		}
	}
	c := w[i]
	if isEngVowel(c) {
		return "", 0
	}
	// Collapse doubled consonants like "ll", "ss", "tt".
	step := 1
	if i+1 < len(w) && w[i+1] == c {
		step = 2
	}
	switch c {
	case 'b':
		return "b", step
	case 'c':
		if i+step < len(w) && (w[i+step] == 'e' || w[i+step] == 'i' || w[i+step] == 'y') {
			return "s", step
		}
		return "k", step
	case 'd':
		return "d", step
	case 'f':
		return "f", step
	case 'g':
		return "g", step
	case 'h':
		return "h", step
	case 'j':
		return "j", step
	case 'k':
		return "k", step
	case 'l':
		return "l", step
	case 'm':
		return "m", step
	case 'n':
		return "n", step
	case 'p':
		return "p", step
	case 'q':
		return "k", step
	case 'r':
		return "l", step
	case 's':
		return "s", step
	case 't':
		return "t", step
	case 'v', 'w':
		return "w", step
	case 'x':
		return "ks", step
	case 'z':
		return "z", step
	}
	return "", step
}

func matchEngNucleus(w string, i int, long bool) (string, int) {
	rem := w[i:]
	for _, vg := range []struct {
		g, p string
	}{
		{"au", "ao"}, {"aw", "ao"}, {"ou", "ao"}, {"ow", "ao"},
		{"oo", "u"}, {"ee", "i"}, {"ea", "i"}, {"ai", "ai"}, {"ay", "ei"},
		{"ei", "ei"}, {"ey", "i"}, {"oi", "o"}, {"oy", "o"}, {"oa", "ou"},
		{"ie", "i"}, {"ue", "u"}, {"ui", "ui"},
	} {
		if strings.HasPrefix(rem, vg.g) {
			return vg.p, len(vg.g)
		}
	}
	switch w[i] {
	case 'a':
		if long {
			return "ei", 1
		}
		return "a", 1
	case 'e':
		if long {
			return "i", 1
		}
		return "e", 1
	case 'i', 'y':
		if long {
			return "ai", 1
		}
		return "i", 1
	case 'o':
		if long {
			return "ou", 1
		}
		return "luo", 1
	case 'u':
		return "u", 1
	}
	return "e", 1
}

func addNasal(fin string, back bool) string {
	suf := "n"
	if back {
		suf = "ng"
	}
	switch fin {
	case "a", "ai", "ao":
		return "a" + suf
	case "e", "ei":
		return "e" + suf
	case "i":
		return "i" + suf
	case "o", "ou", "luo":
		if back {
			return "ong"
		}
		return "en"
	case "u":
		if back {
			return "ong"
		}
		return "un"
	}
	return fin
}

func codaSyllable(onset string) string {
	switch onset {
	case "b":
		return "bu"
	case "p":
		return "pu"
	case "m":
		return "mu"
	case "f":
		return "fu"
	case "d":
		return "de"
	case "t":
		return "te"
	case "k":
		return "ke"
	case "g":
		return "ge"
	case "l":
		return "er"
	case "s", "si":
		return "si"
	case "z":
		return "zi"
	case "sh":
		return "shi"
	case "ch":
		return "chi"
	case "zh":
		return "zhi"
	case "ks":
		return "ke"
	}
	return ""
}

func composeApproxSyllable(initP, finP string) string {
	if initP == "ks" {
		initP = "s"
	}
	if initP == "si" {
		initP = "s"
	}
	if finP == "luo" {
		if initP == "" {
			return "ao"
		}
		if initP == "b" || initP == "p" || initP == "m" || initP == "f" || initP == "w" {
			return initP + "o"
		}
		return initP + "uo"
	}
	if initP == "" {
		switch finP {
		case "i":
			return "yi"
		case "u":
			return "wu"
		}
		return finP
	}
	if initP == "w" {
		if finP == "i" || finP == "ei" {
			return "wei"
		}
		if finP == "u" {
			return "wu"
		}
	}
	if initP == "j" && finP == "e" {
		return "jie"
	}
	return initP + finP
}
