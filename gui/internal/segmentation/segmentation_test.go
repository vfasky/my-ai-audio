package segmentation

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yanyiwu/gojieba"
)

func TestCutPreservesUnicodeOffsetsAndConcurrentCalls(t *testing.T) {
	const text = "🙂下午我们讨论一致科技的发布计划，大家意见很一致\nGo Voice 26"
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			tokens, err := Cut(text)
			if err != nil {
				t.Error(err)
				return
			}
			var b strings.Builder
			runes := []rune(text)
			end := 0
			for _, token := range tokens {
				if token.Start != end || token.End > len(runes) || string(runes[token.Start:token.End]) != token.Text {
					t.Errorf("bad offset: %+v", token)
					return
				}
				b.WriteString(token.Text)
				end = token.End
			}
			if b.String() != text {
				t.Errorf("lost text: %q", b.String())
			}
		})
	}
	wg.Wait()
}

func TestCustomWordsAreScopedAndResetBuiltInDictionary(t *testing.T) {
	text := "请打开幻羽词境后台，大家意见一致"
	base, err := Cut(text)
	if err != nil {
		t.Fatal(err)
	}
	custom, err := Cut(text, "幻羽词境", "一致", "幻羽词境", "Go Voice")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, token := range custom {
		found = found || token.Text == "幻羽词境"
	}
	if !found {
		t.Fatalf("custom term split: %+v", custom)
	}
	after, err := Cut(text)
	if err != nil || !slices.Equal(base, after) {
		t.Fatalf("dictionary leaked: before=%+v after=%+v err=%v", base, after, err)
	}
}

func TestCustomSnapshotsAreSafeWhenConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for _, word := range []string{"幻羽词境", "星潮语盒", "幻羽词境"} {
		wg.Go(func() {
			tokens, err := Cut("请打开"+word+"后台", word)
			if err != nil {
				t.Error(err)
				return
			}
			if !slices.ContainsFunc(tokens, func(token Token) bool { return token.Text == word }) {
				t.Errorf("snapshot lost %s: %+v", word, tokens)
			}
		})
	}
	wg.Wait()
}

func TestMissingDictionaryIsAnError(t *testing.T) {
	if _, err := pathsIn(t.TempDir()); err == nil {
		t.Fatal("missing dictionaries accepted")
	}
}

// Run by the package gate with the installed resource directory. This checks
// real dictionaries independently of the source module-cache location.
func TestPackagedDictionaries(t *testing.T) {
	dir := os.Getenv("GOVOICE_JIEBA_TEST_DIR")
	if dir == "" {
		t.Skip("package gate only")
	}
	paths, err := pathsIn(filepath.Clean(dir))
	if err != nil {
		t.Fatal(err)
	}
	j := gojieba.NewJieba(paths...)
	defer j.Free()
	if words := j.Cut("大家意见一致", true); strings.Join(words, "/") != "大家/意见/一致" {
		t.Fatalf("bad packaged dictionaries: %v", words)
	}
}

func TestParityWithGoJieba(t *testing.T) {
	paths, err := dictionaryPaths()
	if err != nil {
		t.Fatal(err)
	}
	j := gojieba.NewJieba(paths...)
	defer j.Free()

	samples := []string{
		"🙂下午我们讨论一致科技的发布计划，大家意见很一致\nGo Voice 26",
		"请先进行初始话，再把字符船转换成数组，联系一致科技确认接口参数。",
		"云计算与区块链版本 3.14.15 在 GPT4o 和 iPhone16 上运行良好！",
		"施玉宝与公域托客，今天下午三点半在杭州西湖区开会。",
		"他来到了网易杭研大厦，研究生命起源与星潮语盒。",
	}
	for _, s := range samples {
		for _, hmm := range []bool{true, false} {
			want := j.Cut(s, hmm)
			var tokens []Token
			if hmm {
				tokens, err = Cut(s)
			} else {
				tokens, err = CutKnown(s)
			}
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(tokens))
			for i, tok := range tokens {
				got[i] = tok.Text
			}
			if !slices.Equal(got, want) {
				t.Fatalf("mismatch (hmm=%v) for %q:\n got: %q\nwant: %q", hmm, s, got, want)
			}
		}
	}

	j.AddWordEx("幻羽词境", 100000, "nz")
	j.AddWordEx("一致", 100000, "nz")
	customText := "请打开幻羽词境后台，大家意见一致"
	wantCustom := j.Cut(customText, true)
	gotTokens, err := Cut(customText, "幻羽词境", "一致")
	if err != nil {
		t.Fatal(err)
	}
	gotCustom := make([]string, len(gotTokens))
	for i, tok := range gotTokens {
		gotCustom[i] = tok.Text
	}
	if !slices.Equal(gotCustom, wantCustom) {
		t.Fatalf("custom mismatch:\n got: %q\nwant: %q", gotCustom, wantCustom)
	}
}

func BenchmarkCutCustomSnapshots(b *testing.B) {
	const text = "请先进行初始话，再把字符船转换成数组，联系一致科技确认幻羽词境接口参数。"
	if err := Warmup(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	i := 0
	snapshots := [][]string{
		{"伊智", "幻羽词境"},
		{"星潮语盒", "私域宝"},
		nil,
	}
	for b.Loop() {
		if _, err := Cut(text, snapshots[i%len(snapshots)]...); err != nil {
			b.Fatal(err)
		}
		i++
	}
}
