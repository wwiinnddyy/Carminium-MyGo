package lyrics

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestStructuredAMLLAndMalformedFallback(t *testing.T) {
	body := "[00:01.00][s:2|Two]<00:01.00>字<00:02.00>\n"
	raw := body + `[amll-ttml]{"v":1,"lines":[{"t":1003,"e":2000,"w":[[1003,1900,"字",[[1003,1400,"じ"]]]],"du":1,"rm":"ji","tr":"symbol","bg":{"t":1003,"e":2000,"w":[[1500,2000,"echo"]],"tr":"reply"}}]}`
	lines := ParseLRC(raw)
	if len(lines) != 2 || !lines[0].Duet || lines[0].Singer != "Two" || lines[0].Furigana != "じ" || lines[0].At != 1003*time.Millisecond || lines[0].Romaji != "ji" || lines[0].Translation != "symbol" || !lines[1].Background || lines[1].Translation != "reply" || lines[1].At != 1500*time.Millisecond {
		t.Fatalf("unexpected AMLL: %+v", lines)
	}
	if Index(lines, time.Second) != -1 || Index(lines, 1600*time.Millisecond) != 0 {
		t.Fatalf("lead displaced: %+v", lines)
	}
	fallback := ParseLRC(body + `[amll-ttml]{"v":1,"lines":[{"w":[["bad"]]}]}`)
	if len(fallback) != 1 || fallback[0].Text != "字" || fallback[0].Singer != "Two" {
		t.Fatalf("bad fallback: %+v", fallback)
	}
}

func TestEnhancedLRCOffsetsAndLegacyClustering(t *testing.T) {
	lines := ParseLRC("[offset:200]\n[00:01][00:04]<00:01>one <00:01.5>two<00:02>\n[00:01]roman\n[00:01]translation\n[00:04][rm]second")
	if len(lines) != 2 || lines[0].Romaji != "roman" || lines[0].Translation != "translation" || lines[1].Translation != "" || lines[1].Romaji != "second" || lines[1].Words[1].Start != 4300*time.Millisecond || lines[1].End != 4800*time.Millisecond {
		t.Fatalf("timing/cluster: %+v", lines)
	}
}

func TestTimedProviderRoundTrip(t *testing.T) {
	raw := "[kana:1じ(1000,300)]\n[1000,1000]字(1000,300,0)A(1500,500,0)"
	combined := CombineLRC(raw, "[00:01]ji A", "[00:01.4]symbol A")
	lines := ParseWordLyrics(combined)
	if len(lines) != 1 || lines[0].Text != "字A" || lines[0].Translation != "symbol A" || lines[0].Romaji != "ji A" || lines[0].Furigana != "じ" || len(lines[0].Words) != 2 || lines[0].Words[0].End != 1300*time.Millisecond || lines[0].Words[1].Start != 1500*time.Millisecond {
		t.Fatalf("round trip: %s => %+v", combined, lines)
	}
}

func TestTTMLMixedContentAndVocalNotes(t *testing.T) {
	input := `<t:tt xmlns:t="ttml" xmlns:r="style" xmlns:m="meta"><head><metadata><m:agent xml:id="a"><m:name>A</m:name></m:agent><m:agent xml:id="b"><m:name>B</m:name></m:agent><translation xml:lang="zh"><text for="K">main note<span m:role="x-bg">echo note</span></text></translation></metadata></head><body><div><t:p m:agent="a" xml:id="K" begin="1s" end="4s">test <span r:ruby="container"><span r:ruby="base">字</span><span r:ruby="text" begin="2s" end="3s">じ</span></span><span m:role="x-bg"><span begin="2.2s" end="3.1s">echo</span></span><span m:role="x-roman">test ji<span m:role="x-bg">eko</span></span></t:p><t:p m:agent="b" begin="5s" end="6s">last</t:p></div></body></t:tt>`
	lines := ParseWordLyrics(input)
	if len(lines) != 3 || lines[0].Text != "test 字" || lines[0].Furigana != "じ" || lines[0].Romaji != "test ji" || lines[0].Translation != "main note" || lines[1].Text != "echo" || lines[1].Translation != "echo note" || lines[1].Romaji != "eko" || lines[1].At != 2200*time.Millisecond || !lines[2].Duet || lines[2].Singer != "B" {
		t.Fatalf("TTML: %+v", lines)
	}
}

func TestSubtitleLyrics(t *testing.T) {
	for _, raw := range []string{"1\r\n00:01:02,50 --> 00:01:04,000\r\n<i>one</i>\r\ntwo", `Dialogue: 0,0:01:02.50,0:01:04.00,Default,,0,0,0,,{\i1}one\Ntwo`} {
		lines := Build(raw, "")
		if len(lines) != 1 || lines[0].At != 62500*time.Millisecond || lines[0].End != 64*time.Second || lines[0].Text != "one" || lines[0].Translation != "two" {
			t.Fatalf("subtitle: %+v", lines)
		}
	}
}

func TestStreamAMLLIndexRanksLateMatches(t *testing.T) {
	var input strings.Builder
	for i := range 40 {
		fmt.Fprintf(&input, "{\"id\":%d,\"metadata\":[[\"musicName\",[\"target extra\"]]]}\n", i)
	}
	input.WriteString(`{"id":987654321098765432,"metadata":[["musicName",["target"]]]}`)
	hits, err := readAMLLIndex(context.Background(), strings.NewReader(input.String()), "ncm", amllQuery{text: "target"})
	if err != nil || len(hits) != 20 || hits[0].hit.ID != "ncm:987654321098765432" || hits[19].hit.ID != "ncm:18" {
		t.Fatalf("ranked hits: %+v, err=%v", hits, err)
	}
}
