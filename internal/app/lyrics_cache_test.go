package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"carminium-mygo/internal/lyrics"
)

func TestLyricCacheInvalidation(t *testing.T) {
	var app App
	c := &app.lyricCache
	key := lyricDocumentKey{trackID: "one", embedded: "[00:00]Artist: A\n[00:01]first", filters: "Artist"}
	old, credits := c.split(key)
	if len(old) != 1 || old[0].Text != "first" || len(credits) != 1 {
		t.Fatalf("split: %v %v", old, credits)
	}
	key.source, key.onlineTID, key.online = "ncm", "one", "[00:01]second"
	key.translation = "[00:01]translation"
	updated, _ := c.split(key)
	if len(updated) != 1 || updated[0].Translation != "translation" || old[0].Text != "first" {
		t.Fatalf("online: %v, previous: %v", updated, old)
	}
	key.trackID, key.filters = "two", ""
	other, _ := c.split(key)
	if len(other) != 2 || other[1].Text != "first" {
		t.Fatalf("stale online result: %v", other)
	}
	ctx := app.beginLyricFetch()
	app.clearLyricCache()
	if ctx.Err() == nil || app.finishLyricFetch(ctx, "two") {
		t.Fatal("accepted a stale result after stop")
	}
}

func BenchmarkLongLyricTick(b *testing.B) {
	var c parsedLyricCache
	var text strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&text, "[%02d:%02d]<%02d:%02d>first <%02d:%02d.50>second\n", i/60, i%60, i/60, i%60, i/60, i%60)
	}
	key := lyricDocumentKey{trackID: "synthetic", source: "embedded", embedded: text.String(), filters: "Artist,Composer"}
	c.split(key)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		lines, _ := c.split(key)
		if lyrics.Index(lines, time.Duration(i%1000)*time.Second) != i%1000 {
			b.Fatal("unexpected active line")
		}
	}
}
