package learning

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// InferStyleHabits deterministically detects consistent formatting and
// punctuation preferences across an application's user edits (>= 2 consistent
// edits with >= 75% agreement), working offline with zero model latency.
func InferStyleHabits(exemplars []Exemplar) string {
	if len(exemplars) < 2 {
		return ""
	}
	var (
		addSpace, removeSpace      int
		stripTrailingStop, addStop int
		halfwidthPunct, fullwidth  int
		bulletAdded                int
	)

	for _, ex := range exemplars {
		origSpace := countCJKASCIISpaces(ex.Original)
		editSpace := countCJKASCIISpaces(ex.Edited)
		if hasMixedCJKASCII(ex.Edited) {
			if editSpace > origSpace {
				addSpace++
			} else if editSpace == 0 && origSpace > 0 {
				removeSpace++
			} else if editSpace == 0 && hasTightCJKASCII(ex.Edited) {
				removeSpace++
			} else if editSpace > 0 && !hasTightCJKASCII(ex.Edited) {
				addSpace++
			}
		}

		if !strings.Contains(ex.Edited, "\n") {
			origStop := endsWithFullStop(ex.Original)
			editStop := endsWithFullStop(ex.Edited)
			if origStop && !editStop {
				stripTrailingStop++
			} else if !origStop && editStop {
				addStop++
			}
		}

		origHalf, origFull := countPunctWidth(ex.Original)
		editHalf, editFull := countPunctWidth(ex.Edited)
		if editHalf > origHalf && editFull < origFull {
			halfwidthPunct++
		} else if editFull > origFull && editHalf < origHalf {
			fullwidth++
		}

		if !hasBullets(ex.Original) && hasBullets(ex.Edited) {
			bulletAdded++
		}
	}

	var rules []string
	if addSpace >= 2 && float64(addSpace)/float64(addSpace+removeSpace) >= 0.75 {
		rules = append(rules, "中英文与数字之间保留空格")
	} else if removeSpace >= 2 && float64(removeSpace)/float64(addSpace+removeSpace) >= 0.75 {
		rules = append(rules, "中英文之间不加空格")
	}

	if stripTrailingStop >= 2 && float64(stripTrailingStop)/float64(stripTrailingStop+addStop) >= 0.75 {
		rules = append(rules, "单句结尾省略句号")
	} else if addStop >= 2 && float64(addStop)/float64(stripTrailingStop+addStop) >= 0.75 {
		rules = append(rules, "句末保留完整句号")
	}

	if halfwidthPunct >= 2 && halfwidthPunct > fullwidth*2 {
		rules = append(rules, "优先使用半角英文标点")
	} else if fullwidth >= 2 && fullwidth > halfwidthPunct*2 {
		rules = append(rules, "统一使用中文全角标点")
	}

	if bulletAdded >= 2 {
		rules = append(rules, "多项要点分行并用列表呈现")
	}

	return strings.Join(rules, "；")
}

// ConsolidationPrompt builds a compact prompt asking a local or remote LLM to
// distill recent user edits in appName into a single user-editable style rule.
func ConsolidationPrompt(appName string, exemplars []Exemplar) string {
	if len(exemplars) == 0 {
		return ""
	}
	var b strings.Builder
	label := strings.TrimSpace(appName)
	if label == "" {
		label = "当前应用"
	}
	fmt.Fprintf(&b, "请根据用户在「%s」中对语音转写文本的修改记录，归纳出一条简短的排版与文风偏好规则（不超过 50 个汉字）。只描述标点、中英文空格、大小写、句尾句号、换行或精炼度等格式习惯，绝对不要包含任何具体人名、业务内容或事实。只输出规则本身，不要解释。\n", label)
	start := max(0, len(exemplars)-6)
	for i, ex := range exemplars[start:] {
		fmt.Fprintf(&b, "%d. 原稿：%s\n   修改后：%s\n", i+1, ex.Original, ex.Edited)
	}
	return b.String()
}

// SanitizeConsolidatedStyle validates and cleans an LLM-generated style rule so
// prompt markup, multi-paragraph explanations, or oversized outputs are rejected.
func SanitizeConsolidatedStyle(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.Trim(s, "\"'`「」“”•-* ")
	s = strings.TrimPrefix(s, "规则：")
	s = strings.TrimPrefix(s, "偏好：")
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < 4 || n > 90 || strings.ContainsAny(s, "<>{}[]") {
		return ""
	}
	return s
}

func hasMixedCJKASCII(s string) bool {
	hasHan, hasASCII := false, false
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			hasHan = true
		} else if isASCIIWord(r) {
			hasASCII = true
		}
		if hasHan && hasASCII {
			return true
		}
	}
	return false
}

func countCJKASCIISpaces(s string) int {
	rs := []rune(s)
	n := 0
	for i := 1; i+1 < len(rs); i++ {
		if rs[i] == ' ' {
			if (unicode.Is(unicode.Han, rs[i-1]) && isASCIIWord(rs[i+1])) ||
				(isASCIIWord(rs[i-1]) && unicode.Is(unicode.Han, rs[i+1])) {
				n++
			}
		}
	}
	return n
}

func hasTightCJKASCII(s string) bool {
	rs := []rune(s)
	for i := 0; i+1 < len(rs); i++ {
		if (unicode.Is(unicode.Han, rs[i]) && isASCIIWord(rs[i+1])) ||
			(isASCIIWord(rs[i]) && unicode.Is(unicode.Han, rs[i+1])) {
			return true
		}
	}
	return false
}

func endsWithFullStop(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasSuffix(s, "。") || strings.HasSuffix(s, ".")
}

func countPunctWidth(s string) (half, full int) {
	for _, r := range s {
		switch r {
		case ',', '.', ':', ';', '!', '?':
			half++
		case '，', '。', '：', '；', '！', '？':
			full++
		}
	}
	return half, full
}

func hasBullets(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "• ") || strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "1. ") {
			return true
		}
	}
	return false
}
