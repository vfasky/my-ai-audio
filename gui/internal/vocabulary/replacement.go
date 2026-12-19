package vocabulary

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// Replacement corrects a misrecognition: From is what speech recognition
// writes, such as 施玉宝, To what the user said, such as 私域宝.
type Replacement struct {
	From      string    `json:"from"`
	To        string    `json:"to"`
	Auto      bool      `json:"auto,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Limits of the replacements.
const (
	maxReplacements = 2000
	maxFromLength   = 64  // runes
	maxToLength     = 256 // bytes
)

// Why a replacement was refused.
var (
	ErrInvalidReplacement = errors.New("invalid replacement")
	ErrReplacementIsTerm  = errors.New("replacement source is a term")
	ErrReplacementTaken   = errors.New("replacement source exists")
)

// PutReplacement saves r in place of the replacement of previous, which an
// edit may change, or as a new one when previous is empty.
func (s *Store) PutReplacement(previous string, r Replacement) error {
	r.From = strings.Join(strings.Fields(r.From), " ")
	r.To = strings.TrimSpace(r.To)
	from := Normalize(r.From)
	switch {
	case from == "" || r.To == "" || from == Normalize(r.To),
		!utf8.ValidString(r.From) || !utf8.ValidString(r.To),
		utf8.RuneCountInString(r.From) > maxFromLength || len(r.To) > maxToLength:
		return ErrInvalidReplacement
	}
	for _, t := range s.Terms {
		if t.NormalizedTerm == from {
			return ErrReplacementIsTerm
		}
	}
	at := -1
	for i, v := range s.Replacements {
		switch n := Normalize(v.From); {
		case previous != "" && n == Normalize(previous):
			at = i
		case n == from:
			return ErrReplacementTaken
		}
	}
	if at >= 0 {
		r.CreatedAt = s.Replacements[at].CreatedAt
		s.Replacements[at] = r
		s.replIndex = nil
		return nil
	}
	if len(s.Replacements) >= maxReplacements {
		return ErrInvalidReplacement
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	s.Replacements = append(s.Replacements, r)
	s.replIndex = nil
	return nil
}

// DeleteReplacement removes the replacement of from.
func (s *Store) DeleteReplacement(from string) {
	s.Replacements = slices.DeleteFunc(s.Replacements, func(r Replacement) bool { return Normalize(r.From) == Normalize(from) })
	s.replIndex = nil
}

// LearnCorrection records a user correction from a dictated span to its
// intended wording. Case-only fixes (such as "openai" -> "OpenAI") are stored
// as preferred vocabulary terms; wording fixes unlearn any automatic mistake of
// the source and upsert a fixed replacement rule.
func (s *Store) LearnCorrection(from, to string) error {
	from = strings.Join(strings.Fields(from), " ")
	to = strings.TrimSpace(to)
	normFrom := Normalize(from)
	normTo := Normalize(to)
	switch {
	case normFrom == "" || to == "" || from == to,
		!utf8.ValidString(from) || !utf8.ValidString(to),
		utf8.RuneCountInString(from) > maxFromLength || len(to) > maxToLength:
		return ErrInvalidReplacement
	case normFrom == normTo:
		s.Ignored = slices.DeleteFunc(s.Ignored, func(k string) bool { return k == normTo })
		return s.Put(Term{Term: to, Source: "correction", Weight: 60}, false)
	}
	s.Unlearn([]string{from})
	if parts := strings.Fields(from); len(parts) > 1 {
		for _, p := range parts {
			key := Normalize(p)
			if key != "" && !containsWord(normTo, key) {
				for _, t := range s.Terms {
					if t.NormalizedTerm == key && t.Source == "auto" && !t.Locked {
						s.Unlearn([]string{p})
						break
					}
				}
			}
		}
	}
	s.Ignored = slices.DeleteFunc(s.Ignored, func(k string) bool { return k == normTo })
	prev := ""
	for _, r := range s.Replacements {
		if Normalize(r.From) == normFrom {
			prev = r.From
			break
		}
	}
	return s.PutReplacement(prev, Replacement{From: from, To: to})
}

// ReplaceSpan replaces a selected rune range (or an edited substring/neighbor
// match of from around that range) in text with to. When replaceAll is true and
// from differs from to beyond casing, other matching occurrences in text are
// updated with the same replacement rule as well.
func ReplaceSpan(text string, startRune, endRune int, from, to string, replaceAll bool) (next string, resolvedFrom string, changed bool) {
	to = strings.TrimSpace(to)
	if text == "" || to == "" {
		return text, "", false
	}
	rs := []rune(text)
	trimmedFrom := strings.TrimSpace(from)

	sIdx, eIdx, ok := resolveRuneSpan(rs, startRune, endRune, trimmedFrom)
	if !ok {
		return text, "", false
	}
	actualSpan := string(rs[sIdx:eIdx])
	if trimmedFrom != "" {
		resolvedFrom = strings.Join(strings.Fields(trimmedFrom), " ")
	} else {
		resolvedFrom = strings.Join(strings.Fields(actualSpan), " ")
	}

	prefix := string(rs[:sIdx])
	suffix := string(rs[eIdx:])
	if replaceAll && resolvedFrom != "" && Normalize(resolvedFrom) != Normalize(to) {
		tmp := Store{Replacements: []Replacement{{From: resolvedFrom, To: to}}}
		prefix = tmp.Correct(prefix)
		suffix = tmp.Correct(suffix)
	}
	next = prefix + to + suffix
	return next, resolvedFrom, next != text
}

func resolveRuneSpan(rs []rune, startRune, endRune int, from string) (int, int, bool) {
	hasBounds := startRune >= 0 && startRune < endRune && endRune <= len(rs)
	fromRunes := []rune(from)
	if len(fromRunes) == 0 {
		return startRune, endRune, hasBounds
	}
	if hasBounds {
		if runesEqualFold(rs[startRune:endRune], fromRunes) ||
			Normalize(string(rs[startRune:endRune])) == Normalize(from) {
			return startRune, endRune, true
		}
		// User trimmed an over-merged token inside the selected span.
		if sub := indexRunesFold(rs[startRune:endRune], fromRunes); sub >= 0 {
			return startRune + sub, startRune + sub + len(fromRunes), true
		}
	}
	// User expanded or edited from across neighboring characters: pick the
	// occurrence in text overlapping or closest to startRune.
	bestStart := -1
	bestDist := len(rs) + 1
	anchor := max(0, startRune)
	for i := 0; i+len(fromRunes) <= len(rs); i++ {
		if !runesEqualFold(rs[i:i+len(fromRunes)], fromRunes) {
			continue
		}
		dist := i - anchor
		if dist < 0 {
			dist = -dist
		}
		if hasBounds && i <= startRune && i+len(fromRunes) >= endRune {
			return i, i + len(fromRunes), true
		}
		if dist < bestDist {
			bestDist = dist
			bestStart = i
		}
	}
	if bestStart >= 0 {
		return bestStart, bestStart + len(fromRunes), true
	}
	return 0, 0, false
}

func runesEqualFold(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && unicode.ToLower(a[i]) != unicode.ToLower(b[i]) {
			return false
		}
	}
	return true
}

func indexRunesFold(haystack, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return -1
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if runesEqualFold(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

// maxPasses bounds how often Correct applies the replacements again to
// what an earlier pass produced.
const maxPasses = 8

// Correct applies the replacements to text until nothing changes, so that
// what one rule writes next to the dictation is corrected by another
// (公寓托客 becomes 公域托客, then 公域拓客). A later pass never matches
// inside text that replacements wrote entirely, so a target that contains
// its source, as Go Voice for go, is written once, and rules that undo each
// other stop. Within a pass the longest source wins where several start at
// the same place. Letters compare without case, and a source that starts
// or ends with an ASCII letter or digit only matches a whole word, so that
// "go" leaves "google" alone.
func (s *Store) Correct(text string) string {
	return s.correct(text, false)
}

// CorrectSegmented also recognizes Chinese rule sources separated by horizontal
// whitespace, at complete word boundaries. Call on a worker: it may load Jieba.
func (s *Store) CorrectSegmented(text string) string {
	return s.correct(text, true)
}

func (s *Store) replacementIndex() map[rune][]Replacement {
	ptr := unsafe.SliceData(s.Replacements)
	if s.replIndex != nil && s.replLen == len(s.Replacements) && s.replPtr == ptr {
		return s.replIndex
	}
	byFirst := make(map[rune][]Replacement, len(s.Replacements))
	for _, r := range s.Replacements {
		first, _ := utf8.DecodeRuneInString(r.From)
		first = unicode.ToLower(first)
		byFirst[first] = append(byFirst[first], r)
	}
	for _, rs := range byFirst {
		sort.SliceStable(rs, func(i, j int) bool { return len(rs[i].From) > len(rs[j].From) })
	}
	s.replIndex = byFirst
	s.replPtr = ptr
	s.replLen = len(s.Replacements)
	return byFirst
}

func (s *Store) correct(text string, segmented bool) string {
	if text == "" || len(s.Replacements) == 0 {
		return text
	}
	byFirst := s.replacementIndex()
	var written []bool // nil stands for all false until the first replacement writes bytes
	for range maxPasses {
		next, nextWritten := correctOnce(text, written, byFirst)
		if segmented && s.NeedsSegmentation(next) {
			if nextWritten == nil {
				nextWritten = make([]bool, len(next))
			}
			next, nextWritten = s.correctSpaced(next, nextWritten, byFirst)
		}
		if next == text {
			break
		}
		text, written = next, nextWritten
	}
	return text
}

func hasUnwrittenByte(written []bool, start, end int) bool {
	if written == nil {
		return start < end
	}
	return slices.Contains(written[start:end], false)
}

// correctOnce applies the replacements to text in one pass, skipping
// matches whose every byte a replacement wrote, and returns the text and
// which of its bytes replacements wrote. When nothing matches, it returns text
// unchanged with zero heap allocations.
func correctOnce(text string, written []bool, byFirst map[rune][]Replacement) (string, []bool) {
	var b strings.Builder
	var out []bool
	changed := false
	for i := 0; i < len(text); {
		c, size := utf8.DecodeRuneInString(text[i:])
		rules := byFirst[unicode.ToLower(c)]
		replaced := false
		for _, r := range rules {
			end := i + len(r.From)
			if end > len(text) || !strings.EqualFold(text[i:end], r.From) || !wordEdge(text, i, end, r.From) || selfExpansion(text, i, r) || !hasUnwrittenByte(written, i, end) {
				continue
			}
			if !changed {
				changed = true
				b.Grow(len(text) + len(r.To))
				b.WriteString(text[:i])
				out = make([]bool, i, len(text)+len(r.To))
				if written != nil {
					copy(out, written[:i])
				}
			}
			b.WriteString(r.To)
			for range len(r.To) {
				out = append(out, true)
			}
			i, replaced = end, true
			break
		}
		if !replaced {
			if changed {
				b.WriteString(text[i : i+size])
				if written != nil {
					out = append(out, written[i:i+size]...)
				} else {
					for range size {
						out = append(out, false)
					}
				}
			}
			i += size
		}
	}
	if !changed {
		return text, written
	}
	return b.String(), out
}

// selfExpansion recognizes a rule's own longer target around its source. Live
// correction and final correction run separately, so byte ownership alone cannot
// stop an already correct "Go Voice" expanding again under go -> Go Voice.
// This affects only this rule; an explicitly configured rule for the target can
// still match it, and cycles between different words retain their old behavior.
func selfExpansion(text string, start int, rule Replacement) bool {
	if len(rule.To) <= len(rule.From) {
		return false
	}
	for offset := range rule.To {
		end := offset + len(rule.From)
		if end > len(rule.To) || !strings.EqualFold(rule.To[offset:end], rule.From) {
			continue
		}
		from, to := start-offset, start-offset+len(rule.To)
		if from >= 0 && to <= len(text) && strings.EqualFold(text[from:to], rule.To) && wordEdge(text, from, to, rule.To) {
			return true
		}
	}
	return false
}

// wordEdge reports whether text[start:end], a match of from, does not cut
// an ASCII word at an edge where from has an ASCII letter or digit.
func wordEdge(text string, start, end int, from string) bool {
	if first, _ := utf8.DecodeRuneInString(from); asciiWord(first) && start > 0 {
		if before, _ := utf8.DecodeLastRuneInString(text[:start]); asciiWord(before) {
			return false
		}
	}
	if last, _ := utf8.DecodeLastRuneInString(from); asciiWord(last) && end < len(text) {
		if after, _ := utf8.DecodeRuneInString(text[end:]); asciiWord(after) {
			return false
		}
	}
	return true
}

func asciiWord(r rune) bool {
	return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
