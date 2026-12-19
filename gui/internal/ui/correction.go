package ui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/vfasky/my-ai-audio/gui/internal/history"
	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
	"github.com/vfasky/my-ai-audio/gui/internal/vocabulary"
)

// interactiveSpan is one contiguous token of a dictation sentence: either a
// clickable word or a non-interactive separator (punctuation, whitespace, symbol).
type interactiveSpan struct {
	Text  string
	Start int
	End   int
	Word  bool
}

type correctionState struct {
	open      bool
	scope     string
	entryID   uint64
	entryText string
	anchorIdx int
	selStart  int
	selEnd    int
	from      string
	to        string
	saveRule  bool
	focusSeq  uint64

	// Memoized custom dictionary words and segmented spans so 60fps hover
	// frames do zero segmentation work and zero heap allocations.
	termsPtr    *vocabulary.Term
	termsLen    int
	replPtr     *vocabulary.Replacement
	replLen     int
	customWords []string
	spansCache  map[string][]interactiveSpan
}

func (v *View) segmentedSpans(text string) []interactiveSpan {
	if text == "" {
		return nil
	}
	s := &v.Snapshot
	tp := unsafe.SliceData(s.Terms)
	tl := len(s.Terms)
	rp := unsafe.SliceData(s.Replacements)
	rl := len(s.Replacements)
	if v.corr.spansCache == nil || v.corr.termsPtr != tp || v.corr.termsLen != tl || v.corr.replPtr != rp || v.corr.replLen != rl {
		v.corr.termsPtr, v.corr.termsLen = tp, tl
		v.corr.replPtr, v.corr.replLen = rp, rl
		custom := make([]string, 0, tl+rl)
		for _, t := range s.Terms {
			if segmentation.ChineseWord(t.Term) {
				custom = append(custom, t.Term)
			}
		}
		for _, r := range s.Replacements {
			if segmentation.ChineseWord(r.To) {
				custom = append(custom, r.To)
			}
		}
		v.corr.customWords = custom
		v.corr.spansCache = make(map[string][]interactiveSpan, 32)
	}
	if cached, ok := v.corr.spansCache[text]; ok {
		return cached
	}
	if len(v.corr.spansCache) >= 256 {
		clear(v.corr.spansCache)
	}
	spans := segmentForCorrection(text, v.corr.customWords)
	v.corr.spansCache[text] = spans
	return spans
}

type spanRune struct {
	ch      rune
	byteOff int
	byteLen int
}

// segmentForCorrection splits text into lossless contiguous spans covering the
// entire string. Chinese runs are cut with local Jieba + personal vocabulary;
// Latin/numeric identifiers (including inner '.', '-', '_') stay whole;
// punctuation and whitespace remain non-clickable separators.
func segmentForCorrection(text string, custom []string) []interactiveSpan {
	if text == "" {
		return nil
	}
	runes := make([]spanRune, 0, utf8.RuneCountInString(text))
	for off, r := range text {
		runes = append(runes, spanRune{ch: r, byteOff: off, byteLen: utf8.RuneLen(r)})
	}
	n := len(runes)
	out := make([]interactiveSpan, 0, n/2+1)

	for i := 0; i < n; {
		r := runes[i].ch
		switch {
		case isASCIIAlnum(r):
			end := i + 1
			for end < n {
				c := runes[end].ch
				if isASCIIAlnum(c) {
					end++
					continue
				}
				if (c == '.' || c == '-' || c == '_') && end+1 < n && isASCIIAlnum(runes[end+1].ch) {
					end += 2
					continue
				}
				break
			}
			out = append(out, sliceSpan(text, runes, i, end, true))
			i = end

		case isNonASCIIWordRune(r):
			end := i + 1
			for end < n && isNonASCIIWordRune(runes[end].ch) {
				end++
			}
			if end-i == 1 {
				out = append(out, sliceSpan(text, runes, i, end, true))
			} else {
				chunk := text[runes[i].byteOff : runes[end-1].byteOff+runes[end-1].byteLen]
				if tokens, err := segmentation.Cut(chunk, custom...); err == nil && len(tokens) > 0 {
					for _, tok := range tokens {
						out = append(out, interactiveSpan{
							Text:  tok.Text,
							Start: i + tok.Start,
							End:   i + tok.End,
							Word:  true,
						})
					}
				} else {
					out = append(out, sliceSpan(text, runes, i, end, true))
				}
			}
			i = end

		default:
			end := i + 1
			for end < n && !isASCIIAlnum(runes[end].ch) && !isNonASCIIWordRune(runes[end].ch) {
				end++
			}
			out = append(out, sliceSpan(text, runes, i, end, false))
			i = end
		}
	}
	return out
}

func sliceSpan(text string, runes []spanRune, start, end int, word bool) interactiveSpan {
	bStart := runes[start].byteOff
	bEnd := runes[end-1].byteOff + runes[end-1].byteLen
	return interactiveSpan{
		Text:  text[bStart:bEnd],
		Start: start,
		End:   end,
		Word:  word,
	}
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isNonASCIIWordRune(r rune) bool {
	return r >= utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsNumber(r))
}

func isInlineSpaceOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

func compactSeparatorText(s string) string {
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\r', '\n', '\t':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const maxExpandRunes = 32

func prevExpandableWord(spans []interactiveSpan, selStart, selEnd int) int {
	if selStart <= 0 || selEnd >= len(spans) {
		return -1
	}
	cand := -1
	if spans[selStart-1].Word {
		cand = selStart - 1
	} else if selStart >= 2 && isInlineSpaceOnly(spans[selStart-1].Text) && spans[selStart-2].Word {
		cand = selStart - 2
	}
	if cand >= 0 && spans[selEnd].End-spans[cand].Start <= maxExpandRunes {
		return cand
	}
	return -1
}

func nextExpandableWord(spans []interactiveSpan, selStart, selEnd int) int {
	if selStart < 0 || selEnd+1 >= len(spans) {
		return -1
	}
	cand := -1
	if spans[selEnd+1].Word {
		cand = selEnd + 1
	} else if selEnd+2 < len(spans) && isInlineSpaceOnly(spans[selEnd+1].Text) && spans[selEnd+2].Word {
		cand = selEnd + 2
	}
	if cand >= 0 && spans[cand].End-spans[selStart].Start <= maxExpandRunes {
		return cand
	}
	return -1
}

func spanRangeNormalized(fullText string, startRune, endRune int) string {
	rs := []rune(fullText)
	if startRune < 0 || endRune > len(rs) || startRune >= endRune {
		return ""
	}
	return strings.Join(strings.Fields(string(rs[startRune:endRune])), " ")
}

// correctableText renders a dictation transcript segmented into clickable
// inline words, opening a frosted correction popover anchored right to the
// clicked word.
func (v *View) correctableText(c *ui.Context, scope string, e history.Entry, compact bool, maxLines int) ui.Element {
	pal := palOf(c)
	fullText := e.Text()
	if e.State == history.Recording {
		shown := fullText
		if compact {
			shown = strings.Join(strings.Fields(fullText), " ")
		}
		el := ui.Text(c, shown).FontSize(14).LineHeight(1.55).TextColor(pal.text)
		if compact {
			el.FontWeight(550)
		} else {
			el.Selectable()
		}
		if maxLines > 0 {
			el.MaxLines(maxLines)
		}
		return el
	}

	spans := v.segmentedSpans(fullText)
	if v.corr.open && v.corr.scope == scope && v.corr.entryID == e.ID {
		if v.corr.entryText != fullText || v.corr.anchorIdx >= len(spans) || v.corr.selStart < 0 || v.corr.selEnd >= len(spans) {
			v.corr.open = false
		}
	}
	activeHere := v.corr.open && v.corr.scope == scope && v.corr.entryID == e.ID

	var activeAnchorEl, clickedAnchorEl ui.Element
	hasActiveAnchor, hasClickedAnchor := false, false
	clickedWord := -1

	para := ui.Text(c.Key("seg-"+scope), "").FontSize(14).LineHeight(1.55).TextColor(pal.text)
	if compact {
		para.FontWeight(550)
	}
	if maxLines > 0 {
		para.MaxLines(maxLines)
	}
	para.Children(func() {
		for i, sp := range spans {
			shown := sp.Text
			if compact && !sp.Word {
				shown = compactSeparatorText(shown)
			}
			if !sp.Word {
				if activeHere && i >= v.corr.selStart && i <= v.corr.selEnd {
					ui.Text(c.Key(i), shown).Background(pal.badgePeach).TextColor(pal.badgePeachFg)
				} else {
					ui.Text(c.Key(i), shown)
				}
				continue
			}

			w := ui.Text(c.Key(i), shown).Cursor(ui.CursorPointer).Radius(5).Focusable()
			selected := activeHere && i >= v.corr.selStart && i <= v.corr.selEnd
			hovered := w.Hovered()
			switch {
			case selected:
				w.Background(pal.badgePeach).TextColor(pal.badgePeachFg)
			case hovered:
				w.Background(pal.orangeSoft).TextColor(pal.text)
			}
			if w.Clicked() {
				clickedWord = i
				clickedAnchorEl = w
				hasClickedAnchor = true
			}
			if activeHere && i == v.corr.anchorIdx {
				activeAnchorEl = w
				hasActiveAnchor = true
			}
		}
	})

	anchorEl := activeAnchorEl
	hasAnchor := hasActiveAnchor
	if clickedWord >= 0 {
		if activeHere && v.corr.anchorIdx == clickedWord {
			v.corr.open = false
			activeHere = false
		} else {
			v.corr.open = true
			v.corr.scope = scope
			v.corr.entryID = e.ID
			v.corr.entryText = fullText
			v.corr.anchorIdx = clickedWord
			v.corr.selStart = clickedWord
			v.corr.selEnd = clickedWord
			v.corr.from = spans[clickedWord].Text
			v.corr.to = ""
			v.corr.saveRule = true
			v.corr.focusSeq++
			activeHere = true
			anchorEl = clickedAnchorEl
			hasAnchor = hasClickedAnchor
		}
	}

	if activeHere && hasAnchor {
		v.correctionPopover(c, scope, anchorEl, e, spans)
	}
	return para
}

func (v *View) correctionPopover(c *ui.Context, scope string, anchor ui.Element, e history.Entry, spans []interactiveSpan) {
	pal := palOf(c)
	dark := c.Theme().Dark
	popBg := pick(dark, ui.RGBA(22, 26, 38, 0.98), ui.RGBA(255, 255, 255, 0.98))
	popBorder := pick(dark, ui.RGBA(255, 255, 255, 0.15), ui.RGBA(204, 214, 236, 0.92))
	fullText := e.Text()
	ui.PopoverBase(c, anchor, &v.corr.open, func(panel ui.Element) {
		if scope == "ov" {
			panel.AttachTo(anchor, ui.AnchorTopStart, ui.AnchorBottomStart)
		}
		panel.AttachEdgeMargin(82).Width(356).Margin(8, 0, 8, 0).Padding(14, 16).Gap(11).Radius(22).
			Background(popBg).Border(1, popBorder).
			Shadow(0, 16, 40, 0, pal.popoverShadow)

		prevIdx := prevExpandableWord(spans, v.corr.selStart, v.corr.selEnd)
		nextIdx := nextExpandableWord(spans, v.corr.selStart, v.corr.selEnd)
		expanded := v.corr.selStart != v.corr.anchorIdx || v.corr.selEnd != v.corr.anchorIdx

		// Header row: title + 1-click adjacent word merge chips.
		ui.Row(c).Gap(6).Wrap().GapY(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconSparkle).Size(13.5, 13.5).TextColor(pal.orange)
			ui.Text(c, "分词纠错").FontSize(13).FontWeight(650).TextColor(pal.text).SingleLine()
			ui.Box(c).Grow(1)
			if prevIdx >= 0 {
				lbl := "+ " + spans[prevIdx].Text
				if mergeChip(c, "corr-prev", lbl, "向前并入 "+spans[prevIdx].Text) {
					v.corr.selStart = prevIdx
					v.corr.from = spanRangeNormalized(fullText, spans[v.corr.selStart].Start, spans[v.corr.selEnd].End)
				}
			}
			if nextIdx >= 0 {
				lbl := spans[nextIdx].Text + " +"
				if mergeChip(c, "corr-next", lbl, "向后并入 "+spans[nextIdx].Text) {
					v.corr.selEnd = nextIdx
					v.corr.from = spanRangeNormalized(fullText, spans[v.corr.selStart].Start, spans[v.corr.selEnd].End)
				}
			}
			if expanded {
				if mergeChip(c, "corr-reset", "重置", "重置选词范围") {
					v.corr.selStart, v.corr.selEnd = v.corr.anchorIdx, v.corr.anchorIdx
					v.corr.from = spans[v.corr.anchorIdx].Text
				}
			}
		})

		// Conversion inputs: original word -> intended replacement.
		var inFrom, inTo ui.Element
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			inFrom = ui.TextInput(c.Key(fmt.Sprintf("corr-from-%d", v.corr.focusSeq)), &v.corr.from).
				Placeholder("原词").Width(116).Label("纠错原词")
			ui.Text(c, "→").FontSize(14).TextColor(pal.muted).Shrink(0)
			inTo = ui.TextInput(c.Key(fmt.Sprintf("corr-to-%d", v.corr.focusSeq)), &v.corr.to).
				Placeholder("输入正确词").Grow(1).Basis(0).Label("纠正为").AutoFocus()
		})

		// Rule persistence toggle + action buttons.
		fromTrim := strings.TrimSpace(v.corr.from)
		toTrim := strings.TrimSpace(v.corr.to)
		invalid := fromTrim == "" || toTrim == "" || fromTrim == toTrim
		submitted := inTo.Submitted() || inFrom.Submitted()

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c.Key("corr-rule"), &v.corr.saveRule, "同时加入固定纠错").
				FontSize(12).TextColor(pal.subtle)
			ui.Box(c).Grow(1)
			if smallPill(c, "corr-cancel", "取消", pillGhost, nil, false) {
				v.corr.open = false
			}
			if (smallPill(c, "corr-submit", "纠正", pillPrimary, iconCheck, invalid) || submitted) && !invalid {
				startRune := spans[v.corr.selStart].Start
				endRune := spans[v.corr.selEnd].End
				req := HistoryCorrection{
					EntryID:   e.ID,
					StartRune: startRune,
					EndRune:   endRune,
					From:      fromTrim,
					To:        toTrim,
					SaveRule:  v.corr.saveRule,
				}
				v.corr.open = false
				v.historyCorrected = e.ID
				if v.Actions.CorrectHistory != nil {
					v.Actions.CorrectHistory(req)
				}
			}
		})
	})
}

func mergeChip(c *ui.Context, key, label, a11y string) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Height(24).PaddingX(9).Radius(12).Shrink(0).
		Background(pal.pill).Border(1, pal.pillBorder).Label(a11y)
	if b.Hovered() {
		b.Background(pal.pillHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(550).TextColor(pal.subtle).SingleLine().MaxWidth(96)
	})
	return b.Clicked()
}
