package refinement

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
)

const maxPublicOptions = 8
const maxPublicCandidates = 96

// EditExample is a historical (Before -> After) user edit retrieved via BM25
// to align formatting, punctuation, spacing, and phrasing with user habits.
type EditExample struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// Evidence keeps public suggestions separate from personal terms throughout
// Jev and refinement. Public words must never acquire personal protection.
type Evidence struct {
	Personal      []string
	Public        []Span
	Text          string
	AppStyle      string
	Examples      []EditExample
	tokens        []segmentation.Token
	personalSpans []Span
}

// Tokens returns the cached word segmentation when text equals Evidence.Text,
// avoiding repeated segmentation passes across PrepareEvidence, Jev and Refine.
func (e Evidence) Tokens(text string) ([]segmentation.Token, error) {
	if text == e.Text && len(e.tokens) > 0 {
		return e.tokens, nil
	}
	return segmentation.Cut(text, e.Personal...)
}

// Spans recomputes personal matches when text changed, and only keeps public
// matches whose exact occurrence is still unchanged after Jev.
func (e Evidence) Spans(text string) []Span {
	var out []Span
	if text == e.Text && e.personalSpans != nil {
		out = slices.Clone(e.personalSpans)
	} else {
		out = Spans(text, e.Personal)
	}
	if len(e.Public) == 0 || utf8.RuneCountInString(text) != utf8.RuneCountInString(e.Text) {
		return out
	}
	runes := []rune(text)
	for _, s := range e.Public {
		if s.Start < 0 || s.End > len(runes) || s.Start >= s.End || string(runes[s.Start:s.End]) != s.Heard {
			continue
		}
		// A public choice cannot replace an explicit personal spelling, even
		// after a previous choice introduced that spelling elsewhere.
		if protectedAt(runes, e.Personal, s.Start, s.End) {
			continue
		}
		if slices.ContainsFunc(out, func(p Span) bool { return p.Start == s.Start && p.End == s.End && p.Term == s.Term }) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func protectedAt(text []rune, personal []string, start, end int) bool {
	for _, term := range personal {
		tr := []rune(term)
		if len(tr) < 2 {
			continue
		}
		for at := max(0, start-len(tr)+1); at < end && at+len(tr) <= len(text); at++ {
			if slices.Equal(text[at:at+len(tr)], tr) {
				return true
			}
		}
	}
	return false
}

// PrepareEvidence runs entirely on the worker. Personal competitors stay
// complete; public lists provide a bounded frequency-ranked shortlist.
func PrepareEvidence(ctx context.Context, text string, allTerms, hints []string, packs wordlists.Config) (Evidence, error) {
	if err := ctx.Err(); err != nil {
		return Evidence{}, err
	}
	terms, pSpans, err := lexiconFor(allTerms).retrieveWithSpans(text, hints)
	if err != nil {
		return Evidence{}, err
	}
	e := Evidence{Personal: terms, Text: text, personalSpans: pSpans}
	if packs.BaseDisabled && packs.ITDisabled {
		if len(terms) > 0 && utf8.RuneCountInString(text) <= maxRetrievalRunes {
			e.tokens, _ = segmentation.Cut(text, terms...)
		}
		return e, nil
	}
	index, err := publicDictionary()
	if err != nil {
		return e, err
	}
	tokens, err := segmentation.Cut(text, terms...)
	if err != nil {
		return e, err
	}
	e.tokens = tokens
	e.Public, err = index.candidates(ctx, text, terms, tokens, packs)
	return e, err
}

type sourceRange struct {
	source string
	start  int
	end    int
}

type publicIndex struct {
	entries  []wordlists.Entry
	bySound  map[soundKey][2]int32
	postings []int32
	sources  []sourceRange
}

var publicDictionary = sync.OnceValues(func() (*publicIndex, error) {
	entries, err := wordlists.Load()
	if err != nil {
		return nil, err
	}
	return newPublicIndex(entries), nil
})

func isEntriesSorted(entries []wordlists.Entry) bool {
	for i := 1; i < len(entries); i++ {
		prev, cur := entries[i-1], entries[i]
		if prev.Source > cur.Source || (prev.Source == cur.Source && prev.Term > cur.Term) {
			return false
		}
	}
	return true
}

func newPublicIndex(entries []wordlists.Entry) *publicIndex {
	if !isEntriesSorted(entries) {
		entries = slices.Clone(entries)
		slices.SortFunc(entries, func(a, b wordlists.Entry) int {
			if a.Source != b.Source {
				return strings.Compare(a.Source, b.Source)
			}
			return strings.Compare(a.Term, b.Term)
		})
	}

	buckets := make(map[soundKey][]int32, 3072)
	var sources []sourceRange
	for i, entry := range entries {
		if len(sources) == 0 || sources[len(sources)-1].source != entry.Source {
			sources = append(sources, sourceRange{source: entry.Source, start: i, end: i + 1})
		} else {
			sources[len(sources)-1].end = i + 1
		}
		for _, first := range entry.Readings[0] {
			key := soundKey{first, len(entry.Readings)}
			buckets[key] = append(buckets[key], int32(i))
		}
	}

	totalPostings := 0
	for _, ids := range buckets {
		totalPostings += len(ids)
	}
	bySound := make(map[soundKey][2]int32, len(buckets))
	postings := make([]int32, 0, totalPostings)
	for k, ids := range buckets {
		off := int32(len(postings))
		postings = append(postings, ids...)
		bySound[k] = [2]int32{off, int32(len(ids))}
	}
	return &publicIndex{
		entries:  entries,
		bySound:  bySound,
		postings: postings,
		sources:  sources,
	}
}

func (index *publicIndex) lookupFrequency(source, term string) int {
	for _, sr := range index.sources {
		if sr.source != source {
			continue
		}
		sub := index.entries[sr.start:sr.end]
		i := sort.Search(len(sub), func(k int) bool {
			return sub[k].Term >= term
		})
		if i < len(sub) && sub[i].Term == term {
			return sub[i].Frequency
		}
		return 0
	}
	return 0
}

// IsCommonBaseWord reports whether term is a high-frequency ordinary Chinese
// word in the base corpus, which requires sentence context rather than becoming
// an unconditional string replacement rule.
func IsCommonBaseWord(term string) bool {
	index, err := publicDictionary()
	if err != nil || index == nil {
		return false
	}
	return index.lookupFrequency("base", strings.TrimSpace(term)) >= 300
}

func (index *publicIndex) candidates(ctx context.Context, text string, personal []string, tokens []segmentation.Token, packs wordlists.Config) ([]Span, error) {
	runes := []rune(text)
	if len(runes) > maxRetrievalRunes {
		return nil, ErrVocabularyLimit
	}
	boundaries := make([]bool, len(runes)+1)
	tokenEndAt := make([]int, len(runes)+1)
	for _, token := range tokens {
		boundaries[token.Start], boundaries[token.End] = true, true
		tokenEndAt[token.Start] = token.End
	}
	readings := make([][]string, len(runes))
	for i, r := range runes {
		if unicode.Is(unicode.Han, r) {
			readings[i] = runePinyin(r)
		}
	}

	personalRunes := make([][]rune, 0, len(personal))
	for _, term := range personal {
		if tr := []rune(term); len(tr) >= 2 {
			personalRunes = append(personalRunes, tr)
		}
	}
	isProtected := func(start, end int) bool {
		for _, tr := range personalRunes {
			for at := max(0, start-len(tr)+1); at < end && at+len(tr) <= len(runes); at++ {
				if slices.Equal(runes[at:at+len(tr)], tr) {
					return true
				}
			}
		}
		return false
	}

	var out []Span
	var spelledBuf [8]string
	var options []Span
	for start := range runes {
		if start%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if !boundaries[start] || len(readings[start]) == 0 {
			continue
		}
		for length := 8; length >= 2; length-- {
			end := start + length
			if end > len(runes) || !boundaries[end] || !allHan(runes[start:end]) || isProtected(start, end) {
				continue
			}
			heard := string(runes[start:end])
			boundary := "words"
			if tokenEndAt[start] == end {
				boundary = "word"
			}
			baseFreq, baseFreqKnown := 0, false
			itFreq, itFreqKnown := 0, false
			freqOfHeard := func(src string) int {
				switch src {
				case "base":
					if !baseFreqKnown {
						baseFreq, baseFreqKnown = index.lookupFrequency("base", heard), true
					}
					return baseFreq
				case "it":
					if !itFreqKnown {
						itFreq, itFreqKnown = index.lookupFrequency("it", heard), true
					}
					return itFreq
				default:
					return index.lookupFrequency(src, heard)
				}
			}

			options = options[:0]
			var seen map[string]int
			for _, first := range readings[start] {
				rng, ok := index.bySound[soundKey{first, length}]
				if !ok {
					continue
				}
				for _, id := range index.postings[rng[0] : rng[0]+rng[1]] {
					entry := index.entries[id]
					if !packs.Enabled(entry.Source) || entry.Term == heard {
						continue
					}
					// Compare frequencies only within this source. An ordinary
					// known word is not protected, but lower-frequency alternatives
					// from the same corpus do not create new correction work.
					if freqOfHeard(entry.Source) >= entry.Frequency {
						continue
					}
					matched := true
					for i, p := range entry.Readings {
						found := ""
						for _, reading := range p {
							if slices.Contains(readings[start+i], reading) {
								found = reading
								break
							}
						}
						if found == "" {
							matched = false
							break
						}
						spelledBuf[i] = found
					}
					if !matched {
						continue
					}
					s := Span{
						Candidate: Candidate{
							Heard:    heard,
							Term:     entry.Term,
							Pinyin:   strings.Join(spelledBuf[:length], " "),
							Match:    "same",
							Source:   entry.Source,
							Rank:     entry.Rank,
							Boundary: boundary,
						},
						Start: start,
						End:   end,
					}
					if len(readings[start]) > 1 || len(options) > 0 {
						if seen == nil {
							seen = make(map[string]int, 16)
							for idx, prev := range options {
								seen[prev.Term] = idx
							}
						}
						if at, ok := seen[entry.Term]; ok {
							if publicOrder(s, options[at]) < 0 {
								options[at] = s
							}
							continue
						}
						seen[entry.Term] = len(options)
					}
					options = append(options, s)
				}
			}
			if len(options) > 1 {
				slices.SortStableFunc(options, publicOrder)
			}
			out = append(out, options[:min(len(options), maxPublicOptions)]...)
			if len(out) > maxRetrievedSpans {
				slices.SortStableFunc(out, publicSpanOrder)
				out = out[:maxPublicCandidates]
			}
		}
	}
	// Public suggestions have their own budget and never remove a personal
	// candidate. Longer spans and IT-specific evidence come first.
	slices.SortStableFunc(out, publicSpanOrder)
	return out[:min(len(out), maxPublicCandidates)], nil
}

func publicSpanOrder(a, b Span) int {
	if d := (b.End - b.Start) - (a.End - a.Start); d != 0 {
		return d
	}
	return publicOrder(a, b)
}
func publicOrder(a, b Span) int {
	if a.Source != b.Source {
		if a.Source == "it" {
			return -1
		}
		return 1
	}
	if a.Rank != b.Rank {
		return b.Rank - a.Rank
	}
	if a.Start != b.Start {
		return a.Start - b.Start
	}
	return strings.Compare(a.Term, b.Term)
}
