// Package phonetics provides phrase-level polyphone disambiguation, weighted
// acoustic syllable distance, English transliteration mapping, and SymSpell
// fuzzy indexing for vocabulary retrieval and post-edit learning.
package phonetics

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

//go:embed data/phrases.tsv.gz data/manifest.json
var embeddedData embed.FS

var pinyinArgs = func() pinyin.Args {
	a := pinyin.NewArgs()
	a.Heteronym = true
	return a
}()

type runeEntry struct {
	raw    []string
	folded []string
}

var runeCache struct {
	mu    sync.RWMutex
	table map[rune]runeEntry
}

// RuneReadings returns deduplicated tone-free readings for a Han character.
func RuneReadings(r rune) []string {
	return cachedRune(r).raw
}

// RuneFoldedReadings returns deduplicated folded readings for a Han character.
func RuneFoldedReadings(r rune) []string {
	return cachedRune(r).folded
}

func cachedRune(r rune) runeEntry {
	runeCache.mu.RLock()
	if runeCache.table != nil {
		if v, ok := runeCache.table[r]; ok {
			runeCache.mu.RUnlock()
			return v
		}
	}
	runeCache.mu.RUnlock()

	raw := pinyin.SinglePinyin(r, pinyinArgs)
	var dedup, folded []string
	if len(raw) > 0 {
		dedup = make([]string, 0, len(raw))
		folded = make([]string, 0, len(raw))
		for _, s := range raw {
			if !slices.Contains(dedup, s) {
				dedup = append(dedup, s)
			}
			f := FoldSound(s)
			if !slices.Contains(folded, f) {
				folded = append(folded, f)
			}
		}
	}
	entry := runeEntry{raw: dedup, folded: folded}

	runeCache.mu.Lock()
	if runeCache.table == nil {
		runeCache.table = make(map[rune]runeEntry, 4096)
	}
	runeCache.table[r] = entry
	runeCache.mu.Unlock()
	return entry
}

// FoldSound merges commonly confused Mandarin initials and finals:
// z/zh, c/ch, s/sh, n/l, and -an/-ang, -en/-eng, -in/-ing.
func FoldSound(s string) string {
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

type phraseDict struct {
	entries map[string][]string
	maxLen  int
}

var loadPhraseDict = sync.OnceValues(func() (*phraseDict, error) {
	mb, err := embeddedData.ReadFile("data/manifest.json")
	if err != nil {
		return nil, err
	}
	var m struct {
		Version      int    `json:"version"`
		OutputSHA256 string `json:"output_sha256"`
		Phrases      int    `json:"phrases"`
	}
	if err := json.Unmarshal(mb, &m); err != nil || m.Version != 1 || m.Phrases <= 0 {
		return nil, errors.New("phonetics: invalid phrase manifest")
	}
	blob, err := embeddedData.ReadFile("data/phrases.tsv.gz")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(blob)
	if hex.EncodeToString(sum[:]) != m.OutputSHA256 {
		return nil, errors.New("phonetics: phrase digest mismatch")
	}
	zr, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	sc := bufio.NewScanner(&io.LimitedReader{R: zr, N: 8*1024*1024 + 1})
	entries := make(map[string][]string, m.Phrases)
	intern := make(map[string]string, 512)
	maxLen := 2
	for sc.Scan() {
		line := sc.Text()
		tab := strings.IndexByte(line, '\t')
		if tab <= 0 {
			return nil, errors.New("phonetics: malformed phrase row")
		}
		term := line[:tab]
		fields := strings.Fields(line[tab+1:])
		if len(fields) < 2 {
			return nil, errors.New("phonetics: invalid syllable count")
		}
		syls := make([]string, len(fields))
		for i, f := range fields {
			if s, ok := intern[f]; ok {
				syls[i] = s
			} else {
				intern[f] = f
				syls[i] = f
			}
		}
		entries[term] = syls
		if len(syls) > maxLen {
			maxLen = len(syls)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(entries) != m.Phrases {
		return nil, errors.New("phonetics: phrase count mismatch")
	}
	return &phraseDict{entries: entries, maxLen: maxLen}, nil
})

// Warmup preloads the embedded phrase dictionary.
func Warmup() error {
	_, err := loadPhraseDict()
	return err
}

// PhraseLookup returns the exact compiled syllable sequence of a known
// polyphonic phrase, if present.
func PhraseLookup(phrase string) ([]string, bool) {
	d, err := loadPhraseDict()
	if err != nil || d == nil {
		return nil, false
	}
	s, ok := d.entries[phrase]
	return s, ok
}

// TermReadings returns per-character readings for a Han term, using longest-match
// phrase disambiguation to resolve polyphonic words (such as 银行 -> yin hang,
// 行业 -> hang ye, 重庆 -> chong qing, 调优 -> tiao you) while preserving full
// heteronym sets on uncovered single characters.
func TermReadings(term string) ([][]string, string) {
	runes := []rune(term)
	if len(runes) == 0 {
		return nil, ""
	}
	readings := make([][]string, len(runes))
	spelled := make([]string, 0, len(runes))
	d, _ := loadPhraseDict()

	for i := 0; i < len(runes); {
		if !unicode.Is(unicode.Han, runes[i]) {
			i++
			continue
		}
		matched := 0
		if d != nil && len(runes)-i >= 2 {
			hi := min(d.maxLen, len(runes)-i)
			for l := hi; l >= 2; l-- {
				if !allHan(runes[i : i+l]) {
					continue
				}
				if syls, ok := d.entries[string(runes[i:i+l])]; ok && len(syls) == l {
					for k := 0; k < l; k++ {
						readings[i+k] = []string{syls[k]}
						spelled = append(spelled, syls[k])
					}
					matched = l
					break
				}
			}
		}
		if matched > 0 {
			i += matched
			continue
		}
		rr := cachedRune(runes[i]).raw
		readings[i] = rr
		if len(rr) > 0 {
			spelled = append(spelled, rr[0])
		}
		i++
	}
	return readings, strings.Join(spelled, " ")
}

// PrimarySyllables converts any Chinese, English, or mixed text into a unified
// sequence of lowercase Mandarin-like syllables for phonetic comparison.
func PrimarySyllables(text string) []string {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var out []string
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.Is(unicode.Han, r):
			end := i + 1
			for end < len(runes) && unicode.Is(unicode.Han, runes[end]) {
				end++
			}
			rds, _ := TermReadings(string(runes[i:end]))
			for _, rd := range rds {
				if len(rd) > 0 {
					out = append(out, rd[0])
				}
			}
			i = end
		case isASCIIAlpha(r):
			end := i + 1
			for end < len(runes) && isASCIIAlpha(runes[end]) {
				end++
			}
			out = append(out, EnglishSyllables(string(runes[i:end]))...)
			i = end
		case unicode.IsDigit(r):
			if s := digitSyllable(r); s != "" {
				out = append(out, s)
			}
			i++
		default:
			i++
		}
	}
	return out
}

// PhoneticKey encodes Chinese, English, or mixed text into a compact folded
// syllable key (such as "kenaode" for both "Claude" and "克劳德") suitable for
// SymSpell symmetric-delete indexing.
func PhoneticKey(text string) string {
	syls := PrimarySyllables(text)
	if len(syls) == 0 {
		return ""
	}
	var b strings.Builder
	for _, s := range syls {
		b.WriteString(FoldSound(s))
	}
	return b.String()
}

func isASCIIAlpha(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func digitSyllable(r rune) string {
	switch r {
	case '0':
		return "ling"
	case '1':
		return "yi"
	case '2':
		return "er"
	case '3':
		return "san"
	case '4':
		return "si"
	case '5':
		return "wu"
	case '6':
		return "liu"
	case '7':
		return "qi"
	case '8':
		return "ba"
	case '9':
		return "jiu"
	}
	return ""
}

func allHan(rs []rune) bool {
	for _, r := range rs {
		if !unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return true
}
