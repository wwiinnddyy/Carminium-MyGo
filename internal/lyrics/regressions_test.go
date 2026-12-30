package lyrics

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"testing"
	"time"
)

func TestParseLRCEnhancedClusteringOffsetSingerBG(t *testing.T) {
	raw := "[offset:-500]\n[00:05.00][s:Alice]<00:05.00>Hel<00:05.50>lo\n[00:05.00]ハロー\n[00:05.00]你好\n[00:07.00][bg]ooh\n"
	lines := ParseLRC(raw)
	if len(lines) < 2 {
		t.Fatalf("expected >=2 lines, got %+v", lines)
	}
	l0 := lines[0]
	if l0.At != 5500*time.Millisecond {
		t.Fatalf("offset not applied: got %v want 5.5s", l0.At)
	}
	if l0.Singer != "Alice" {
		t.Fatalf("singer = %q, want Alice", l0.Singer)
	}
	if l0.Text != "Hello" || l0.Translation == "" {
		t.Fatalf("same-timestamp clustering failed: %+v", l0)
	}
	if len(l0.Words) != 2 {
		t.Fatalf("enhanced LRC words = %+v, want 2", l0.Words)
	}
	foundBG := false
	for _, ln := range lines {
		if ln.Background && ln.Text == "ooh" {
			foundBG = true
		}
	}
	if !foundBG {
		t.Fatalf("background vocal tag not parsed: %+v", lines)
	}
}

func TestIsCreditWithFiltersDelimiters(t *testing.T) {
	if !IsCreditWithFilters("作词：张三", "作曲，作词") {
		t.Fatal("Chinese comma delimiter failed")
	}
	if !IsCreditWithFilters("Mix: Bob", "Master,Mix") {
		t.Fatal("ASCII comma delimiter failed")
	}
	if !IsCreditWithFilters("Arranged by Foo", "Producer\nArranged") {
		t.Fatal("newline delimiter failed")
	}
	filter := CompileCreditFilter("Mix,Music Director")
	if !filter.Matches("MUSIC DIRECTOR: A") || filter.Matches("Mixing colors") {
		t.Fatal("credit matching must respect complete multi-word prefixes")
	}
	if IsCreditWithFilters("Hello world", "作曲，作词") {
		t.Fatal("false positive on normal lyric")
	}
}

func TestDecryptKRCAndLanguage(t *testing.T) {
	plain := "[language:" + base64.StdEncoding.EncodeToString([]byte(`{"content":[{"type":1,"lyricContent":[["你好"]]}]}`)) + "]\n[1000,2000]<0,500,0>Hello\n"
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write([]byte(plain))
	_ = zw.Close()

	enc := make([]byte, 4+zbuf.Len())
	copy(enc[:4], "krc1")
	for i, b := range zbuf.Bytes() {
		enc[4+i] = b ^ krcXORKey[i%len(krcXORKey)]
	}
	got := DecryptKRC(enc)
	if got != plain {
		t.Fatalf("DecryptKRC mismatch: %q", got)
	}
	trans, _ := ParseKRCLanguage(got, 1)
	if len(trans) != 1 || trans[0] != "你好" {
		t.Fatalf("ParseKRCLanguage = %+v", trans)
	}
	if s := FormatEnhancedLRC(65430); s != "[01:05.430]" {
		t.Fatalf("FormatEnhancedLRC = %q", s)
	}
}

func TestParseTTMLAdvancedFeatures(t *testing.T) {
	ttml := `<tt><body>
<metadata><ttm:agent xml:id="v1"><ttm:name>Alice</ttm:name></ttm:agent><ttm:agent xml:id="v2"><ttm:name>Bob</ttm:name></ttm:agent></metadata>
<div><p begin="00:01.000" end="00:04.000" ttm:agent="v1"><span begin="00:01.000" end="00:02.000">Hello</span> <span begin="00:02.000" end="00:03.000">World</span><span ttm:role="x-roman">haro</span><span ttm:role="x-translation">你好世界</span><span ttm:role="x-bg"><span begin="00:03.000" end="00:04.000">yeah</span></span></p></div>
</body></tt>`
	lines := parseTTML(ttml)
	if len(lines) != 2 {
		t.Fatalf("expected main + bg lines, got %+v", lines)
	}
	if lines[0].Text != "Hello World" {
		t.Fatalf("gapBefore space lost: %q", lines[0].Text)
	}
	if lines[0].Singer != "Alice" || lines[0].Romaji != "haro" || lines[0].Translation != "你好世界" {
		t.Fatalf("TTML metadata lost: %+v", lines[0])
	}
	if !lines[1].Background || lines[1].Text != "yeah" {
		t.Fatalf("TTML x-bg line wrong: %+v", lines[1])
	}
}
