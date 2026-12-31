package app

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

func TestUpgradeVisibilityAndSettingsNavigation(t *testing.T) {
	a := New(t.TempDir())
	a.checkWhatsNew()
	if a.updates.page.Peek() >= 0 {
		t.Fatal("onboarding should take precedence")
	}
	a.settings.OnboardingComplete = true
	a.settings.WhatsNewSeenVersion = "v1.3.7.6"
	a.checkWhatsNew()
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{ReduceMotion: true})
	defer tt.Close()
	if !tt.HasExactText("快捷键全面升级") {
		t.Fatal("missing update highlights")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasExactText("默认播放器与文件关联") {
		t.Fatal("did not advance highlight")
	}
	tt.Key(0, ui.KeyEscape)
	if a.settings.WhatsNewSeenVersion != Version {
		t.Fatal("user dismissal did not persist read version")
	}
	a.settings.WhatsNewSeenVersion = "v1.4.0"
	a.checkWhatsNew()
	if a.updates.page.Peek() >= 0 {
		t.Fatal("downgrade repeated old highlights")
	}
	a.showWhatsNew()
	a.closeWhatsNew()
	if a.settings.WhatsNewSeenVersion != "v1.4.0" {
		t.Fatal("manual reopen overwrote later version")
	}
	a.Navigate(RouteSettings)
	tt.Advance(time.Second)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("虚拟 低音")
	if !tt.HasExactText("虚拟低音强度") {
		t.Fatal("multi-term search missed playback controls")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if a.settingsSection.Peek() != "playback" || !tt.HasExactText("伴奏音量") || tt.HasExactText("自动查找过渡点") {
		t.Fatal("search did not land on current playback controls")
	}
	a.selectSettingsSection("shortcuts", "")
	tt.Advance(time.Second)
	if !tt.HasExactText("应用内") || !tt.HasExactText("全局") {
		t.Fatal("missing shortcut columns")
	}
	a.selectSettingsSection("update", "")
	tt.Advance(time.Second)
	if !tt.HasExactText("GitHub 发布日志") {
		t.Fatal("missing update page")
	}
	if err := tt.Click("更新设置"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("启动时自动检查更新") {
		t.Fatal("missing update preferences")
	}
	a.Navigate(RouteMusic)
	a.navWide.Set(true)
	a.sidebarPlaylists.Set([]library.Playlist{{ID: 8, Name: "Library test"}})
	tt.Advance(time.Second)
	if !tt.HasExactText("Library test") {
		t.Fatal("inline playlist hidden")
	}
	a.navPlaylistsMode.Set("menu")
	tt.Advance(time.Second)
	if tt.HasExactText("Library test") {
		t.Fatal("menu playlist not collapsed")
	}
	if err := tt.Click("歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasExactText("Library test") {
		t.Fatal("menu did not expose playlist")
	}
	assertReactiveClean(t, tt)
}

func TestReleaseSourcesAndCurrentNotes(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gh/releases/latest":
			fmt.Fprint(w, `{"tag_name":"v1.3.9.8"}`)
		case "/tags/tags":
			fmt.Fprint(w, `[{"name":"1.3.100.2"}]`)
		case "/gh/releases/tags/" + Version:
			fmt.Fprintf(w, `{"tag_name":%q,"body":"current notes"}`, Version)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	r, err := checkLatestRelease(t.Context(), s.URL+"/gh")
	if err != nil || r.Tag != "v1.3.9.8" || r.URL != githubReleases+"/tag/v1.3.9.8" {
		t.Fatalf("wrong candidate: %+v %v", r, err)
	}
	r, err = checkLatestRelease(t.Context(), s.URL+"/tags")
	if err != nil || r.Tag != "1.3.100.2" {
		t.Fatalf("wrong tag fallback: %+v %v", r, err)
	}
	r, err = currentRelease(t.Context(), s.URL+"/gh")
	if err != nil || r.Body != "current notes" {
		t.Fatalf("untagged notes: %+v %v", r, err)
	}
}

func TestExternalQueueValidationAndQuality(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"sample.AMR", "book.m4b", "empty.weba", "text.txt"} {
		data := []byte("test")
		if name == "empty.weba" {
			data = nil
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	files, dirs, issues := collectOpenPaths([]string{"--dev", "sample.AMR", "./sample.AMR", ".", "no.aif", "text.txt", "empty.weba", "book.m4b"}, dir, false)
	want := []string{filepath.Join(dir, "sample.AMR"), filepath.Join(dir, "book.m4b")}
	if !slices.Equal(files, want) || len(dirs) != 0 || len(issues) != 3 || issues[0].key != "fileAssoc.openMissing" || issues[1].key != "fileAssoc.openUnsupported" || issues[2].key != "fileAssoc.openEmpty" {
		t.Fatalf("bad queue: %v folders=%v issues=%v", files, dirs, issues)
	}
	if sourceQuality(Track{Format: "m4a"}, player.MediaInfo{Codec: "alac", Bits: 24, SampleRate: 96000}) != "hires" || sourceQuality(Track{Format: "wav"}, player.MediaInfo{Codec: "aac"}) != "standard" {
		t.Fatal("container incorrectly overrode codec")
	}
	a := New(t.TempDir())
	a.setPitchFollowSpeed(true)
	a.SetPlaybackRate(1.3)
	if math.Abs(a.backend.Pitch()-1.3) > 1e-6 || a.pitchSemitones.Peek() != 5 {
		t.Fatal("pitch was quantized instead of using the actual rate")
	}
	a.setPitchFollowSpeed(false)
	a.SetPitchSemitones(-12)
	a.SetPlaybackRate(1.5)
	if a.backend.Pitch() != .5 {
		t.Fatal("independent pitch changed with tempo")
	}
}
