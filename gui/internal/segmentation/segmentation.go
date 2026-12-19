// Package segmentation supplies local word boundaries for vocabulary judgments.
package segmentation

import (
	"bufio"
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/yanyiwu/gojieba"
)

// Token uses rune offsets, as do refinement.Span and Jev's state.
type Token struct {
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

const (
	minDouble     = -3.14e100
	maxWordLength = 512
	customFreq    = 100000.0
)

const (
	hmmB = 0
	hmmE = 1
	hmmM = 2
	hmmS = 3
)

type trieNode struct {
	edgeOffset uint32
	edgeCount  uint32
	weight     float64
	hasValue   bool
}

type trieEdge struct {
	ch    rune
	child uint32
}

type hmmModel struct {
	startProb [4]float64
	transProb [4][4]float64
	emitProb  [4]map[rune]float64
}

type mixEngine struct {
	nodes           []trieNode
	edges           []trieEdge
	freqSum         float64
	minWeight       float64
	userSingleWords map[rune]struct{}
	hmm             hmmModel
}

var loadBaseEngine = sync.OnceValues(func() (*mixEngine, error) {
	paths, err := dictionaryPaths()
	if err != nil {
		return nil, err
	}
	return newMixEngine(paths[0], paths[1], paths[2])
})

// Warmup loads the base segmentation dictionary in the background so the first
// dictation pays zero cold-initialization latency after speech ends.
func Warmup() error {
	_, err := loadBaseEngine()
	return err
}

// Cut initializes the base dictionary lazily once, off the UI thread. Custom
// Chinese words are overlaid per call without mutating or reloading the base
// dictionary, so concurrent calls with different snapshots run lock-free.
func Cut(text string, custom ...string) ([]Token, error) {
	return cut(text, true, custom)
}

// CutKnown uses dictionary boundaries without HMM new-word guesses. Recognition
// gaps can otherwise make HMM merge a trailing fragment with the next word,
// hiding an explicit replacement. Built-in and custom words stay intact.
func CutKnown(text string, custom ...string) ([]Token, error) {
	return cut(text, false, custom)
}

func cut(text string, hmm bool, custom []string) ([]Token, error) {
	eng, err := loadBaseEngine()
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, nil
	}
	words := dictionaryWords(custom)
	var overlay *customOverlay
	if len(words) > 0 {
		overlay = newCustomOverlay(words, math.Log(customFreq/eng.freqSum))
	}
	tokens := eng.cutTokens(text, hmm, overlay)
	if !verifyTokens(text, tokens) {
		return nil, errors.New("segmentation: incomplete text")
	}
	return tokens, nil
}

func verifyTokens(text string, tokens []Token) bool {
	totalBytes := 0
	for _, tok := range tokens {
		if !strings.HasPrefix(text[totalBytes:], tok.Text) {
			return false
		}
		totalBytes += len(tok.Text)
	}
	return totalBytes == len(text)
}

// ChineseWord reports whether text is a contiguous Chinese word. Phrases,
// whitespace and Latin spelling keep their existing literal matching behavior.
func ChineseWord(text string) bool {
	if utf8.RuneCountInString(text) < 2 || len(text) > 256 {
		return false
	}
	for _, r := range text {
		if !unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return true
}

func dictionaryWords(custom []string) []string {
	if len(custom) == 0 {
		return nil
	}
	words := make([]string, 0, len(custom))
	for _, word := range custom {
		word = strings.TrimSpace(word)
		if ChineseWord(word) {
			words = append(words, word)
		}
	}
	if len(words) == 0 {
		return nil
	}
	slices.Sort(words)
	return slices.Compact(words)
}

// Boundary describes whether a rune span covers one word, adjacent complete
// words, or part of a word. Unknown names can still cross token boundaries.
func Boundary(tokens []Token, start, end int) string {
	if len(tokens) == 0 || start >= end {
		return "partial"
	}
	// Tokens are contiguous and ordered by Start/End: binary search in O(log N).
	i := sort.Search(len(tokens), func(k int) bool {
		return tokens[k].Start >= start
	})
	if i >= len(tokens) || tokens[i].Start != start {
		return "partial"
	}
	if tokens[i].End == end {
		return "word"
	}
	if tokens[i].End > end {
		return "partial"
	}
	j := i + 1 + sort.Search(len(tokens)-(i+1), func(k int) bool {
		return tokens[i+1+k].End >= end
	})
	if j < len(tokens) && tokens[j].End == end {
		return "words"
	}
	return "partial"
}

func dictionaryPaths() ([]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(filepath.Dir(exe), "..", "Resources", "jieba")
	// A packaged app must use its own resources, never the build machine's
	// module cache. Source builds and unit tests use the pinned Go module.
	if filepath.Base(filepath.Dir(exe)) != "MacOS" {
		dir = resolveModuleDictDir(gojieba.DICT_DIR)
	}
	return pathsIn(dir)
}

func resolveModuleDictDir(dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	// Under GOFLAGS=-trimpath, runtime.Caller inside gojieba yields a module
	// relative path such as "github.com/yanyiwu/gojieba@v1.4.7/deps/cppjieba/dict".
	if modCache := os.Getenv("GOMODCACHE"); modCache != "" {
		candidate := filepath.Join(modCache, filepath.FromSlash(dir))
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	if gopath := os.Getenv("GOPATH"); gopath != "" {
		for _, root := range filepath.SplitList(gopath) {
			candidate := filepath.Join(root, "pkg", "mod", filepath.FromSlash(dir))
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return candidate
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidate := filepath.Join(home, "go", "pkg", "mod", filepath.FromSlash(dir))
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return dir
}

func pathsIn(dir string) ([]string, error) {
	paths := make([]string, 0, 5)
	for _, name := range []string{"jieba.dict.utf8", "hmm_model.utf8", "user.dict.utf8", "idf.utf8", "stop_words.utf8"} {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, errors.New("segmentation: dictionary unavailable")
		}
		paths = append(paths, path)
	}
	return paths, nil
}

type customOverlay struct {
	weight  float64
	byFirst map[rune][][]rune
}

func newCustomOverlay(words []string, weight float64) *customOverlay {
	byFirst := make(map[rune][][]rune, len(words))
	for _, w := range words {
		rs := []rune(w)
		if len(rs) < 2 {
			continue
		}
		byFirst[rs[0]] = append(byFirst[rs[0]], rs)
	}
	return &customOverlay{weight: weight, byFirst: byFirst}
}

type rawDictEntry struct {
	word   string
	weight float64
}

type builderNode struct {
	firstChild int32
	nextSib    int32
	ch         rune
	weight     float64
	hasValue   bool
}

func newMixEngine(dictPath, hmmPath, userDictPath string) (*mixEngine, error) {
	dictBytes, err := os.ReadFile(dictPath)
	if err != nil {
		return nil, err
	}
	entries := make([]rawDictEntry, 0, 360000)
	var freqSum float64
	rem := dictBytes
	for len(rem) > 0 {
		var line []byte
		if nl := bytes.IndexByte(rem, '\n'); nl >= 0 {
			line, rem = rem[:nl], rem[nl+1:]
		} else {
			line, rem = rem, nil
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if len(line) == 0 {
			continue
		}
		sp1 := bytes.IndexByte(line, ' ')
		if sp1 <= 0 {
			return nil, errors.New("segmentation: malformed dictionary line")
		}
		rest := line[sp1+1:]
		sp2 := bytes.IndexByte(rest, ' ')
		if sp2 <= 0 {
			return nil, errors.New("segmentation: malformed dictionary line")
		}
		freq, err := parseFastFloat(rest[:sp2])
		if err != nil || freq <= 0 {
			return nil, errors.New("segmentation: invalid word frequency")
		}
		freqSum += freq
		entries = append(entries, rawDictEntry{word: string(line[:sp1]), weight: freq})
	}
	if len(entries) == 0 || freqSum <= 0 {
		return nil, errors.New("segmentation: empty dictionary")
	}

	weights := make([]float64, len(entries))
	minWeight := math.MaxFloat64
	logSum := math.Log(freqSum)
	for i := range entries {
		w := math.Log(entries[i].weight) - logSum
		entries[i].weight = w
		weights[i] = w
		if w < minWeight {
			minWeight = w
		}
	}
	sort.Float64s(weights)
	medianWeight := weights[len(weights)/2]
	weights = nil

	userSingle := make(map[rune]struct{})
	if userDictPath != "" {
		userBytes, err := os.ReadFile(userDictPath)
		if err != nil {
			return nil, err
		}
		uRem := userBytes
		for len(uRem) > 0 {
			var line []byte
			if nl := bytes.IndexByte(uRem, '\n'); nl >= 0 {
				line, uRem = uRem[:nl], uRem[nl+1:]
			} else {
				line, uRem = uRem, nil
			}
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if len(line) == 0 {
				continue
			}
			fields := strings.Split(string(line), " ")
			word := fields[0]
			if word == "" {
				continue
			}
			w := medianWeight
			if len(fields) == 3 {
				if freq, err := strconv.Atoi(fields[1]); err == nil && freq > 0 {
					w = math.Log(float64(freq)) - logSum
				}
			}
			entries = append(entries, rawDictEntry{word: word, weight: w})
			if utf8.RuneCountInString(word) == 1 {
				r, _ := utf8.DecodeRuneInString(word)
				userSingle[r] = struct{}{}
			}
		}
	}

	hmm, err := loadHMMModel(hmmPath)
	if err != nil {
		return nil, err
	}

	// Build a pointer-free linked trie first, then pack into sorted flat slices
	// so the retained index contains zero Go pointers for GC to scan.
	bnodes := make([]builderNode, 1, len(entries)*3/2)
	bnodes[0] = builderNode{firstChild: -1, nextSib: -1}
	rootChildren := make(map[rune]int32, 16384)
	for _, e := range entries {
		curr := int32(0)
		for _, r := range e.word {
			var found int32 = -1
			if curr == 0 {
				if idx, ok := rootChildren[r]; ok {
					found = idx
				}
			} else {
				for c := bnodes[curr].firstChild; c != -1; c = bnodes[c].nextSib {
					if bnodes[c].ch == r {
						found = c
						break
					}
				}
			}
			if found == -1 {
				found = int32(len(bnodes))
				bnodes = append(bnodes, builderNode{
					firstChild: -1,
					nextSib:    bnodes[curr].firstChild,
					ch:         r,
				})
				bnodes[curr].firstChild = found
				if curr == 0 {
					rootChildren[r] = found
				}
			}
			curr = found
		}
		bnodes[curr].hasValue = true
		bnodes[curr].weight = e.weight
	}
	rootChildren = nil
	entries = nil

	nodes := make([]trieNode, len(bnodes))
	edges := make([]trieEdge, 0, len(bnodes)-1)
	for i := range bnodes {
		start := len(edges)
		for c := bnodes[i].firstChild; c != -1; c = bnodes[c].nextSib {
			edges = append(edges, trieEdge{ch: bnodes[c].ch, child: uint32(c)})
		}
		sub := edges[start:]
		slices.SortFunc(sub, func(a, b trieEdge) int { return int(a.ch - b.ch) })
		nodes[i] = trieNode{
			edgeOffset: uint32(start),
			edgeCount:  uint32(len(sub)),
			weight:     bnodes[i].weight,
			hasValue:   bnodes[i].hasValue,
		}
	}

	return &mixEngine{
		nodes:           nodes,
		edges:           edges,
		freqSum:         freqSum,
		minWeight:       minWeight,
		userSingleWords: userSingle,
		hmm:             hmm,
	}, nil
}

// parseFastFloat parses positive integer or decimal frequencies without allocations.
func parseFastFloat(b []byte) (float64, error) {
	if len(b) == 0 {
		return 0, errors.New("empty")
	}
	var intPart uint64
	for i, c := range b {
		if c < '0' || c > '9' {
			return strconv.ParseFloat(string(b), 64)
		}
		if i < 18 {
			intPart = intPart*10 + uint64(c-'0')
		} else {
			return strconv.ParseFloat(string(b), 64)
		}
	}
	return float64(intPart), nil
}

func loadHMMModel(path string) (hmmModel, error) {
	var m hmmModel
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	nextLine := func() (string, error) {
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			return line, nil
		}
		if err := sc.Err(); err != nil {
			return "", err
		}
		return "", errors.New("segmentation: unexpected EOF in HMM model")
	}

	line, err := nextLine()
	if err != nil {
		return m, err
	}
	parts := strings.Split(line, " ")
	if len(parts) != 4 {
		return m, errors.New("segmentation: invalid HMM startProb")
	}
	for j := 0; j < 4; j++ {
		if m.startProb[j], err = strconv.ParseFloat(parts[j], 64); err != nil {
			return m, err
		}
	}

	for i := 0; i < 4; i++ {
		line, err = nextLine()
		if err != nil {
			return m, err
		}
		parts = strings.Split(line, " ")
		if len(parts) != 4 {
			return m, errors.New("segmentation: invalid HMM transProb")
		}
		for j := 0; j < 4; j++ {
			if m.transProb[i][j], err = strconv.ParseFloat(parts[j], 64); err != nil {
				return m, err
			}
		}
	}

	for i := 0; i < 4; i++ {
		line, err = nextLine()
		if err != nil {
			return m, err
		}
		mp, err := parseEmitProb(line)
		if err != nil {
			return m, err
		}
		m.emitProb[i] = mp
	}
	return m, nil
}

func parseEmitProb(line string) (map[rune]float64, error) {
	if line == "" {
		return nil, errors.New("segmentation: empty emitProb")
	}
	n := strings.Count(line, ",") + 1
	mp := make(map[rune]float64, n)
	rem := line
	for len(rem) > 0 {
		var item string
		if idx := strings.IndexByte(rem, ','); idx >= 0 {
			item, rem = rem[:idx], rem[idx+1:]
		} else {
			item, rem = rem, ""
		}
		colon := strings.IndexByte(item, ':')
		if colon <= 0 {
			return nil, errors.New("segmentation: invalid emitProb entry")
		}
		r, size := utf8.DecodeRuneInString(item[:colon])
		if r == utf8.RuneError || size != colon {
			return nil, errors.New("segmentation: invalid emitProb rune")
		}
		val, err := strconv.ParseFloat(item[colon+1:], 64)
		if err != nil {
			return nil, err
		}
		mp[r] = val
	}
	return mp, nil
}

func (e *mixEngine) stepTrie(nodeIdx uint32, ch rune) (uint32, bool) {
	n := e.nodes[nodeIdx]
	if n.edgeCount == 0 {
		return 0, false
	}
	sub := e.edges[n.edgeOffset : n.edgeOffset+n.edgeCount]
	if len(sub) <= 8 {
		for i := range sub {
			if sub[i].ch == ch {
				return sub[i].child, true
			}
			if sub[i].ch > ch {
				return 0, false
			}
		}
		return 0, false
	}
	lo, hi := 0, len(sub)-1
	for lo <= hi {
		mid := int(uint(lo+hi) >> 1)
		c := sub[mid].ch
		if c == ch {
			return sub[mid].child, true
		}
		if c < ch {
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return 0, false
}

func isSpecialSeparator(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '，', '。':
		return true
	}
	return false
}

func (e *mixEngine) isUserSingle(r rune) bool {
	_, ok := e.userSingleWords[r]
	return ok
}

type runeInfo struct {
	ch      rune
	byteOff int
	byteLen int
}

type dagEdge struct {
	nextPos  int
	weight   float64
	hasValue bool
}

type wordSpan struct {
	left  int
	right int // inclusive
}

var scratchPool = sync.Pool{
	New: func() any { return &scratchBuffers{} },
}

func (e *mixEngine) cutTokens(sentence string, useHMM bool, overlay *customOverlay) []Token {
	ws := scratchPool.Get().(*scratchBuffers)
	defer scratchPool.Put(ws)

	ws.runes = ws.runes[:0]
	for byteOff, r := range sentence {
		ws.runes = append(ws.runes, runeInfo{
			ch:      r,
			byteOff: byteOff,
			byteLen: utf8.RuneLen(r),
		})
	}
	runes := ws.runes
	if len(runes) == 0 {
		return nil
	}

	ws.spans = ws.spans[:0]
	for cursor := 0; cursor < len(runes); {
		begin := cursor
		for cursor < len(runes) {
			if isSpecialSeparator(runes[cursor].ch) {
				if begin == cursor {
					cursor++
				}
				break
			}
			cursor++
		}
		e.cutRange(runes, begin, cursor, useHMM, overlay, &ws.spans, ws)
	}

	out := make([]Token, len(ws.spans))
	for i, sp := range ws.spans {
		startByte := runes[sp.left].byteOff
		endByte := runes[sp.right].byteOff + runes[sp.right].byteLen
		out[i] = Token{
			Text:  sentence[startByte:endByte],
			Start: sp.left,
			End:   sp.right + 1,
		}
	}
	return out
}

type scratchBuffers struct {
	runes    []runeInfo
	spans    []wordSpan
	edgePool []dagEdge
	dagStart []int
	dagCount []int
	dpWeight []float64
	dpBest   []int
	dpHasVal []bool
	mpSpans  []wordSpan
	vWeight  []float64
	vPath    []int
	vStatus  []int
}

func (e *mixEngine) cutRange(all []runeInfo, begin, end int, useHMM bool, overlay *customOverlay, res *[]wordSpan, ws *scratchBuffers) {
	if begin >= end {
		return
	}
	if !useHMM {
		e.mpCut(all, begin, end, overlay, res, ws)
		return
	}
	ws.mpSpans = ws.mpSpans[:0]
	e.mpCut(all, begin, end, overlay, &ws.mpSpans, ws)
	mpWords := ws.mpSpans
	for i := 0; i < len(mpWords); i++ {
		w := mpWords[i]
		if w.left != w.right || e.isUserSingle(all[w.left].ch) {
			*res = append(*res, w)
			continue
		}
		j := i
		for j < len(mpWords) && mpWords[j].left == mpWords[j].right && !e.isUserSingle(all[mpWords[j].left].ch) {
			j++
		}
		e.hmmCut(all, w.left, mpWords[j-1].left+1, res, ws)
		i = j - 1
	}
}

func (e *mixEngine) mpCut(all []runeInfo, begin, end int, overlay *customOverlay, res *[]wordSpan, ws *scratchBuffers) {
	n := end - begin
	seg := all[begin:end]

	if cap(ws.dagStart) < n {
		ws.dagStart = make([]int, n)
		ws.dagCount = make([]int, n)
		ws.dpWeight = make([]float64, n)
		ws.dpBest = make([]int, n)
		ws.dpHasVal = make([]bool, n)
	} else {
		ws.dagStart = ws.dagStart[:n]
		ws.dagCount = ws.dagCount[:n]
		ws.dpWeight = ws.dpWeight[:n]
		ws.dpBest = ws.dpBest[:n]
		ws.dpHasVal = ws.dpHasVal[:n]
	}
	ws.edgePool = ws.edgePool[:0]

	for i := 0; i < n; i++ {
		startIdx := len(ws.edgePool)
		child, ok := e.stepTrie(0, seg[i].ch)
		if ok {
			nd := e.nodes[child]
			ws.edgePool = append(ws.edgePool, dagEdge{nextPos: i, weight: nd.weight, hasValue: nd.hasValue})
			limit := min(n, i+maxWordLength)
			curr := child
			for j := i + 1; j < limit; j++ {
				nextChild, ok2 := e.stepTrie(curr, seg[j].ch)
				if !ok2 {
					break
				}
				curr = nextChild
				cnd := e.nodes[curr]
				if cnd.hasValue {
					ws.edgePool = append(ws.edgePool, dagEdge{nextPos: j, weight: cnd.weight, hasValue: true})
				}
			}
		} else {
			ws.edgePool = append(ws.edgePool, dagEdge{nextPos: i, hasValue: false})
		}

		if overlay != nil {
			if cands, has := overlay.byFirst[seg[i].ch]; has {
				for _, cw := range cands {
					if i+len(cw) > n || len(cw) > maxWordLength {
						continue
					}
					matched := true
					for k := 1; k < len(cw); k++ {
						if seg[i+k].ch != cw[k] {
							matched = false
							break
						}
					}
					if !matched {
						continue
					}
					targetPos := i + len(cw) - 1
					replaced := false
					for idx := startIdx; idx < len(ws.edgePool); idx++ {
						if ws.edgePool[idx].nextPos == targetPos {
							ws.edgePool[idx].weight = overlay.weight
							ws.edgePool[idx].hasValue = true
							replaced = true
							break
						}
					}
					if !replaced {
						ws.edgePool = append(ws.edgePool, dagEdge{nextPos: targetPos, weight: overlay.weight, hasValue: true})
					}
				}
			}
		}

		ws.dagStart[i] = startIdx
		ws.dagCount[i] = len(ws.edgePool) - startIdx
	}

	// Dynamic programming from right to left (MPSegment::CalcDP).
	for i := n - 1; i >= 0; i-- {
		bestW := minDouble
		bestPos := i
		bestHas := false
		edges := ws.edgePool[ws.dagStart[i] : ws.dagStart[i]+ws.dagCount[i]]
		for _, ed := range edges {
			val := 0.0
			if ed.nextPos+1 < n {
				val += ws.dpWeight[ed.nextPos+1]
			}
			if ed.hasValue {
				val += ed.weight
			} else {
				val += e.minWeight
			}
			if val > bestW {
				bestW = val
				bestPos = ed.nextPos
				bestHas = ed.hasValue
			}
		}
		ws.dpWeight[i] = bestW
		ws.dpBest[i] = bestPos
		ws.dpHasVal[i] = bestHas
	}

	for i := 0; i < n; {
		if ws.dpHasVal[i] {
			endPos := ws.dpBest[i]
			*res = append(*res, wordSpan{left: begin + i, right: begin + endPos})
			i = endPos + 1
		} else {
			*res = append(*res, wordSpan{left: begin + i, right: begin + i})
			i++
		}
	}
}

func (e *mixEngine) hmmCut(all []runeInfo, begin, end int, res *[]wordSpan, ws *scratchBuffers) {
	left := begin
	right := begin
	for right < end {
		if all[right].ch < 0x80 {
			if left != right {
				e.hmmInternalCut(all, left, right, res, ws)
			}
			left = right
			if next := sequentialLetterRule(all, left, end); next != left {
				right = next
			} else if next := numbersRule(all, left, end); next != left {
				right = next
			} else {
				right++
			}
			*res = append(*res, wordSpan{left: left, right: right - 1})
			left = right
		} else {
			right++
		}
	}
	if left != right {
		e.hmmInternalCut(all, left, right, res, ws)
	}
}

func sequentialLetterRule(all []runeInfo, begin, end int) int {
	x := all[begin].ch
	if !((x >= 'a' && x <= 'z') || (x >= 'A' && x <= 'Z')) {
		return begin
	}
	p := begin + 1
	for p < end {
		x = all[p].ch
		if (x >= 'a' && x <= 'z') || (x >= 'A' && x <= 'Z') || (x >= '0' && x <= '9') {
			p++
		} else {
			break
		}
	}
	return p
}

func numbersRule(all []runeInfo, begin, end int) int {
	x := all[begin].ch
	if x < '0' || x > '9' {
		return begin
	}
	p := begin + 1
	for p < end {
		x = all[p].ch
		if (x >= '0' && x <= '9') || x == '.' {
			p++
		} else {
			break
		}
	}
	return p
}

func (e *mixEngine) emitProb(state int, ch rune) float64 {
	if v, ok := e.hmm.emitProb[state][ch]; ok {
		return v
	}
	return minDouble
}

func (e *mixEngine) hmmInternalCut(all []runeInfo, begin, end int, res *[]wordSpan, ws *scratchBuffers) {
	xLen := end - begin
	if xLen <= 0 {
		return
	}
	xySize := xLen * 4
	if cap(ws.vWeight) < xySize {
		ws.vWeight = make([]float64, xySize)
		ws.vPath = make([]int, xySize)
	} else {
		ws.vWeight = ws.vWeight[:xySize]
		ws.vPath = ws.vPath[:xySize]
	}
	if cap(ws.vStatus) < xLen {
		ws.vStatus = make([]int, xLen)
	} else {
		ws.vStatus = ws.vStatus[:xLen]
	}

	firstRune := all[begin].ch
	for y := 0; y < 4; y++ {
		ws.vWeight[y*xLen] = e.hmm.startProb[y] + e.emitProb(y, firstRune)
		ws.vPath[y*xLen] = -1
	}

	for x := 1; x < xLen; x++ {
		ch := all[begin+x].ch
		for y := 0; y < 4; y++ {
			now := x + y*xLen
			bestW := minDouble
			bestP := hmmE
			emit := e.emitProb(y, ch)
			for preY := 0; preY < 4; preY++ {
				tmp := ws.vWeight[x-1+preY*xLen] + e.hmm.transProb[preY][y] + emit
				if tmp > bestW {
					bestW = tmp
					bestP = preY
				}
			}
			ws.vWeight[now] = bestW
			ws.vPath[now] = bestP
		}
	}

	endE := ws.vWeight[xLen-1+hmmE*xLen]
	endS := ws.vWeight[xLen-1+hmmS*xLen]
	stat := hmmS
	if endE >= endS {
		stat = hmmE
	}
	for x := xLen - 1; x >= 0; x-- {
		ws.vStatus[x] = stat
		stat = ws.vPath[x+stat*xLen]
	}

	left := begin
	for i := 0; i < xLen; i++ {
		if ws.vStatus[i]%2 == 1 {
			right := begin + i + 1
			*res = append(*res, wordSpan{left: left, right: right - 1})
			left = right
		}
	}
}
