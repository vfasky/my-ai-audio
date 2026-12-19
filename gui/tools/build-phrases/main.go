// Command build-phrases compiles pinned phrase-pinyin-data polyphone readings.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

const (
	pinnedURL    = "https://github.com/mozillazg/phrase-pinyin-data/blob/99b9fa87503f6598c94dd7c083c170b71675410b/pinyin.txt"
	pinnedSHA256 = "8dc18f4d07772759d8a96ca3a0882d5aa8b5db012fe654c71ed5e48a6a457aa8"
)

var toneReplacer = strings.NewReplacer(
	"ā", "a", "á", "a", "ǎ", "a", "à", "a",
	"ē", "e", "é", "e", "ě", "e", "è", "e",
	"ō", "o", "ó", "o", "ǒ", "o", "ò", "o",
	"ī", "i", "í", "i", "ǐ", "i", "ì", "i",
	"ū", "u", "ú", "u", "ǔ", "u", "ù", "u",
	"ǖ", "v", "ǘ", "v", "ǚ", "v", "ǜ", "v", "ü", "v",
	"ń", "n", "ň", "n", "ǹ", "n",
	"ḿ", "m",
)

type phraseRow struct {
	term     string
	readings string
}

type manifest struct {
	Version      int    `json:"version"`
	SourceURL    string `json:"source_url"`
	License      string `json:"license"`
	InputSHA256  string `json:"input_sha256"`
	OutputSHA256 string `json:"output_sha256"`
	InputRows    int    `json:"input_rows"`
	Phrases      int    `json:"phrases"`
}

func stripTone(s string) string {
	out := toneReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range out {
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		} else if r >= '0' && r <= '9' {
			continue
		} else {
			return ""
		}
	}
	res := b.String()
	if len(res) == 0 || len(res) > 8 {
		return ""
	}
	return res
}

func main() {
	in := flag.String("in", "", "pinyin.txt from pinned phrase-pinyin-data revision")
	out := flag.String("out", "internal/phonetics/data", "output directory")
	flag.Parse()
	if *in == "" {
		flag.Usage()
		os.Exit(2)
	}
	raw, err := os.ReadFile(*in)
	must(err)
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != pinnedSHA256 {
		panic("input does not match pinned phrase-pinyin-data SHA256")
	}

	args := pinyin.NewArgs()
	args.Heteronym = true
	charCache := map[rune][]string{}
	charReadings := func(r rune) []string {
		if v, ok := charCache[r]; ok {
			return v
		}
		ps := pinyin.SinglePinyin(r, args)
		var dedup []string
		for _, p := range ps {
			if !slices.Contains(dedup, p) {
				dedup = append(dedup, p)
			}
		}
		charCache[r] = dedup
		return dedup
	}

	inputRows := 0
	phrases := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		inputRows++
		term := strings.TrimSpace(line[:colon])
		runes := []rune(term)
		if len(runes) < 2 || len(runes) > 8 {
			continue
		}
		sylRaw := strings.Fields(line[colon+1:])
		if len(sylRaw) != len(runes) {
			continue
		}
		valid := true
		hasPolyphone := false
		syllables := make([]string, len(runes))
		for i, r := range runes {
			if !unicode.Is(unicode.Han, r) {
				valid = false
				break
			}
			s := stripTone(sylRaw[i])
			allowed := charReadings(r)
			if s == "" || len(allowed) == 0 || !slices.Contains(allowed, s) {
				valid = false
				break
			}
			if len(allowed) > 1 {
				hasPolyphone = true
			}
			syllables[i] = s
		}
		if !valid || !hasPolyphone {
			continue
		}
		phrases[term] = strings.Join(syllables, " ")
	}

	rows := make([]phraseRow, 0, len(phrases))
	for term, rd := range phrases {
		rows = append(rows, phraseRow{term: term, readings: rd})
	}
	slices.SortFunc(rows, func(a, b phraseRow) int {
		return strings.Compare(a.term, b.term)
	})

	var compressed bytes.Buffer
	zw, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	must(err)
	bw := bufio.NewWriter(zw)
	for _, r := range rows {
		_, err := fmt.Fprintf(bw, "%s\t%s\n", r.term, r.readings)
		must(err)
	}
	must(bw.Flush())
	must(zw.Close())

	must(os.MkdirAll(*out, 0o755))
	must(os.WriteFile(filepath.Join(*out, "phrases.tsv.gz"), compressed.Bytes(), 0o644))
	outSum := sha256.Sum256(compressed.Bytes())

	m := manifest{
		Version:      1,
		SourceURL:    pinnedURL,
		License:      "MIT",
		InputSHA256:  hex.EncodeToString(sum[:]),
		OutputSHA256: hex.EncodeToString(outSum[:]),
		InputRows:    inputRows,
		Phrases:      len(rows),
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(*out, "manifest.json"), append(mb, '\n'), 0o644))
	fmt.Printf("phrases: %d input rows -> %d polyphonic phrases, %d compressed bytes\n", inputRows, len(rows), compressed.Len())
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
