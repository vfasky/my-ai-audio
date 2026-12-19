package learning

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Exemplar is one historical (Original -> Edited) dictation edit stored locally
// for PRELUDE/CIPHER-style dynamic few-shot retrieval and style consolidation.
type Exemplar struct {
	ID        uint64 `json:"id"`
	Original  string `json:"original"`
	Edited    string `json:"edited"`
	AppID     string `json:"appId,omitempty"`
	AppName   string `json:"appName,omitempty"`
	Tick      uint64 `json:"tick"`
	CreatedAt int64  `json:"createdAt"`
}

const (
	bm25K1       = 1.2
	bm25B        = 0.75
	bm25AppBoost = 1.85
)

// bm25Features extracts Han character unigrams, Han bigrams, lowercase ASCII
// words, and structural layout features so Okapi BM25 works accurately across
// Chinese, English, and mixed-script dictations without CGO or neural weights.
func bm25Features(text string) []string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return nil
	}
	var feats []string
	var hanRun []rune
	flushHan := func() {
		for i, r := range hanRun {
			feats = append(feats, string(r))
			if i+1 < len(hanRun) {
				feats = append(feats, string(hanRun[i:i+2]))
			}
		}
		hanRun = hanRun[:0]
	}

	hasCJKSpace := false
	runes := []rune(text)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.Is(unicode.Han, r):
			hanRun = append(hanRun, r)
			if i+1 < len(runes) && runes[i+1] == ' ' && i+2 < len(runes) && isASCIIWord(runes[i+2]) {
				hasCJKSpace = true
			}
			i++
		case isASCIIWord(r):
			flushHan()
			start := i
			for i < len(runes) && isASCIIWord(runes[i]) {
				i++
			}
			feats = append(feats, string(runes[start:i]))
			if i < len(runes) && runes[i] == ' ' && i+1 < len(runes) && unicode.Is(unicode.Han, runes[i+1]) {
				hasCJKSpace = true
			}
		default:
			flushHan()
			if r == '\n' {
				feats = append(feats, "__nl__")
			} else if r == '•' || r == '-' {
				feats = append(feats, "__bullet__")
			}
			i++
		}
	}
	flushHan()
	if hasCJKSpace {
		feats = append(feats, "__cjk_space__")
	}
	if utf8.RuneCountInString(text) >= 20 {
		feats = append(feats, "__len_med__")
	} else {
		feats = append(feats, "__len_short__")
	}
	return feats
}

func isASCIIWord(r rune) bool {
	return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// RetrieveExemplars ranks stored user edit exemplars against query using Okapi
// BM25 + Per-App contextual boosting, returning up to limit non-redundant pairs.
func (s *Store) RetrieveExemplars(query, appID string, limit int) []Exemplar {
	if limit <= 0 || len(s.Exemplars) == 0 {
		return nil
	}
	qFeats := bm25Features(query)
	if len(qFeats) == 0 {
		return nil
	}

	nDocs := len(s.Exemplars)
	docTFs := make([]map[string]int, nDocs)
	docLens := make([]int, nDocs)
	df := make(map[string]int, 128)
	totalLen := 0

	for i, ex := range s.Exemplars {
		feats := bm25Features(ex.Original)
		docLens[i] = len(feats)
		totalLen += len(feats)
		tf := make(map[string]int, len(feats))
		for _, f := range feats {
			tf[f]++
		}
		docTFs[i] = tf
		for f := range tf {
			df[f]++
		}
	}
	if totalLen == 0 {
		return nil
	}
	avgDL := float64(totalLen) / float64(nDocs)

	qUnique := make(map[string]int, len(qFeats))
	for _, f := range qFeats {
		qUnique[f]++
	}

	type scored struct {
		idx   int
		score float64
	}
	var cands []scored
	for i, ex := range s.Exemplars {
		tf := docTFs[i]
		dl := float64(docLens[i])
		score := 0.0
		for term := range qUnique {
			freq := tf[term]
			if freq == 0 {
				continue
			}
			nTerm := float64(df[term])
			idf := math.Log(1.0 + (float64(nDocs)-nTerm+0.5)/(nTerm+0.5))
			num := float64(freq) * (bm25K1 + 1.0)
			den := float64(freq) + bm25K1*(1.0-bm25B+bm25B*(dl/avgDL))
			score += idf * (num / den)
		}
		if appID != "" && ex.AppID == appID {
			if score > 0 {
				score *= bm25AppBoost
			} else {
				// Even with weak lexical overlap, a recent style edit in the
				// exact same target app carries structural formatting signal.
				score = 0.25
			}
		}
		if score >= 0.20 {
			cands = append(cands, scored{idx: i, score: score})
		}
	}

	slices.SortFunc(cands, func(a, b scored) int {
		if math.Abs(a.score-b.score) > 1e-6 {
			if b.score > a.score {
				return 1
			}
			return -1
		}
		// Tie-break by most recent logical tick.
		if s.Exemplars[b.idx].Tick != s.Exemplars[a.idx].Tick {
			if s.Exemplars[b.idx].Tick > s.Exemplars[a.idx].Tick {
				return 1
			}
			return -1
		}
		return b.idx - a.idx
	})

	out := make([]Exemplar, 0, min(limit, len(cands)))
	seenOrig := make(map[string]bool, limit)
	for _, c := range cands {
		ex := s.Exemplars[c.idx]
		key := strings.ToLower(strings.TrimSpace(ex.Original))
		if seenOrig[key] {
			continue
		}
		seenOrig[key] = true
		out = append(out, ex)
		if len(out) == limit {
			break
		}
	}
	return out
}
