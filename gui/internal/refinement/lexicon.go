package refinement

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/vfasky/my-ai-audio/gui/internal/phonetics"
)

// MaxRunes is the longest dictation the model steps take: a longer one,
// such as a long recording, is inserted as recognized.
const MaxRunes = maxRetrievalRunes

const (
	maxRetrievalRunes = 8000
	maxRetrievedTerms = 256
	maxRetrievedSpans = 4096
)

// ErrVocabularyLimit declines the whole model step rather than silently
// removing competing terms or truncating the speaker's context.
var ErrVocabularyLimit = errors.New("vocabulary: text or candidates exceed retrieval limits")

type soundKey struct {
	first  string
	length int
}

type indexedTerm struct {
	text       string
	foldedText string
	runes      []rune
	readings   [][]string
	translit   []string
	pinyin     string
	isAllHan   bool
}

// Lexicon is an immutable local index of a vocabulary snapshot. Indexing the
// first folded syllable and length avoids scanning every term at every position,
// without expanding the Cartesian product of polyphonic character readings.
// Construction and lookup belong on a worker, never on the UI thread.
type Lexicon struct {
	terms           []indexedTerm
	byFirstRune     map[rune][2]int32
	firstPosting    []int32
	bySound         map[soundKey][2]int32
	postings        []int32
	lengths         []int
	byTranslit      map[soundKey][2]int32
	translitPosting []int32
	translitLengths []int
}

var lexiconCache struct {
	mu    sync.RWMutex
	terms []string
	lex   *Lexicon
}

func lexiconFor(terms []string) *Lexicon {
	lexiconCache.mu.RLock()
	if lexiconCache.lex != nil && slices.Equal(lexiconCache.terms, terms) {
		l := lexiconCache.lex
		lexiconCache.mu.RUnlock()
		return l
	}
	lexiconCache.mu.RUnlock()

	l := NewLexicon(terms)
	cloned := slices.Clone(terms)
	lexiconCache.mu.Lock()
	lexiconCache.terms = cloned
	lexiconCache.lex = l
	lexiconCache.mu.Unlock()
	return l
}

func NewLexicon(terms []string) *Lexicon {
	l := &Lexicon{
		terms: make([]indexedTerm, 0, len(terms)),
	}
	seen := make(map[string]bool, len(terms))
	buckets := make(map[soundKey][]int32)
	translitBuckets := make(map[soundKey][]int32)
	firstBuckets := make(map[rune][]int32)
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" || seen[term] {
			continue
		}
		seen[term] = true
		rs := []rune(term)
		id := int32(len(l.terms))
		firstBuckets[rs[0]] = append(firstBuckets[rs[0]], id)
		han := allHan(rs)
		t := indexedTerm{text: term, runes: rs, isAllHan: han}
		if !han {
			t.foldedText = foldASCIIWhitespaceLower(term)
			if syls := phonetics.PrimarySyllables(term); len(syls) >= 2 && len(syls) <= 8 {
				t.translit = syls
				t.pinyin = strings.Join(syls, " ")
				first := foldSound(syls[0])
				key := soundKey{first, len(syls)}
				translitBuckets[key] = append(translitBuckets[key], id)
				if !slices.Contains(l.translitLengths, len(syls)) {
					l.translitLengths = append(l.translitLengths, len(syls))
				}
			}
		} else if len(rs) >= 2 {
			t.readings, t.pinyin = phonetics.TermReadings(term)
			var firstFolded []string
			if len(t.readings) > 0 {
				for _, s := range t.readings[0] {
					f := foldSound(s)
					if !slices.Contains(firstFolded, f) {
						firstFolded = append(firstFolded, f)
					}
				}
			}
			for _, first := range firstFolded {
				key := soundKey{first, len(rs)}
				buckets[key] = append(buckets[key], id)
			}
			if !slices.Contains(l.lengths, len(rs)) {
				l.lengths = append(l.lengths, len(rs))
			}
		}
		l.terms = append(l.terms, t)
	}
	slices.SortFunc(l.lengths, func(a, b int) int { return b - a })
	slices.SortFunc(l.translitLengths, func(a, b int) int { return b - a })

	l.byFirstRune = make(map[rune][2]int32, len(firstBuckets))
	l.firstPosting = make([]int32, 0, len(l.terms))
	for ch, ids := range firstBuckets {
		off := int32(len(l.firstPosting))
		l.firstPosting = append(l.firstPosting, ids...)
		l.byFirstRune[ch] = [2]int32{off, int32(len(ids))}
	}

	totalPostings := 0
	for _, ids := range buckets {
		totalPostings += len(ids)
	}
	l.bySound = make(map[soundKey][2]int32, len(buckets))
	l.postings = make([]int32, 0, totalPostings)
	for k, ids := range buckets {
		off := int32(len(l.postings))
		l.postings = append(l.postings, ids...)
		l.bySound[k] = [2]int32{off, int32(len(ids))}
	}

	totalTranslit := 0
	for _, ids := range translitBuckets {
		totalTranslit += len(ids)
	}
	if totalTranslit > 0 {
		l.byTranslit = make(map[soundKey][2]int32, len(translitBuckets))
		l.translitPosting = make([]int32, 0, totalTranslit)
		for k, ids := range translitBuckets {
			off := int32(len(l.translitPosting))
			l.translitPosting = append(l.translitPosting, ids...)
			l.byTranslit[k] = [2]int32{off, int32(len(ids))}
		}
	}
	return l
}

func foldASCIIWhitespaceLower(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// match returns all competitors and all literal terms, including longer terms
// that protect their interior from correction. No proper name is replaced here.
func (l *Lexicon) match(text string) ([]Span, map[string]bool, error) {
	if utf8.RuneCountInString(text) > maxRetrievalRunes {
		return nil, nil, ErrVocabularyLimit
	}
	runes := []rune(text)
	protected := make([]bool, len(runes))
	present := map[string]bool{}
	rIdx := 0
	for bIdx, r := range text {
		if rng, ok := l.byFirstRune[r]; ok {
			tail := text[bIdx:]
			for _, id := range l.firstPosting[rng[0] : rng[0]+rng[1]] {
				term := &l.terms[id]
				if strings.HasPrefix(tail, term.text) {
					present[term.text] = true
					if len(term.runes) >= 2 {
						for j := rIdx; j < rIdx+len(term.runes); j++ {
							protected[j] = true
						}
					}
				}
			}
		}
		rIdx++
	}

	if len(l.lengths) == 0 || len(runes) < 2 {
		return nil, present, nil
	}

	readings := make([][]string, len(runes))
	foldedFirst := make([][]string, len(runes))
	for i, r := range runes {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		rr := cachedRuneReadings(r)
		readings[i] = rr.raw
		foldedFirst[i] = rr.folded
	}

	type rawMatch struct {
		termID int32
		span   Span
	}
	var collected []rawMatch
	var seenBuf [32]int32
	for start := range runes {
		if protected[start] {
			continue
		}
		firsts := foldedFirst[start]
		if len(firsts) == 0 {
			continue
		}
		for _, length := range l.lengths {
			end := start + length
			if end > len(runes) || slices.Contains(protected[start:end], true) {
				continue
			}
			seen := seenBuf[:0]
			var seenMap map[int32]bool
			heard := ""
			for _, first := range firsts {
				rng, ok := l.bySound[soundKey{first, length}]
				if !ok {
					continue
				}
				for _, id := range l.postings[rng[0] : rng[0]+rng[1]] {
					if len(firsts) > 1 {
						if seenMap != nil {
							if seenMap[id] {
								continue
							}
							seenMap[id] = true
						} else if slices.Contains(seen, id) {
							continue
						} else if len(seen) < cap(seenBuf) {
							seen = append(seen, id)
						} else {
							seenMap = make(map[int32]bool, 64)
							for _, prev := range seen {
								seenMap[prev] = true
							}
							seenMap[id] = true
						}
					}
					term := l.terms[id]
					match := soundMatch(readings[start:end], term.readings)
					if match == "" {
						continue
					}
					if len(collected)+1 > maxRetrievedSpans {
						return nil, nil, ErrVocabularyLimit
					}
					if heard == "" {
						heard = string(runes[start:end])
					}
					collected = append(collected, rawMatch{
						termID: id,
						span: Span{
							Candidate: Candidate{
								Heard: heard, Term: term.text, Pinyin: term.pinyin, Match: match,
							},
							Start: start, End: end,
						},
					})
				}
			}
		}
	}
	if len(collected) == 0 {
		return nil, present, nil
	}
	// Preserve exact longest-term, vocabulary-order, occurrence-order contract
	// without allocating len(l.terms) slice headers on every lookup.
	slices.SortFunc(collected, func(a, b rawMatch) int {
		if d := (b.span.End - b.span.Start) - (a.span.End - a.span.Start); d != 0 {
			return d
		}
		if a.termID != b.termID {
			return int(a.termID - b.termID)
		}
		return a.span.Start - b.span.Start
	})
	spans := make([]Span, len(collected))
	for i, m := range collected {
		spans[i] = m.span
	}
	return spans, present, nil
}

// Retrieve queries all terms locally. Only matching Chinese candidates and
// literal terms reach the model. Non-Chinese recognition hints remain available
// for transliteration/case/spacing, which a Han-only pinyin matcher cannot recall.
// Overflow declines the whole operation; it never drops some homophone choices.
func (l *Lexicon) Retrieve(text string, recognitionHints []string) ([]string, error) {
	terms, _, err := l.retrieveWithSpans(text, recognitionHints)
	return terms, err
}

func (l *Lexicon) retrieveWithSpans(text string, recognitionHints []string) ([]string, []Span, error) {
	spans, selected, err := l.match(text)
	if err != nil {
		return nil, nil, err
	}
	for _, s := range spans {
		selected[s.Term] = true
	}
	for _, ts := range l.matchTransliterations(text) {
		selected[ts.Term] = true
	}
	for _, hint := range recognitionHints {
		if !allHan([]rune(hint)) {
			selected[hint] = true
		}
	}
	// Case and spacing matches can retrieve non-Chinese terms outside Top 100.
	folded := foldASCIIWhitespaceLower(text)
	var out []string
	for _, term := range l.terms {
		if selected[term.text] || (!term.isAllHan && term.foldedText != "" && strings.Contains(folded, term.foldedText)) {
			out = append(out, term.text)
			if len(out) > maxRetrievedTerms {
				return nil, nil, ErrVocabularyLimit
			}
		}
	}
	if spans == nil {
		spans = []Span{}
	}
	return out, spans, nil
}

// matchTransliterations recalls non-Han personal vocabulary terms (such as
// "Claude", "Plaud", "Vite", or "Go Voice") when speech recognition wrote them
// as Chinese phonetic transliterations (such as "克劳德", "普劳德", "维特", or "够我四").
func (l *Lexicon) matchTransliterations(text string) []Span {
	if len(l.translitLengths) == 0 || utf8.RuneCountInString(text) > maxRetrievalRunes {
		return nil
	}
	runes := []rune(text)
	if len(runes) < 2 {
		return nil
	}
	folded := foldASCIIWhitespaceLower(text)
	readings := make([][]string, len(runes))
	foldedFirst := make([][]string, len(runes))
	for i, r := range runes {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		rr := cachedRuneReadings(r)
		readings[i] = rr.raw
		foldedFirst[i] = rr.folded
	}

	var out []Span
	for start := range runes {
		firsts := foldedFirst[start]
		if len(firsts) == 0 {
			continue
		}
		for _, length := range l.translitLengths {
			end := start + length
			if end > len(runes) || !allHan(runes[start:end]) {
				continue
			}
			var seen [16]int32
			seenN := 0
			for _, first := range firsts {
				rng, ok := l.byTranslit[soundKey{first, length}]
				if !ok {
					continue
				}
				for _, id := range l.translitPosting[rng[0] : rng[0]+rng[1]] {
					dup := false
					for k := 0; k < seenN; k++ {
						if seen[k] == id {
							dup = true
							break
						}
					}
					if dup {
						continue
					}
					if seenN < len(seen) {
						seen[seenN] = id
						seenN++
					}
					term := &l.terms[id]
					if term.foldedText != "" && strings.Contains(folded, term.foldedText) {
						continue
					}
					if !translitMatches(readings[start:end], term.translit) {
						continue
					}
					out = append(out, Span{
						Candidate: Candidate{
							Heard:  string(runes[start:end]),
							Term:   term.text,
							Pinyin: term.pinyin,
							Match:  "translit",
						},
						Start: start,
						End:   end,
					})
					if len(out) >= maxCandidates {
						return out
					}
				}
			}
		}
	}
	return out
}

func translitMatches(spanReadings [][]string, targetSyls []string) bool {
	if len(spanReadings) != len(targetSyls) || len(targetSyls) == 0 {
		return false
	}
	totalCost := 0.0
	for i, ts := range targetSyls {
		opts := spanReadings[i]
		if len(opts) == 0 {
			return false
		}
		best := 1.0
		for _, hs := range opts {
			if c := phonetics.SyllableCost(hs, ts); c < best {
				best = c
			}
		}
		if best > 0.30 {
			return false
		}
		totalCost += best
	}
	return 1.0-totalCost/float64(len(targetSyls)) >= 0.82
}
