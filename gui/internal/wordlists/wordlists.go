// Package wordlists owns versioned, read-only public vocabulary data.
package wordlists

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Disabled flags make both packs enabled for new installations and old settings.
// Only these two packs are shipped; the config is copied when a session starts.
type Config struct {
	BaseDisabled bool `json:"base_disabled,omitempty"`
	ITDisabled   bool `json:"it_disabled,omitempty"`
}

func (c Config) Enabled(source string) bool {
	switch source {
	case "base":
		return !c.BaseDisabled
	case "it":
		return !c.ITDisabled
	}
	return false
}

type Source struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	License      string `json:"license"`
	InputSHA256  string `json:"input_sha256"`
	OutputSHA256 string `json:"output_sha256"`
	InputRows    int    `json:"input_rows"`
	Terms        int    `json:"terms"`
	MinFrequency int    `json:"min_frequency"`
}

// Entry has precompiled character readings, not guessed phrase-level readings.
// Rank is log-normalized within its source; it is never a confidence score.
type Entry struct {
	Term      string
	Source    string
	Frequency int
	Rank      int
	Readings  [][]string
}

//go:embed data/*.tsv.gz data/manifest.json
var data embed.FS

var catalog = sync.OnceValues(func() ([]Source, error) {
	b, err := data.ReadFile("data/manifest.json")
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Version int      `json:"version"`
		Sources []Source `json:"sources"`
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		return nil, err
	}
	if manifest.Version != 1 || len(manifest.Sources) != 2 {
		return nil, errors.New("wordlists: invalid manifest")
	}
	return manifest.Sources, nil
})

// Catalog reads only the small manifest; it does not inflate or index word lists.
func Catalog() []Source {
	sources, err := catalog()
	if err != nil {
		return nil
	}
	return append([]Source(nil), sources...)
}

// Load reads the embedded snapshot and validates it. Call from a background
// worker and retain its index; no files, network or user vocabulary are modified.
func Load() ([]Entry, error) {
	sources, err := catalog()
	if err != nil {
		return nil, err
	}
	total := 0
	for _, s := range sources {
		total += max(0, s.Terms)
	}
	entries := make([]Entry, 0, total)
	intern := newSyllableInterner()
	for _, source := range sources {
		blob, err := data.ReadFile("data/" + source.ID + ".tsv.gz")
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(blob)
		if hex.EncodeToString(hash[:]) != source.OutputSHA256 {
			return nil, errors.New("wordlists: digest mismatch")
		}
		rows, err := decodeWithInterner(blob, source, intern)
		if err != nil {
			return nil, err
		}
		entries = append(entries, rows...)
	}
	return entries, nil
}

type syllableInterner struct {
	strs    map[string]string
	singles map[string][]string
}

func newSyllableInterner() *syllableInterner {
	return &syllableInterner{
		strs:    make(map[string]string, 512),
		singles: make(map[string][]string, 512),
	}
}

func (in *syllableInterner) str(b []byte) string {
	if s, ok := in.strs[string(b)]; ok {
		return s
	}
	s := string(b)
	in.strs[s] = s
	return s
}

func (in *syllableInterner) single(b []byte) []string {
	if sl, ok := in.singles[string(b)]; ok {
		return sl
	}
	s := in.str(b)
	sl := []string{s}
	in.singles[s] = sl
	return sl
}

func decode(blob []byte, source Source) ([]Entry, error) {
	return decodeWithInterner(blob, source, newSyllableInterner())
}

func decodeWithInterner(blob []byte, source Source, intern *syllableInterner) ([]Entry, error) {
	reader, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	// Compiled inputs are under 10 MiB each. Bound the parser even if a bundled
	// asset is accidentally replaced with an unrelated compressed file.
	limit := &io.LimitedReader{R: reader, N: 16*1024*1024 + 1}
	scanner := bufio.NewScanner(limit)
	capHint := min(max(source.Terms, 0), 131072)
	entries := make([]Entry, 0, capHint)
	readingsSlab := make([][]string, 0, capHint*3)
	termSlab := make([]byte, 0, capHint*9)
	termOffsets := make([][2]int, 0, capHint)

	maxFrequency := 0
	var previous []byte
	for scanner.Scan() {
		line := scanner.Bytes()
		t1 := bytes.IndexByte(line, '\t')
		if t1 <= 0 {
			return nil, errors.New("wordlists: invalid row")
		}
		rest := line[t1+1:]
		t2 := bytes.IndexByte(rest, '\t')
		if t2 <= 0 || bytes.IndexByte(rest[t2+1:], '\t') >= 0 {
			return nil, errors.New("wordlists: invalid row")
		}
		termBytes := line[:t1]
		freqBytes := rest[:t2]
		readBytes := rest[t2+1:]

		frequency, ok := parsePositiveInt(freqBytes)
		if !ok || frequency < source.MinFrequency || frequency > 1_000_000_000 {
			return nil, errors.New("wordlists: invalid frequency")
		}
		if !utf8.Valid(termBytes) || bytes.Compare(termBytes, previous) <= 0 {
			return nil, errors.New("wordlists: invalid or unsorted term")
		}
		n := 0
		for off := 0; off < len(termBytes); {
			r, sz := utf8.DecodeRune(termBytes[off:])
			if !unicode.Is(unicode.Han, r) {
				return nil, errors.New("wordlists: non-Han term")
			}
			n++
			off += sz
		}
		if n < 2 || n > 8 {
			return nil, errors.New("wordlists: invalid or unsorted term")
		}

		rStart := len(readingsSlab)
		rem := readBytes
		for len(rem) > 0 {
			for len(rem) > 0 && (rem[0] == ' ' || rem[0] == '\t' || rem[0] == '\r') {
				rem = rem[1:]
			}
			if len(rem) == 0 {
				break
			}
			end := 0
			for end < len(rem) && rem[end] != ' ' && rem[end] != '\t' && rem[end] != '\r' {
				end++
			}
			syl := rem[:end]
			rem = rem[end:]

			if bytes.IndexByte(syl, '/') < 0 {
				if !validReadingBytes(syl) {
					return nil, errors.New("wordlists: invalid reading")
				}
				readingsSlab = append(readingsSlab, intern.single(syl))
			} else {
				cnt := bytes.Count(syl, []byte{'/'}) + 1
				multi := make([]string, 0, cnt)
				srem := syl
				for {
					slash := bytes.IndexByte(srem, '/')
					var part []byte
					if slash < 0 {
						part = srem
					} else {
						part = srem[:slash]
					}
					if !validReadingBytes(part) {
						return nil, errors.New("wordlists: invalid reading")
					}
					multi = append(multi, intern.str(part))
					if slash < 0 {
						break
					}
					srem = srem[slash+1:]
				}
				readingsSlab = append(readingsSlab, multi)
			}
		}
		rEnd := len(readingsSlab)
		if rEnd-rStart != n {
			return nil, errors.New("wordlists: reading count mismatch")
		}

		tStart := len(termSlab)
		termSlab = append(termSlab, termBytes...)
		tEnd := len(termSlab)
		previous = termSlab[tStart:tEnd]
		termOffsets = append(termOffsets, [2]int{tStart, tEnd})

		entries = append(entries, Entry{
			Source:    source.ID,
			Frequency: frequency,
			Readings:  readingsSlab[rStart:rEnd:rEnd],
		})
		maxFrequency = max(maxFrequency, frequency)
		if len(entries) > source.Terms {
			return nil, errors.New("wordlists: excessive entries")
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if limit.N <= 0 || len(entries) != source.Terms {
		return nil, fmt.Errorf("wordlists: count mismatch for %s", source.ID)
	}
	allTerms := string(termSlab)
	denom := math.Log1p(float64(maxFrequency))
	for i := range entries {
		off := termOffsets[i]
		entries[i].Term = allTerms[off[0]:off[1]]
		entries[i].Rank = int(math.Round(100 * math.Log1p(float64(entries[i].Frequency)) / denom))
	}
	return entries, nil
}

func parsePositiveInt(b []byte) (int, bool) {
	if len(b) == 0 || len(b) > 10 {
		return 0, false
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func validReadingBytes(b []byte) bool {
	if len(b) == 0 || len(b) > 8 {
		return false
	}
	for _, c := range b {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}
