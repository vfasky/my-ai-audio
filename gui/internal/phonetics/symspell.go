package phonetics

import (
	"slices"
	"strings"
)

// SymMatch is one entry recalled from a SymSpell symmetric-delete index.
type SymMatch struct {
	Key      string
	Value    string
	Distance int
}

// SymSpell implements Wolf Garbe's Symmetric Delete spelling-correction index
// in pure Go for sub-millisecond fuzzy lookup over phonetic keys or identifiers.
type SymSpell struct {
	maxDist int
	exact   map[string][]string
	deletes map[string][]string
}

// NewSymSpell creates an index supporting edit distances up to maxDist (1..2).
func NewSymSpell(maxDist int) *SymSpell {
	if maxDist < 1 {
		maxDist = 1
	}
	if maxDist > 2 {
		maxDist = 2
	}
	return &SymSpell{
		maxDist: maxDist,
		exact:   make(map[string][]string),
		deletes: make(map[string][]string),
	}
}

// Add indexes value under key and all symmetric deletes of key within maxDist.
func (s *SymSpell) Add(key, value string) {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" || value == "" {
		return
	}
	if !slices.Contains(s.exact[key], value) {
		s.exact[key] = append(s.exact[key], value)
	}
	for del := range s.edits(key) {
		if !slices.Contains(s.deletes[del], key) {
			s.deletes[del] = append(s.deletes[del], key)
		}
	}
}

// Lookup finds all indexed values whose key is within maxDist rune edits of query.
func (s *SymSpell) Lookup(query string, maxDist int) []SymMatch {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || len(s.exact) == 0 {
		return nil
	}
	maxDist = min(max(0, maxDist), s.maxDist)
	qr := []rune(query)

	seenKeys := map[string]bool{}
	var out []SymMatch
	checkKey := func(candKey string) {
		if seenKeys[candKey] {
			return
		}
		seenKeys[candKey] = true
		cr := []rune(candKey)
		if absInt(len(qr)-len(cr)) > maxDist {
			return
		}
		d := runeEditDistanceBounded(qr, cr, maxDist)
		if d > maxDist {
			return
		}
		for _, val := range s.exact[candKey] {
			out = append(out, SymMatch{Key: candKey, Value: val, Distance: d})
		}
	}

	if _, ok := s.exact[query]; ok {
		checkKey(query)
	}
	for _, candKey := range s.deletes[query] {
		checkKey(candKey)
	}
	if maxDist > 0 {
		for qDel := range s.editsBounded(query, maxDist) {
			if _, ok := s.exact[qDel]; ok {
				checkKey(qDel)
			}
			for _, candKey := range s.deletes[qDel] {
				checkKey(candKey)
			}
		}
	}

	slices.SortFunc(out, func(a, b SymMatch) int {
		if a.Distance != b.Distance {
			return a.Distance - b.Distance
		}
		if a.Value != b.Value {
			return strings.Compare(a.Value, b.Value)
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func (s *SymSpell) edits(key string) map[string]struct{} {
	return s.editsBounded(key, s.maxDist)
}

func (s *SymSpell) editsBounded(key string, depth int) map[string]struct{} {
	out := make(map[string]struct{})
	var walk func(cur []rune, d int)
	walk = func(cur []rune, d int) {
		if d == 0 || len(cur) <= 1 {
			return
		}
		for i := range cur {
			next := make([]rune, 0, len(cur)-1)
			next = append(next, cur[:i]...)
			next = append(next, cur[i+1:]...)
			str := string(next)
			if _, exists := out[str]; !exists {
				out[str] = struct{}{}
				if d > 1 {
					walk(next, d-1)
				}
			}
		}
	}
	walk([]rune(key), depth)
	return out
}

func runeEditDistanceBounded(a, b []rune, limit int) int {
	if absInt(len(a)-len(b)) > limit {
		return limit + 1
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := min(prev[j-1]+cost, min(prev[j]+1, curr[j-1]+1))
			curr[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > limit {
			return limit + 1
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
