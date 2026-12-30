package desktop

import "testing"

func TestDiscordCoverScoringAndCache(t *testing.T) {
	if got := normalizeDiscordMatch("Ｆｏｏ (Remix) 【2026】"); got != "foo" {
		t.Fatalf("normalizeDiscordMatch = %q, want foo", got)
	}
	exact := scoreDiscordCoverCandidate("Neon Night", "Alice / Bob", "City", discordCoverCandidate{
		title: "Neon Night", artist: "Bob, Charlie", album: "City (Deluxe)", url: "https://ex/a.jpg",
	})
	wrong := scoreDiscordCoverCandidate("Neon Night", "Alice", "City", discordCoverCandidate{
		title: "Neon Night", artist: "Someone Else", album: "City", url: "https://ex/b.jpg",
	})
	if exact < 6 || wrong != 0 {
		t.Fatalf("unexpected scores exact=%d wrong=%d", exact, wrong)
	}

	r := &discordCoverResolver{cache: map[string]discordCoverEntry{}}
	r.store("k1", "")
	if u, hit := r.getCached("k1"); !hit || u != "" {
		t.Fatalf("negative cache miss: hit=%v u=%q", hit, u)
	}
}
