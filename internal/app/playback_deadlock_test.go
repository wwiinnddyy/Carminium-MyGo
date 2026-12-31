package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"carminium-mygo/internal/library"
)

func TestNativeBackendRealPlaySeekPauseNoDeadlock(t *testing.T) {
	dll := filepath.Join("..", "..", ".mygo", "native", "windows-amd64", "carminium_audio.dll")
	ffmpeg := filepath.Join("..", "..", "resources", "windows", "bin", "win32", "ffmpeg.exe")
	resDir := filepath.Join("..", "..", "resources", "windows")
	if _, err := os.Stat(dll); err != nil {
		t.Skipf("native audio dll missing: %v", err)
	}
	if _, err := os.Stat(ffmpeg); err != nil {
		t.Skipf("bundled ffmpeg missing: %v", err)
	}
	t.Setenv("MYGO_NATIVE_CARMINIUM_AUDIO", dll)

	wav := filepath.Join(t.TempDir(), "tone.wav")
	if out, err := exec.Command(ffmpeg, "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-ar", "48000", "-ac", "2", wav).CombinedOutput(); err != nil {
		t.Fatalf("generate wav: %v %s", err, out)
	}

	// Test full App + player.Player + library.DB + nativeBackend integration (without OS window).
	ctx := context.Background()
	a := New(t.TempDir())
	db, err := library.Open(ctx, filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.lib = db
	a.backend.Configure(resDir)
	a.pushDSPConfig()
	a.SetVolume(0.02)

	folder, err := db.AddFolder(ctx, filepath.Dir(wav))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO tracks(id,path,folder_id,title,artist,album,duration_ms,added_at) VALUES(?,?,?,?,?,?,?,?)`,
		"t1", wav, folder.ID, "Tone 440", "Synth", "Smoke", int64(2000), 1.0)
	if err := a.refreshTracks(ctx); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.playTrackList(a.tracks.Peek(), 0)
		time.Sleep(450 * time.Millisecond)
		if a.backend.output.ConsumedFrames() == 0 {
			t.Errorf("expected audio frames consumed > 0")
		}
		a.pl.Seek(600 * time.Millisecond)
		time.Sleep(250 * time.Millisecond)
		a.pl.Pause()
		a.pl.Seek(1000 * time.Millisecond)
		a.pl.Play()
		time.Sleep(250 * time.Millisecond)
		a.pl.Stop()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("deadlock detected during real playback lifecycle")
	}
	_ = a.backend.Close()
}
