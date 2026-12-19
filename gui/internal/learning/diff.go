// Package learning mines implicit user post-insertion edits into vocabulary
// terms, recurring replacement rules, BM25 few-shot exemplars, and per-app
// writing style preferences.
package learning

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
)

type tokenKind uint8

const (
	kindHan tokenKind = iota
	kindLatin
	kindSpace
	kindPunct
)

type diffToken struct {
	text string
	kind tokenKind
}

type opKind uint8

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type diffOp struct {
	kind   opKind
	tokens []diffToken
}

// SpanPair is a localized (Heard -> Edited) edit extracted from a user's
// modification of an inserted dictation.
type SpanPair struct {
	Heard  string
	Edited string
}

func tokenize(s string) []diffToken {
	var out []diffToken
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.Is(unicode.Han, r):
			out = append(out, diffToken{text: s[i : i+sz], kind: kindHan})
			i += sz
		case isLatinWordRune(r):
			end := i + sz
			for end < len(s) {
				nr, nsz := utf8.DecodeRuneInString(s[end:])
				if isLatinWordRune(nr) {
					end += nsz
					continue
				}
				if (nr == '.' || nr == '-' || nr == '_') && end+nsz < len(s) {
					after, _ := utf8.DecodeRuneInString(s[end+nsz:])
					if isLatinWordRune(after) {
						end += nsz
						continue
					}
				}
				break
			}
			out = append(out, diffToken{text: s[i:end], kind: kindLatin})
			i = end
		case r == ' ' || r == '\t':
			end := i + sz
			for end < len(s) && (s[end] == ' ' || s[end] == '\t') {
				end++
			}
			out = append(out, diffToken{text: s[i:end], kind: kindSpace})
			i = end
		default:
			out = append(out, diffToken{text: s[i : i+sz], kind: kindPunct})
			i += sz
		}
	}
	return out
}

func isLatinWordRune(r rune) bool {
	return (r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r))) ||
		(unicode.IsLetter(r) && !unicode.Is(unicode.Han, r))
}

func tokensText(ts []diffToken) string {
	var b strings.Builder
	for _, t := range ts {
		b.WriteString(t.text)
	}
	return b.String()
}

// myersDiff computes a minimal token-level edit script from a to b.
func myersDiff(a, b []diffToken) []diffOp {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}
	if n == 0 {
		return []diffOp{{kind: opInsert, tokens: append([]diffToken(nil), b...)}}
	}
	if m == 0 {
		return []diffOp{{kind: opDelete, tokens: append([]diffToken(nil), a...)}}
	}
	maxD := n + m
	offset := maxD
	v := make([]int, 2*maxD+1)
	trace := make([][]int, 0, min(maxD+1, 128))

	found := false
	for d := 0; d <= maxD; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x].text == b[y].text {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
		if found {
			break
		}
	}

	type step struct {
		kind opKind
		tok  diffToken
	}
	var steps []step
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		vv := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && vv[offset+k-1] < vv[offset+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vv[offset+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			steps = append(steps, step{kind: opEqual, tok: a[x]})
		}
		if d > 0 {
			if x == prevX {
				y--
				steps = append(steps, step{kind: opInsert, tok: b[y]})
			} else {
				x--
				steps = append(steps, step{kind: opDelete, tok: a[x]})
			}
		}
	}

	var ops []diffOp
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if len(ops) > 0 && ops[len(ops)-1].kind == st.kind {
			ops[len(ops)-1].tokens = append(ops[len(ops)-1].tokens, st.tok)
		} else {
			ops = append(ops, diffOp{kind: st.kind, tokens: []diffToken{st.tok}})
		}
	}
	return ops
}

func hasContentToken(ts []diffToken) bool {
	for _, t := range ts {
		if t.kind == kindHan || t.kind == kindLatin {
			return true
		}
	}
	return false
}

func contentTokenCount(ts []diffToken) int {
	n := 0
	for _, t := range ts {
		if t.kind == kindHan || t.kind == kindLatin {
			n++
		}
	}
	return n
}

func nonSpaceTokenCount(ts []diffToken) int {
	n := 0
	for _, t := range ts {
		if t.kind != kindSpace {
			n++
		}
	}
	return n
}

// stopParticles are Chinese grammatical particles, prepositions, and suffixes
// that bound proper nouns and must not be absorbed when expanding a 1-char edit.
var stopParticles = map[string]bool{
	"的": true, "地": true, "得": true, "了": true, "着": true, "过": true,
	"吗": true, "呢": true, "吧": true, "啊": true, "呀": true, "哦": true,
	"和": true, "与": true, "跟": true, "及": true, "或": true, "而": true,
	"在": true, "是": true, "有": true, "无": true, "把": true, "被": true,
	"给": true, "向": true, "从": true, "到": true, "对": true, "于": true,
	"里": true, "上": true, "下": true, "中": true, "内": true, "外": true,
	"前": true, "后": true, "来": true, "去": true, "说": true, "用": true,
	"看": true, "做": true, "要": true, "会": true, "能": true, "很": true,
	"都": true, "也": true, "就": true, "还": true, "再": true, "又": true,
	"不": true, "没": true, "请": true, "让": true, "找": true, "这": true, "那": true,
	"我": true, "你": true, "他": true, "她": true, "它": true, "们": true,
	"市": true, "省": true, "区": true, "县": true, "站": true, "路": true,
}

// ExtractSpans aligns an inserted dictation with the post-edit window text,
// strips trailing continuation typing added after the dictation, rejects
// wholesale rewrites, and extracts localized (Heard -> Edited) lexical spans.
func ExtractSpans(original, editedWindow string, customTerms ...string) (cleanedEdited string, pairs []SpanPair, ok bool) {
	original = strings.TrimSpace(strings.ReplaceAll(original, "\r\n", "\n"))
	editedWindow = strings.TrimSpace(strings.ReplaceAll(editedWindow, "\r\n", "\n"))
	if original == "" || editedWindow == "" || original == editedWindow {
		return "", nil, false
	}
	if utf8.RuneCountInString(original) > 4000 || utf8.RuneCountInString(editedWindow) > 6000 {
		return "", nil, false
	}

	origToks := tokenize(original)
	editToks := tokenize(editedWindow)
	ops := myersDiff(origToks, editToks)
	if len(ops) == 0 {
		return "", nil, false
	}

	// Strip pure trailing continuation typing after an unchanged anchor at the end
	// of the inserted sentence (e.g. user fixed a typo and then kept typing new sentences).
	if len(ops) >= 2 && ops[len(ops)-1].kind == opInsert && ops[len(ops)-2].kind == opEqual {
		tailIns := ops[len(ops)-1].tokens
		anchor := ops[len(ops)-2].tokens
		if hasContentToken(tailIns) && (nonSpaceTokenCount(anchor) >= 2 || endsWithSentenceStop(anchor)) {
			ops = ops[:len(ops)-1]
		}
	}

	var rebuilt []diffToken
	equalContent := 0
	for _, op := range ops {
		if op.kind == opEqual {
			equalContent += contentTokenCount(op.tokens)
		}
		if op.kind == opEqual || op.kind == opInsert {
			rebuilt = append(rebuilt, op.tokens...)
		}
	}
	cleanedEdited = strings.TrimSpace(tokensText(rebuilt))
	if cleanedEdited == "" || cleanedEdited == original {
		return "", nil, false
	}

	origContent := contentTokenCount(origToks)
	rebuiltContent := contentTokenCount(rebuilt)
	denom := max(origContent, rebuiltContent)
	if denom >= 5 && float64(equalContent)/float64(denom) < 0.35 {
		// User replaced almost the entire sentence with a different thought.
		return "", nil, false
	}

	// Segment cleanedEdited with known dictionary + personal terms (without HMM
	// inventing false 2-char merges across an unknown noun tail and a 1-char verb).
	segBounds := wordBoundaryMap(cleanedEdited, customTerms)

	// Walk ops and group adjacent Delete/Insert blocks (merging across spaces
	// inside multi-word names like "go voice" -> "Go Voice").
	editRunePos := 0
	for i := 0; i < len(ops); {
		if ops[i].kind == opEqual {
			editRunePos += utf8.RuneCountInString(tokensText(ops[i].tokens))
			i++
			continue
		}
		var delToks, insToks []diffToken
		j := i
		for j < len(ops) {
			if ops[j].kind == opDelete {
				delToks = append(delToks, ops[j].tokens...)
				j++
				continue
			}
			if ops[j].kind == opInsert {
				insToks = append(insToks, ops[j].tokens...)
				j++
				continue
			}
			// Merge across a single horizontal space between two modified Latin/Han tokens.
			if ops[j].kind == opEqual && len(ops[j].tokens) == 1 && ops[j].tokens[0].kind == kindSpace &&
				j+1 < len(ops) && ops[j+1].kind != opEqual {
				delToks = append(delToks, ops[j].tokens...)
				insToks = append(insToks, ops[j].tokens...)
				j++
				continue
			}
			break
		}

		insRunes := utf8.RuneCountInString(tokensText(insToks))
		spanStart := editRunePos
		spanEnd := editRunePos + insRunes

		// Expand partial Han edits (e.g. "一"->"伊" next to "言", or "施玉"->"私域" next to "宝")
		// to complete word boundaries using neighbouring opEqual Han characters.
		if allHanTokens(delToks) && allHanTokens(insToks) && len(delToks) > 0 && len(insToks) > 0 {
			var leftEq, rightEq []diffToken
			if i > 0 && ops[i-1].kind == opEqual {
				leftEq = ops[i-1].tokens
			}
			if j < len(ops) && ops[j].kind == opEqual {
				rightEq = ops[j].tokens
			}
			takeL, takeR := expandHanWord(delToks, insToks, leftEq, rightEq, spanStart, spanEnd, segBounds)
			if takeL > 0 {
				prefix := leftEq[len(leftEq)-takeL:]
				delToks = append(append([]diffToken(nil), prefix...), delToks...)
				insToks = append(append([]diffToken(nil), prefix...), insToks...)
			}
			if takeR > 0 {
				suffix := rightEq[:takeR]
				delToks = append(delToks, suffix...)
				insToks = append(insToks, suffix...)
			}
		}

		heard := strings.TrimSpace(tokensText(delToks))
		edited := strings.TrimSpace(tokensText(insToks))
		if heard != "" && edited != "" && heard != edited &&
			hasContentToken(delToks) && hasContentToken(insToks) &&
			utf8.RuneCountInString(heard) <= 32 && utf8.RuneCountInString(edited) <= 32 {
			pairs = append(pairs, SpanPair{Heard: heard, Edited: edited})
		}

		editRunePos = spanEnd
		i = j
	}
	return cleanedEdited, pairs, true
}

func endsWithSentenceStop(ts []diffToken) bool {
	for i := len(ts) - 1; i >= 0; i-- {
		if ts[i].kind == kindSpace {
			continue
		}
		switch ts[i].text {
		case "。", "！", "？", ".", "!", "?", "\n", "；", ";":
			return true
		}
		return false
	}
	return false
}

func allHanTokens(ts []diffToken) bool {
	if len(ts) == 0 {
		return false
	}
	for _, t := range ts {
		if t.kind != kindHan {
			return false
		}
	}
	return true
}

type segInfo struct {
	tokens   []segmentation.Token
	byOffset map[int]segmentation.Token
}

func wordBoundaryMap(text string, customTerms []string) segInfo {
	toks, err := segmentation.CutKnown(text, customTerms...)
	if err != nil || len(toks) == 0 {
		return segInfo{}
	}
	m := make(map[int]segmentation.Token, len(toks)*2)
	for _, t := range toks {
		for pos := t.Start; pos < t.End; pos++ {
			m[pos] = t
		}
	}
	return segInfo{tokens: toks, byOffset: m}
}

func expandHanWord(delToks, insToks, leftEq, rightEq []diffToken, start, end int, seg segInfo) (takeL, takeR int) {
	// Count available contiguous non-particle Han characters on left and right.
	availL := 0
	for k := len(leftEq) - 1; k >= 0 && availL < 3; k-- {
		if leftEq[k].kind != kindHan || stopParticles[leftEq[k].text] {
			break
		}
		// Do not cut inside an already segmented multi-char word that ended at start.
		pos := start - (len(leftEq) - k)
		if tok, ok := seg.byOffset[pos]; ok && tok.End <= start && (tok.End-tok.Start) >= 2 {
			break
		}
		availL++
	}
	availR := 0
	for k := 0; k < len(rightEq) && availR < 3; k++ {
		if rightEq[k].kind != kindHan || stopParticles[rightEq[k].text] {
			break
		}
		pos := end + k
		if tok, ok := seg.byOffset[pos]; ok && tok.Start >= end && (tok.End-tok.Start) >= 2 {
			break
		}
		availR++
	}

	// First: if Jieba placed the edited character(s) inside a multi-char token,
	// expand up to that token's non-particle bounds (or keep exact bounds when
	// [start, end) already forms a complete known multi-char word).
	if len(seg.byOffset) > 0 {
		if tok, ok := seg.byOffset[start]; ok && tok.Start == start && tok.End == end && (end-start) >= 2 {
			return 0, 0
		}
		minStart, maxEnd := start, end
		for pos := start; pos < end; pos++ {
			if tok, ok := seg.byOffset[pos]; ok && (tok.End-tok.Start) <= 4 {
				if tok.Start < minStart {
					minStart = tok.Start
				}
				if tok.End > maxEnd {
					maxEnd = tok.End
				}
			}
		}
		wantL := min(availL, start-minStart)
		wantR := min(availR, maxEnd-end)
		if wantL > 0 || wantR > 0 {
			return wantL, wantR
		}
	}

	// Second: when Jieba split an unknown proper noun into single characters
	// (e.g. "伊" + "言", or "私域" + "宝"), absorb adjacent isolated 1-char non-particle
	// Han tokens so 1-char edits reach 2 chars and 2-char edits pick up a trailing 1-char noun head.
	curLen := len(insToks)
	if curLen == 1 {
		if availR >= 1 && isSingleCharSeg(seg, end) {
			return 0, 1
		}
		if availL >= 1 && isSingleCharSeg(seg, start-1) {
			return 1, 0
		}
		if availR >= 1 {
			return 0, 1
		}
		if availL >= 1 {
			return 1, 0
		}
	} else if curLen == 2 && availR == 1 && isSingleCharSeg(seg, end) {
		// e.g. "打开 [施玉->私域] 宝 后台": "宝" is a stranded single Han character before "后台".
		return 0, 1
	} else if curLen == 2 && availL == 1 && isSingleCharSeg(seg, start-1) {
		return 1, 0
	}
	return 0, 0
}

func isSingleCharSeg(seg segInfo, pos int) bool {
	if len(seg.byOffset) == 0 {
		return true
	}
	tok, ok := seg.byOffset[pos]
	if !ok {
		return true
	}
	return tok.End-tok.Start == 1
}
