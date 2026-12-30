package lyrics

import (
	"testing"
	"time"
)

func TestParseWordLyricsFormats(t *testing.T) {
	yrc := "[1000,3000](1000,500,0)Hello (1500,800,0)World"
	lines := ParseWordLyrics(yrc)
	if len(lines) != 1 || lines[0].Text != "Hello World" || len(lines[0].Words) != 2 {
		t.Fatalf("unexpected YRC parse: %+v", lines)
	}
	if lines[0].Words[1].Start != 1500*time.Millisecond {
		t.Fatalf("unexpected YRC word start: %v", lines[0].Words[1].Start)
	}

	krc := "[2000,4000]<0,400,0>君<400,600,0>の<1000,500,0>名"
	klines := ParseWordLyrics(krc)
	if len(klines) != 1 || len(klines[0].Words) != 3 || klines[0].Words[1].Start != 2400*time.Millisecond {
		t.Fatalf("unexpected KRC parse: %+v", klines)
	}

	qrc := "[3000,2000]梦(3000,600)重(3600,700)力(4300,700)"
	qlines := ParseWordLyrics(qrc)
	if len(qlines) != 1 || len(qlines[0].Words) != 3 || qlines[0].Text != "梦重力" {
		t.Fatalf("unexpected QRC parse: %+v", qlines)
	}

	ttml := `<tt><body><div><p begin="00:05.000" end="00:08.500"><span begin="00:05.000" end="00:06.000">感じ</span><span begin="00:06.000" end="00:08.500">ていた</span><span role="x-translation">感受到了</span></p></div></body></tt>`
	tlines := ParseWordLyrics(ttml)
	if len(tlines) != 1 || tlines[0].Text != "感じていた" || tlines[0].Translation != "感受到了" || len(tlines[0].Words) != 2 {
		t.Fatalf("unexpected TTML parse: %+v", tlines)
	}
}

func TestToRomaji(t *testing.T) {
	if got := ToRomaji("さくら"); got != "sakura" {
		t.Fatalf("got %q want sakura", got)
	}
	if got := ToRomaji("きっと しゃしん ミュージック"); got != "kitto shashin myuujikku" {
		t.Fatalf("got %q", got)
	}
	if got := ToRomaji("English only"); got != "" {
		t.Fatalf("expected empty for non-kana, got %q", got)
	}
}

func TestParseTTMLRubyAndRomanMarker(t *testing.T) {
	ttml := `<tt><body><p begin="1s" end="3s"><span tts:ruby="container"><span tts:ruby="base">漢字</span><span tts:ruby="textContainer"><span tts:ruby="text" begin="1s" end="2s">かん</span><span tts:ruby="text" begin="2s" end="3s">じ</span></span></span></p></body></tt>`
	lines := ParseWordLyrics(ttml)
	if len(lines) != 1 || lines[0].Text != "漢字" || lines[0].Furigana != "かんじ" {
		t.Fatalf("ruby parse = %+v", lines)
	}
	if len(lines[0].Words) != 1 || lines[0].Words[0].Furigana != "かんじ" {
		t.Fatalf("ruby word = %+v", lines[0].Words)
	}
	lrc := ParseLRC("[00:01.00]漢字\n[00:01.00][rm]kanji")
	if len(lrc) != 1 || lrc[0].Romaji != "kanji" || lrc[0].Translation != "" {
		t.Fatalf("roman marker clustering = %+v", lrc)
	}
}
