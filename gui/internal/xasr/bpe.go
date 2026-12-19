package xasr

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const wordBoundaryRune = '\u2581' // SentencePiece '▁'

func isCJKRune(r rune) bool {
	return (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF)
}

var cjkPunctSet = func() map[rune]struct{} {
	m := make(map[rune]struct{})
	for _, r := range "，。！？；：、（）《》〈〉【】「」『』“”‘’" {
		m[r] = struct{}{}
	}
	return m
}()

var asciiPunctSet = func() map[rune]struct{} {
	m := make(map[rune]struct{})
	for _, r := range ",.!?;:%)]}" {
		m[r] = struct{}{}
	}
	return m
}()

func isCJKish(r rune) bool {
	if isCJKRune(r) {
		return true
	}
	_, ok := cjkPunctSet[r]
	return ok
}

// NormalizeCJK removes BPE token spaces between adjacent CJK glyphs/punctuation
// and spaces immediately before ASCII closing punctuation, while preserving
// spaces between Latin words and around English terms embedded in Chinese.
func NormalizeCJK(text string) string {
	if text == "" {
		return ""
	}
	runes := []rune(text)
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == ' ' {
			var prev rune
			hasPrev := len(out) > 0
			if hasPrev {
				prev = out[len(out)-1]
			}
			j := i + 1
			for j < len(runes) && runes[j] == ' ' {
				j++
			}
			var next rune
			hasNext := j < len(runes)
			if hasNext {
				next = runes[j]
			}
			_, nextASCIIPunct := asciiPunctSet[next]
			dropASCII := hasNext && nextASCIIPunct
			dropCJK := hasPrev && hasNext && isCJKish(prev) && isCJKish(next)
			if dropASCII || dropCJK {
				continue
			}
		}
		out = append(out, r)
	}
	return strings.TrimSpace(string(out))
}

// EnsureFinalPunct appends a closing period ('。' after CJK, '.' after Latin or
// digits) when the finalized utterance does not already end in punctuation.
// X-ASR's streaming transducer delays sentence-final punctuation until the next
// sentence starts, so the final sentence of a PTT utterance needs closing.
func EnsureFinalPunct(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	if _, ok := cjkPunctSet[last]; ok {
		return text
	}
	if _, ok := asciiPunctSet[last]; ok {
		return text
	}
	if unicode.IsPunct(last) {
		return text
	}
	if isCJKRune(last) {
		return text + "。"
	}
	if unicode.IsLetter(last) || unicode.IsDigit(last) {
		return text + "."
	}
	return text
}

// GenerateBPEVocab builds an augmented SentencePiece-compatible bpe.vocab from
// X-ASR's tokens.txt so sherpa-onnx can tokenize both English BPE hotwords and
// CJK characters (which X-ASR stores exclusively as ▁-prefixed pieces).
func GenerateBPEVocab(tokensContent string) (string, error) {
	lines := strings.Split(tokensContent, "\n")
	rows := make([]string, 0, len(lines)+4096)
	have := make(map[string]struct{}, len(lines))
	bareCJK := make(map[rune]struct{}, 4096)
	wbStr := string(wordBoundaryRune)

	for _, raw := range lines {
		ln := strings.TrimRight(raw, "\r")
		if ln == "" {
			continue
		}
		idx := strings.LastIndexByte(ln, ' ')
		if idx <= 0 {
			continue
		}
		piece := ln[:idx]
		id, err := strconv.Atoi(strings.TrimSpace(ln[idx+1:]))
		if err != nil {
			continue
		}
		rows = append(rows, fmt.Sprintf("%s\t%d", piece, -id))
		have[piece] = struct{}{}

		runes := []rune(piece)
		if len(runes) == 2 && runes[0] == wordBoundaryRune && isCJKRune(runes[1]) {
			bareCJK[runes[1]] = struct{}{}
		}
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("xasr: tokens.txt produced no valid BPE entries")
	}

	if _, ok := have[wbStr]; !ok {
		rows = append(rows, wbStr+"\t-1")
	}
	cjkList := make([]rune, 0, len(bareCJK))
	for r := range bareCJK {
		cjkList = append(cjkList, r)
	}
	sort.Slice(cjkList, func(i, j int) bool { return cjkList[i] < cjkList[j] })
	for _, r := range cjkList {
		s := string(r)
		if _, ok := have[s]; !ok {
			rows = append(rows, s+"\t-999999")
		}
	}
	return strings.Join(rows, "\n") + "\n", nil
}

// EnsureBPEVocab ensures bpe.vocab exists in tierDir, generating it atomically
// from tokens.txt if absent.
func EnsureBPEVocab(tierDir string) (string, error) {
	vocabPath := filepath.Join(tierDir, "bpe.vocab")
	if info, err := os.Stat(vocabPath); err == nil && info.Mode().IsRegular() && info.Size() > 1024 {
		return vocabPath, nil
	}
	tokensBytes, err := os.ReadFile(filepath.Join(tierDir, "tokens.txt"))
	if err != nil {
		return "", err
	}
	vocabContent, err := GenerateBPEVocab(string(tokensBytes))
	if err != nil {
		return "", err
	}
	tmp := vocabPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(vocabContent), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, vocabPath); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return vocabPath, nil
}

// spaceCJK surrounds each CJK character with spaces so sherpa-onnx's BPE
// hotword tokenizer maps every CJK char to its ▁X piece while leaving English
// subwords intact.
func spaceCJK(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		if isCJKRune(r) {
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func capitalizeFirstASCII(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	if r >= 'a' && r <= 'z' {
		return string(r-'a'+'A') + s[size:]
	}
	return s
}

// FormatHotwords prepares up to maxTerms personal vocabulary phrases for
// SherpaOnnxCreateOnlineStreamWithHotwords. Note that sherpa-onnx replaces '/'
// with '\n' before parsing lines, so '/' is stripped from terms.
func FormatHotwords(terms []string, maxTerms int) string {
	if maxTerms <= 0 || len(terms) == 0 {
		return ""
	}
	var lines []string
	seen := make(map[string]struct{}, maxTerms*2)
	count := 0
	for _, raw := range terms {
		if count >= maxTerms {
			break
		}
		term := strings.Map(func(r rune) rune {
			if r == '/' || r == '\r' || r == '\n' || r == '\t' || unicode.IsControl(r) {
				return ' '
			}
			return r
		}, raw)
		term = strings.Join(strings.Fields(term), " ")
		if term == "" || strings.HasPrefix(term, "#") {
			continue
		}
		// Skip 1-character or 2-character pure ASCII terms to prevent over-biasing.
		hasCJK := false
		for _, r := range term {
			if isCJKRune(r) {
				hasCJK = true
				break
			}
		}
		if !hasCJK && utf8.RuneCountInString(term) < 3 {
			continue
		}
		if hasCJK && utf8.RuneCountInString(term) < 2 {
			continue
		}

		count++
		if hasCJK {
			line := spaceCJK(term) + " :3"
			if _, dup := seen[line]; !dup {
				seen[line] = struct{}{}
				lines = append(lines, line)
			}
			continue
		}
		// For pure-English terms, also emit a capitalized-first variant because
		// X-ASR's BPE vocabulary often encodes proper nouns only with leading caps.
		variants := []string{term}
		if capTerm := capitalizeFirstASCII(term); capTerm != term {
			variants = append(variants, capTerm)
		}
		for _, v := range variants {
			line := spaceCJK(v) + " :2.2"
			if _, dup := seen[line]; !dup {
				seen[line] = struct{}{}
				lines = append(lines, line)
			}
		}
	}
	return strings.Join(lines, "\n")
}
