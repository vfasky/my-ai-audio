package vocabulary

import (
	"math"
	"strings"
	"time"
)

const (
	// FrecencyHalfLifeTicks is the logical-clock decay constant tau (modeled
	// after Rime userdb dynamics.h), decaying inactive vocabulary gradually
	// over ~200 completed dictations while never decaying across idle weekends.
	FrecencyHalfLifeTicks = 200.0
	frecencyGlobalScale   = 18.0
	frecencyAppScale      = 24.0
	maxTrackedAppsPerTerm = 16
)

func decayedActivation(commits float64, lastTick, nowTick uint64) float64 {
	if commits <= 0 || math.IsNaN(commits) || math.IsInf(commits, 0) {
		return 0
	}
	if nowTick <= lastTick {
		return commits
	}
	delta := float64(nowTick - lastTick)
	val := commits * math.Exp(-delta/FrecencyHalfLifeTicks)
	if val < 1e-4 {
		return 0
	}
	return val
}

// Score computes the dynamic ranking score of t at logical clock nowTick for
// the active target application appID. When a term has never been triggered,
// Score equals float64(t.Weight), preserving static weight order.
func (t *Term) Score(nowTick uint64, appID string) float64 {
	score := float64(t.Weight)
	if d := decayedActivation(t.Commits, t.LastTick, nowTick); d > 0 {
		score += frecencyGlobalScale * math.Log1p(d)
	}
	if appID != "" && len(t.Apps) > 0 {
		if u, ok := t.Apps[appID]; ok {
			if ad := decayedActivation(u.Commits, u.LastTick, nowTick); ad > 0 {
				score += frecencyAppScale * math.Log1p(ad)
			}
		}
	}
	return math.Round(score*1e6) / 1e6
}

func touchTerm(t *Term, nowTick uint64, appID string, delta float64, now time.Time) {
	if delta <= 0 {
		return
	}
	t.Commits = math.Round((delta+decayedActivation(t.Commits, t.LastTick, nowTick))*1e4) / 1e4
	t.LastTick = nowTick
	if !now.IsZero() {
		t.LastUsedAt = now
	}
	appID = strings.TrimSpace(appID)
	if appID == "" || len(appID) > 128 {
		return
	}
	if t.Apps == nil {
		t.Apps = make(map[string]AppUsage, 2)
	}
	prev := t.Apps[appID]
	t.Apps[appID] = AppUsage{
		Commits:  math.Round((delta+decayedActivation(prev.Commits, prev.LastTick, nowTick))*1e4) / 1e4,
		LastTick: nowTick,
	}
	pruneAppUsage(t, nowTick)
}

func pruneAppUsage(t *Term, nowTick uint64) {
	if len(t.Apps) <= maxTrackedAppsPerTerm {
		return
	}
	for len(t.Apps) > maxTrackedAppsPerTerm {
		worstKey := ""
		worstVal := math.MaxFloat64
		for k, u := range t.Apps {
			v := decayedActivation(u.Commits, u.LastTick, nowTick)
			if worstKey == "" || v < worstVal {
				worstKey, worstVal = k, v
			}
		}
		if worstKey == "" {
			break
		}
		delete(t.Apps, worstKey)
	}
}

// RecordUsage advances the logical dictation clock once and refreshes dynamic
// Frecency + Per-App memory for every vocabulary term occurring in text.
func (s *Store) RecordUsage(text, appID string, now time.Time) bool {
	if strings.TrimSpace(text) == "" || len(s.Terms) == 0 {
		return false
	}
	s.Tick++
	for i := range s.Terms {
		if occurs(text, s.Terms[i].Term) {
			touchTerm(&s.Terms[i], s.Tick, appID, 1.0, now)
		}
	}
	return true
}

// BoostTerm explicitly reinforces term (for example after an implicit user
// post-insert correction) in both global and per-app memory.
func (s *Store) BoostTerm(term, appID string, delta float64, now time.Time) bool {
	key := Normalize(term)
	if key == "" || delta <= 0 {
		return false
	}
	for i := range s.Terms {
		if s.Terms[i].NormalizedTerm == key {
			s.Tick++
			touchTerm(&s.Terms[i], s.Tick, appID, delta, now)
			return true
		}
	}
	return false
}

// LearnFromEdit adds or reinforces a term corrected by the user in-place after
// insertion, tagging newly created terms with source "edit".
func (s *Store) LearnFromEdit(word, appID string, now time.Time) (added bool) {
	word = strings.Join(strings.Fields(word), " ")
	key := Normalize(word)
	if key == "" || !learnable(word) || common[key] {
		return false
	}
	for _, ig := range s.Ignored {
		if ig == key {
			return false
		}
	}
	for i := range s.Terms {
		if s.Terms[i].NormalizedTerm == key {
			s.Tick++
			touchTerm(&s.Terms[i], s.Tick, appID, 2.0, now)
			return false
		}
	}
	t := Term{Term: word, Source: "edit", Weight: 45}
	if s.Put(t, true) != nil {
		return false
	}
	s.BoostTerm(word, appID, 2.0, now)
	return true
}

func cloneAppUsage(m map[string]AppUsage) map[string]AppUsage {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]AppUsage, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func sanitizeFrecency(commits float64, lastTick uint64, apps map[string]AppUsage) (float64, uint64, map[string]AppUsage) {
	if commits < 0 || math.IsNaN(commits) || math.IsInf(commits, 0) {
		commits = 0
	}
	if len(apps) == 0 {
		return commits, lastTick, nil
	}
	clean := make(map[string]AppUsage, min(len(apps), maxTrackedAppsPerTerm))
	for k, v := range apps {
		k = strings.TrimSpace(k)
		if k == "" || len(k) > 128 || v.Commits <= 0 || math.IsNaN(v.Commits) || math.IsInf(v.Commits, 0) {
			continue
		}
		clean[k] = v
		if len(clean) >= maxTrackedAppsPerTerm {
			break
		}
	}
	if len(clean) == 0 {
		clean = nil
	}
	return commits, lastTick, clean
}
