package lyrics

import (
	"testing"
	"time"
)

func TestTTML7e2b5b1SidecarsUnitsAndCDATA(t *testing.T) {
	if got := parseTTMLTime("9012ms"); got != 9012*time.Millisecond {
		t.Fatalf("9012ms = %v", got)
	}
	if got := parseTTMLTime("1.5m"); got != 90*time.Second {
		t.Fatalf("1.5m = %v", got)
	}
	if got := parseTTMLTime("1:02.5"); got != 62500*time.Millisecond {
		t.Fatalf("1:02.5 = %v", got)
	}

	ttml := `<tt>
<head><metadata>
  <ttm:agent xml:id="v1"><ttm:name>Solo</ttm:name></ttm:agent>
  <ttm:agent xml:id="v2"><ttm:name>Unused</ttm:name></ttm:agent>
  <iTunesMetadata>
    <translations>
      <translation xml:lang='en'><text for='L1'>English fallback</text></translation>
      <translation xml:lang='zh-Hans'><text for='L1'><![CDATA[中文翻译]]></text></translation>
    </translations>
    <transliterations>
      <transliteration xml:lang='ja-Kana'><text for='L1'>かな</text></transliteration>
      <transliteration xml:lang='ja-Latn'><text for='L1'>romaji line</text></transliteration>
    </transliterations>
  </iTunesMetadata>
</metadata></head>
<body><div>
  <p itunes:key = 'L1' ttm:agent='v1'><span begin='2.5s' end='4.0s'>Hello</span></p>
</div></body></tt>`

	lines := parseTTML(ttml)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %+v", lines)
	}
	ln := lines[0]
	if ln.At != 2500*time.Millisecond {
		t.Fatalf("missing <p begin> fallback failed: got %v want 2.5s", ln.At)
	}
	if ln.Translation != "中文翻译" {
		t.Fatalf("sidecar translation score mismatch: got %q", ln.Translation)
	}
	if ln.Romaji != "romaji line" {
		t.Fatalf("sidecar transliteration score mismatch: got %q", ln.Romaji)
	}
	if ln.Singer != "Solo" {
		t.Fatalf("expected Singer=Solo when 2 agents are defined, got %q", ln.Singer)
	}
}
