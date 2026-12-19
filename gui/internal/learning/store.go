package learning

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vfasky/my-ai-audio/gui/internal/phonetics"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
)

const (
	maxErrorPairs      = 500
	maxExemplars       = 200
	maxAppProfiles     = 64
	maxExemplarRunes   = 500
	promotionThreshold = 2
	phoneticGateScore  = 0.58
)

// ErrorPair tracks a recurring phonetic misrecognition corrected by the user.
// Once observed promotionThreshold times on a non-common word, it is promoted
// into a fast local vocabulary Replacement rule.
type ErrorPair struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Count    int    `json:"count"`
	LastTick uint64 `json:"lastTick"`
	Promoted bool   `json:"promoted,omitempty"`
}

// AppProfile holds a user-visible, editable, and toggleable refinement style
// preference for a target macOS application (identified by bundleIdentifier).
type AppProfile struct {
	AppID                 string    `json:"appId"`
	AppName               string    `json:"appName"`
	Style                 string    `json:"style"`
	AutoLearned           bool      `json:"autoLearned,omitempty"`
	Enabled               bool      `json:"enabled"`
	EditCount             int       `json:"editCount,omitempty"`
	LastConsolidatedCount int       `json:"lastConsolidatedCount,omitempty"`
	UpdatedAt             time.Time `json:"updatedAt,omitempty"`
}

// Store persists user edit exemplars, recurring phonetic error-pair counts, and
// per-app style profiles in learning.json.
type Store struct {
	Tick        uint64       `json:"tick,omitempty"`
	NextID      uint64       `json:"nextId,omitempty"`
	ErrorPairs  []ErrorPair  `json:"errorPairs,omitempty"`
	Exemplars   []Exemplar   `json:"exemplars,omitempty"`
	AppProfiles []AppProfile `json:"appProfiles,omitempty"`
}

// Outcome reports what ObserveEdit learned so the UI can show the undo capsule
// and optionally trigger background LLM style consolidation.
type Outcome struct {
	LearnedTerms        []string
	PromotedRules       []vocabulary.Replacement
	RecordedExemplar    bool
	ConsolidateAppID    string
	ConsolidateAppName  string
	ConsolidationPrompt string
}

// Load reads learning.json; a missing file returns an empty Store.
func Load(path string) (Store, error) {
	var s Store
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(b) > 2*1024*1024 {
		return s, errors.New("learning store too large")
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return Store{}, err
	}
	s.sanitize()
	return s, nil
}

func (s *Store) sanitize() {
	if len(s.ErrorPairs) > maxErrorPairs {
		s.ErrorPairs = slices.Clone(s.ErrorPairs[len(s.ErrorPairs)-maxErrorPairs:])
	}
	if len(s.Exemplars) > maxExemplars {
		s.Exemplars = slices.Clone(s.Exemplars[len(s.Exemplars)-maxExemplars:])
	}
	if len(s.AppProfiles) > maxAppProfiles {
		s.AppProfiles = slices.Clone(s.AppProfiles[:maxAppProfiles])
	}
}

// Save atomically writes learning.json with 0600 user-only permissions.
func (s *Store) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".learning-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Snapshot creates an immutable copy of Store safe for background workers.
func (s *Store) Snapshot() Store {
	return Store{
		Tick:        s.Tick,
		NextID:      s.NextID,
		ErrorPairs:  slices.Clone(s.ErrorPairs),
		Exemplars:   slices.Clone(s.Exemplars),
		AppProfiles: slices.Clone(s.AppProfiles),
	}
}

// ActiveStyleForApp returns the enabled style preference string for appID, or "".
func (s *Store) ActiveStyleForApp(appID string) string {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return ""
	}
	for _, p := range s.AppProfiles {
		if p.AppID == appID && p.Enabled {
			return strings.TrimSpace(p.Style)
		}
	}
	return ""
}

// PutAppProfile creates or updates a user-edited per-app style profile.
// Manual edits clear AutoLearned so background consolidation never overwrites them.
func (s *Store) PutAppProfile(p AppProfile) error {
	p.AppID = strings.TrimSpace(p.AppID)
	p.AppName = strings.TrimSpace(p.AppName)
	p.Style = strings.TrimSpace(p.Style)
	if p.AppID == "" || len(p.AppID) > 256 || p.Style == "" || utf8.RuneCountInString(p.Style) > 200 {
		return errors.New("invalid app profile")
	}
	if p.AppName == "" {
		p.AppName = p.AppID
	}
	p.UpdatedAt = time.Now()
	for i := range s.AppProfiles {
		if s.AppProfiles[i].AppID == p.AppID {
			p.EditCount = s.AppProfiles[i].EditCount
			p.LastConsolidatedCount = s.AppProfiles[i].LastConsolidatedCount
			s.AppProfiles[i] = p
			return nil
		}
	}
	if len(s.AppProfiles) >= maxAppProfiles {
		return errors.New("app profiles full")
	}
	s.AppProfiles = append(s.AppProfiles, p)
	return nil
}

// SetAppProfileEnabled toggles an existing per-app style profile on or off.
func (s *Store) SetAppProfileEnabled(appID string, enabled bool) {
	for i := range s.AppProfiles {
		if s.AppProfiles[i].AppID == appID {
			s.AppProfiles[i].Enabled = enabled
			return
		}
	}
}

// DeleteAppProfile removes the style profile for appID.
func (s *Store) DeleteAppProfile(appID string) {
	s.AppProfiles = slices.DeleteFunc(s.AppProfiles, func(p AppProfile) bool {
		return p.AppID == appID
	})
}

// ApplyConsolidatedStyle updates an auto-learned profile with an LLM-distilled
// style summary, never overwriting a rule the user manually authored.
func (s *Store) ApplyConsolidatedStyle(appID, appName, rawSummary string, now time.Time) bool {
	clean := SanitizeConsolidatedStyle(rawSummary)
	if clean == "" || strings.TrimSpace(appID) == "" {
		return false
	}
	for i := range s.AppProfiles {
		if s.AppProfiles[i].AppID == appID {
			if !s.AppProfiles[i].AutoLearned && s.AppProfiles[i].Style != "" {
				return false
			}
			s.AppProfiles[i].Style = clean
			if appName != "" {
				s.AppProfiles[i].AppName = appName
			}
			s.AppProfiles[i].AutoLearned = true
			s.AppProfiles[i].LastConsolidatedCount = s.AppProfiles[i].EditCount
			s.AppProfiles[i].UpdatedAt = now
			return true
		}
	}
	if len(s.AppProfiles) >= maxAppProfiles {
		return false
	}
	name := strings.TrimSpace(appName)
	if name == "" {
		name = appID
	}
	s.AppProfiles = append(s.AppProfiles, AppProfile{
		AppID:                 appID,
		AppName:               name,
		Style:                 clean,
		AutoLearned:           true,
		Enabled:               true,
		EditCount:             3,
		LastConsolidatedCount: 3,
		UpdatedAt:             now,
	})
	return true
}

// RollbackTerms decrements or deletes error-pair promotions for words the user
// undid from the HUD capsule.
func (s *Store) RollbackTerms(words []string) {
	for _, w := range words {
		key := vocabulary.Normalize(w)
		if key == "" {
			continue
		}
		s.ErrorPairs = slices.DeleteFunc(s.ErrorPairs, func(ep ErrorPair) bool {
			return vocabulary.Normalize(ep.To) == key
		})
	}
}

// ObserveEdit analyzes a post-insertion user edit, routing phonetic ASR
// corrections into personal vocabulary + recurring replacement rules, and
// routing formatting/phrasing edits into BM25 exemplars + per-app style profiles.
func (s *Store) ObserveEdit(
	original, editedWindow, appID, appName string,
	vocab *vocabulary.Store,
	isCommonWord func(string) bool,
	now time.Time,
) Outcome {
	var out Outcome
	var customTerms []string
	if vocab != nil {
		customTerms = vocab.CorrectionTerms()
	}
	cleaned, pairs, ok := ExtractSpans(original, editedWindow, customTerms...)
	if !ok {
		return out
	}
	s.Tick++
	appID = strings.TrimSpace(appID)
	appName = strings.TrimSpace(appName)

	hasNonPhoneticChange := len(pairs) == 0
	for _, pair := range pairs {
		if isPhoneticOrCaseCorrection(pair.Heard, pair.Edited) {
			if vocab != nil && isValidLearnedTarget(pair.Edited, vocab) {
				if vocab.LearnFromEdit(pair.Edited, appID, now) {
					out.LearnedTerms = append(out.LearnedTerms, pair.Edited)
				}
				ep := s.recordErrorPair(pair.Heard, pair.Edited)
				// Promote recurring non-common misrecognitions to automatic replacements.
				if ep.Count >= promotionThreshold && !ep.Promoted &&
					(isCommonWord == nil || !isCommonWord(pair.Heard)) {
					rule := vocabulary.Replacement{From: pair.Heard, To: pair.Edited, Auto: true, CreatedAt: now}
					if vocab.PutReplacement("", rule) == nil {
						s.markPromoted(pair.Heard, pair.Edited)
						out.PromotedRules = append(out.PromotedRules, rule)
						if !slices.Contains(out.LearnedTerms, pair.Edited) {
							out.LearnedTerms = append(out.LearnedTerms, pair.Edited)
						}
					}
				}
			}
		} else {
			hasNonPhoneticChange = true
		}
	}

	// Record formatting, punctuation, spacing, or phrasing edits as style exemplars.
	if hasNonPhoneticChange &&
		utf8.RuneCountInString(original) >= 4 &&
		utf8.RuneCountInString(original) <= maxExemplarRunes &&
		utf8.RuneCountInString(cleaned) <= maxExemplarRunes {
		s.recordExemplar(original, cleaned, appID, appName, now)
		out.RecordedExemplar = true
		if appID != "" {
			if prompt := s.updateAppStyleAfterEdit(appID, appName, now); prompt != "" {
				out.ConsolidateAppID = appID
				out.ConsolidateAppName = appName
				out.ConsolidationPrompt = prompt
			}
		}
	}
	return out
}

func isPhoneticOrCaseCorrection(heard, edited string) bool {
	if compactEqualFold(heard, edited) {
		return hasProperCasing(edited)
	}
	return phonetics.Similarity(heard, edited) >= phoneticGateScore
}

func compactEqualFold(a, b string) bool {
	ca := strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(a), " ", ""), "-", "")
	cb := strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(b), " ", ""), "-", "")
	return ca != "" && ca == cb
}

func hasProperCasing(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

func isValidLearnedTarget(term string, vocab *vocabulary.Store) bool {
	key := vocabulary.Normalize(term)
	if key == "" || slices.Contains(vocab.Ignored, key) {
		return false
	}
	if stopParticles[term] {
		return false
	}
	letters := 0
	for _, r := range term {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2
}

func (s *Store) recordErrorPair(from, to string) ErrorPair {
	normFrom := vocabulary.Normalize(from)
	normTo := vocabulary.Normalize(to)
	for i := range s.ErrorPairs {
		if vocabulary.Normalize(s.ErrorPairs[i].From) == normFrom &&
			vocabulary.Normalize(s.ErrorPairs[i].To) == normTo {
			s.ErrorPairs[i].To = to
			s.ErrorPairs[i].Count++
			s.ErrorPairs[i].LastTick = s.Tick
			return s.ErrorPairs[i]
		}
	}
	if len(s.ErrorPairs) >= maxErrorPairs {
		s.ErrorPairs = slices.Clone(s.ErrorPairs[1:])
	}
	ep := ErrorPair{From: from, To: to, Count: 1, LastTick: s.Tick}
	s.ErrorPairs = append(s.ErrorPairs, ep)
	return ep
}

func (s *Store) markPromoted(from, to string) {
	normFrom := vocabulary.Normalize(from)
	normTo := vocabulary.Normalize(to)
	for i := range s.ErrorPairs {
		if vocabulary.Normalize(s.ErrorPairs[i].From) == normFrom &&
			vocabulary.Normalize(s.ErrorPairs[i].To) == normTo {
			s.ErrorPairs[i].Promoted = true
			return
		}
	}
}

func (s *Store) recordExemplar(original, edited, appID, appName string, now time.Time) {
	// Deduplicate identical (original, appID) by updating in place.
	for i := range s.Exemplars {
		if s.Exemplars[i].AppID == appID && s.Exemplars[i].Original == original {
			s.Exemplars[i].Edited = edited
			s.Exemplars[i].Tick = s.Tick
			s.Exemplars[i].CreatedAt = now.Unix()
			return
		}
	}
	s.NextID++
	if len(s.Exemplars) >= maxExemplars {
		s.Exemplars = slices.Clone(s.Exemplars[1:])
	}
	s.Exemplars = append(s.Exemplars, Exemplar{
		ID:        s.NextID,
		Original:  original,
		Edited:    edited,
		AppID:     appID,
		AppName:   appName,
		Tick:      s.Tick,
		CreatedAt: now.Unix(),
	})
}

func (s *Store) exemplarsForApp(appID string) []Exemplar {
	var out []Exemplar
	for _, ex := range s.Exemplars {
		if ex.AppID == appID {
			out = append(out, ex)
		}
	}
	return out
}

func (s *Store) updateAppStyleAfterEdit(appID, appName string, now time.Time) string {
	appEx := s.exemplarsForApp(appID)
	inferred := InferStyleHabits(appEx)

	idx := -1
	for i := range s.AppProfiles {
		if s.AppProfiles[i].AppID == appID {
			idx = i
			break
		}
	}
	if idx < 0 {
		if len(s.AppProfiles) >= maxAppProfiles {
			return ""
		}
		name := appName
		if name == "" {
			name = appID
		}
		if inferred == "" && len(appEx) < 3 {
			return ""
		}
		s.AppProfiles = append(s.AppProfiles, AppProfile{
			AppID:       appID,
			AppName:     name,
			Style:       inferred,
			AutoLearned: true,
			Enabled:     inferred != "",
			EditCount:   len(appEx),
			UpdatedAt:   now,
		})
		idx = len(s.AppProfiles) - 1
	} else {
		p := &s.AppProfiles[idx]
		p.EditCount = len(appEx)
		if appName != "" && p.AppName == p.AppID {
			p.AppName = appName
		}
		if p.AutoLearned && inferred != "" {
			p.Style = inferred
			p.Enabled = true
			p.UpdatedAt = now
		}
	}

	p := &s.AppProfiles[idx]
	if (p.AutoLearned || p.Style == "") && len(appEx) >= 3 && p.EditCount-p.LastConsolidatedCount >= 3 {
		return ConsolidationPrompt(p.AppName, appEx)
	}
	return ""
}
