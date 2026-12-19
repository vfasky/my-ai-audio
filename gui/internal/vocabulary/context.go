package vocabulary

import (
	"slices"
	"strings"
)

// Contextual returns at most 100 recognition hints. Explicit terms keep their
// lock/frecency/weight order; unique replacement targets fill remaining slots.
// Wrong spellings are never injected into recognition or treated as known terms.
func (s *Store) Contextual(n int) []string {
	return s.ContextualForApp(n, "")
}

// ContextualForApp returns at most 100 recognition hints biased toward terms
// recently and frequently used in appID.
func (s *Store) ContextualForApp(n int, appID string) []string {
	n = max(0, min(n, 100))
	return s.appendTargets(s.TopForApp(n, appID), n)
}

// CorrectionTerms returns the complete, ranked vocabulary, including unique
// replacement targets. It is a local retrieval source, not a model prompt.
func (s *Store) CorrectionTerms() []string {
	return s.CorrectionTermsForApp("")
}

// CorrectionTermsForApp returns the complete vocabulary ranked with appID bias.
func (s *Store) CorrectionTermsForApp(appID string) []string {
	return s.appendTargets(s.rankedForApp(len(s.Terms), appID), len(s.Terms)+len(s.Replacements))
}

func (s *Store) appendTargets(out []string, n int) []string {
	seen := map[string]bool{}
	for _, term := range out {
		seen[Normalize(term)] = true
	}
	for _, rule := range s.Replacements {
		if len(out) >= n {
			break
		}
		term := strings.TrimSpace(rule.To)
		if key := Normalize(term); key != "" && !seen[key] {
			out = append(out, term)
			seen[key] = true
		}
	}
	return out
}

// Snapshot copies the data read by a background correction, so editing/importing
// the vocabulary on the UI thread cannot change an in-flight operation.
func (s *Store) Snapshot() Store {
	terms := slices.Clone(s.Terms)
	for i := range terms {
		if len(terms[i].Apps) > 0 {
			terms[i].Apps = cloneAppUsage(terms[i].Apps)
		}
	}
	return Store{
		Terms:        terms,
		Replacements: slices.Clone(s.Replacements),
		Ignored:      slices.Clone(s.Ignored),
		Tick:         s.Tick,
	}
}
