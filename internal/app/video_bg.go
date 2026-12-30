package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Only the UI thread changes slots and signals. Each decoding session has
// its own context, so late frames cannot replace artwork for another track.
type playbackVisuals struct {
	background, cover playbackVideo
	visible           *ui.Signal[bool]
	spectrumUsers     int
	art               *ui.Signal[*ui.Bitmap]
}

type playbackVideo struct {
	id, path, directory string
	cancel              context.CancelFunc
}

// Mesh and visualizer can briefly overlap while their exit animations run.
func (a *App) useSpectrum() {
	a.visuals.spectrumUsers++
	a.backend.spectrumEnabled.Store(true)
	ui.OnCleanup(func() {
		a.visuals.spectrumUsers--
		if a.visuals.spectrumUsers == 0 {
			a.backend.spectrumEnabled.Store(false)
		}
	})
}

func (v *playbackVisuals) dynamicFrame() *ui.Signal[*ui.Bitmap] {
	if v.art == nil {
		v.art = ui.NewSignal[*ui.Bitmap](nil)
	}
	return v.art
}

func (v *playbackVisuals) visibleSignal() *ui.Signal[bool] {
	if v.visible == nil {
		v.visible = ui.NewSignal(true)
	}
	return v.visible
}

// findCompanionVideo looks for a companion video file next to an audio file
// (same basename .mp4/.webm/.mkv/.mov or osu! beatmap [Events] Video line).
func findCompanionVideo(audioPath string) string {
	p := strings.TrimSpace(audioPath)
	if p == "" || strings.Contains(p, "://") {
		return ""
	}
	base := strings.TrimSuffix(p, filepath.Ext(p))
	for _, ext := range []string{".mp4", ".webm", ".mkv", ".mov"} {
		if st, err := os.Stat(base + ext); err == nil && !st.IsDir() {
			return base + ext
		}
	}
	dir := filepath.Dir(p)
	audioName := filepath.Base(p)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".osu") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		text := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
		section := ""
		matchedAudio := true
		videoFile := ""
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "//") {
				continue
			}
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
				continue
			}
			if section == "general" {
				if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "AudioFilename") {
					matchedAudio = strings.EqualFold(filepath.Base(strings.TrimSpace(v)), audioName)
				}
			}
			if section == "events" && videoFile == "" && (strings.HasPrefix(line, "Video,") || strings.HasPrefix(line, "1,")) {
				parts := strings.Split(line, ",")
				if len(parts) >= 3 {
					videoFile = strings.Trim(strings.TrimSpace(parts[2]), `"`)
				}
			}
		}
		if matchedAudio && videoFile != "" {
			cand := filepath.Clean(filepath.Join(dir, videoFile))
			if rel, rerr := filepath.Rel(dir, cand); rerr == nil && !strings.HasPrefix(rel, "..") {
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					return cand
				}
			}
		}
	}
	return ""
}

func (v *playbackVideo) stop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

func (a *App) stopVideoBackground() {
	if a.visuals.visible != nil {
		a.visuals.visible.Set(false)
	}
	a.releasePlaybackFrames()
}

func (a *App) releasePlaybackFrames() {
	a.visuals.background.stop()
	a.visuals.cover.stop()
	if a.videoFrame != nil {
		a.videoFrame.Set(nil)
	}
	if a.visuals.art != nil {
		a.visuals.art.Set(nil)
	}
}

func (a *App) syncVideoBackground() {
	if a.quitting || a.win == nil || !a.win.IsVisible() || a.win.IsMinimized() {
		a.stopVideoBackground()
		return
	}
	a.visuals.visibleSignal().Set(true)
	full := a.npFullscreen.Peek() || a.route.Peek() == RouteNowPlaying
	roam := !full && a.roamActive.Peek() && a.route.Peek() != RouteSettings
	pane := !full && !roam && a.npPaneOpen.Peek() && a.route.Peek() != RouteSettings
	showCover := roam || full && a.npMode.Peek() != "lyrics" || pane && a.npTab.Peek() != "lyrics" && a.npTab.Peek() != "queue"
	motion := !a.reduceMotion.Peek() && !a.npLogoEgg.Peek() && (a.uiCtx == nil || !a.uiCtx.Preferences().ReduceMotion)
	var ffmpeg string
	if motion && a.backend != nil {
		a.backend.mu.Lock()
		ffmpeg = a.backend.ffmpeg
		a.backend.mu.Unlock()
	}
	background := (full || roam) && a.videoBg.Peek() && ffmpeg != ""
	cover := showCover && a.dynamicCover.Peek() && ffmpeg != ""
	var t Track
	if background || cover {
		t = a.currentTrackPeek()
	}
	var dir string
	if root := a.coverCacheDir(); cover && root != "" {
		dir = filepath.Join(filepath.Dir(root), "dynamic_covers")
	}
	a.syncPlaybackVideo(&a.visuals.background, a.videoFrame, t, ffmpeg, "", background, false)
	a.syncPlaybackVideo(&a.visuals.cover, a.visuals.dynamicFrame(), t, ffmpeg, dir, cover, true)
}

func (a *App) syncPlaybackVideo(slot *playbackVideo, frame *ui.Signal[*ui.Bitmap], t Track, ffmpeg, dir string, enabled, cover bool) {
	if !enabled || t.ID == "" || slot.id != t.ID || slot.path != t.Path || slot.directory != dir {
		slot.stop()
		frame.Set(nil)
		*slot = playbackVideo{}
	}
	if !enabled || t.ID == "" {
		return
	}
	if !a.playing.Peek() {
		slot.stop()
		return
	}
	if slot.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	*slot = playbackVideo{id: t.ID, path: t.Path, directory: dir, cancel: cancel}
	go func() {
		var file string
		w, h := 640, 360
		if cover {
			w, h = 512, 512
			file = resolveDynamicCover(ctx, t, dir)
		} else {
			file = findCompanionVideo(t.Path)
		}
		if file == "" || ctx.Err() != nil {
			return
		}
		a.decodePlaybackVideo(ctx, ffmpeg, file, w, h, frame)
	}()
}

// FFmpeg only sees a local file; in particular, network playlists and audio
// streams cannot be opened by this silent visual decoder. Acknowledging the
// UI swap keeps at most one queued frame, including during slow window moves.
func (a *App) decodePlaybackVideo(ctx context.Context, ffmpeg, file string, w, h int, frame *ui.Signal[*ui.Bitmap]) {
	ctx, cancel := context.WithCancel(ctx)
	filter := fmt.Sprintf("fps=18,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", w, h, w, h)
	cmd := exec.CommandContext(ctx, ffmpeg, "-stream_loop", "-1", "-re", "-v", "error", "-nostdin", "-protocol_whitelist", "file",
		"-i", file, "-map", "0:v:0", "-an", "-sn", "-dn", "-vf", filter, "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	hideVideoWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	frames := [2]*image.RGBA{image.NewRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(image.Rect(0, 0, w, h))}
	ack := make(chan struct{}, 1)
	var bm *ui.Bitmap
	for i := 0; ctx.Err() == nil; i++ {
		next := frames[i%2]
		if _, err = io.ReadFull(stdout, next.Pix); err != nil {
			break
		}
		a.post(func() {
			if ctx.Err() == nil {
				if bm == nil {
					bm = ui.NewBitmap(next)
					frame.Set(bm)
				} else {
					bm.Update(next)
				}
			}
			ack <- struct{}{}
		})
		select {
		case <-ctx.Done():
			return
		case <-ack:
		}
	}
	if ctx.Err() == nil && bm != nil {
		a.post(func() {
			if frame.Peek() == bm {
				frame.Set(nil)
			}
		})
	}
}
