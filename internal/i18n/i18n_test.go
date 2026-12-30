package i18n

import "testing"

func TestUpstreamCatalogParity(t *testing.T) {
	if got := T("en", "music.playAll"); got != "Play All" {
		t.Fatalf("en music.playAll = %q, want Play All", got)
	}
	if got := T("zh-CN", "roam.dislikeTitle"); got == "roam.dislikeTitle" || got == "" {
		t.Fatalf("missing zh-CN roam.dislikeTitle: %q", got)
	}
	if got := T("ja", "yearlyReport.title"); got == "yearlyReport.title" || got == "" {
		t.Fatalf("missing ja yearlyReport.title: %q", got)
	}
	if got := T("ru", "history.title"); got == "history.title" || got == "" {
		t.Fatalf("missing ru history.title: %q", got)
	}
	if got := T("zh-TW", "liked.title"); got == "liked.title" || got == "" {
		t.Fatalf("missing zh-TW liked.title: %q", got)
	}
	for _, loc := range []string{"zh-HK", "ko", "fr"} {
		if got := T(loc, "nav.discover"); got == "nav.discover" || got == "" {
			t.Fatalf("missing %s nav.discover: %q", loc, got)
		}
		if got := T(loc, "cm.pitchShift"); got == "cm.pitchShift" || got == "" {
			t.Fatalf("missing %s cm.pitchShift: %q", loc, got)
		}
	}
	if got := Tf("en", "music.trackCount", map[string]string{"count": "42"}); got != "42 tracks" && got != "42 track(s)" && got == "music.trackCount" {
		t.Fatalf("Tf failed: %q", got)
	}
	// Legacy shorthand keys still resolve
	if got := T("en", "btn.play_all"); got != "Play All" {
		t.Fatalf("legacy btn.play_all = %q, want Play All", got)
	}
}
