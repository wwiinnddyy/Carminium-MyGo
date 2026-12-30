package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/library"
)

func (a *App) OpenArguments(args []string, workingDir string) {
	a.openPaths(args, workingDir, false)
}

func (a *App) OpenFile(path string) {
	if a.win == nil {
		a.pendingFiles = append(a.pendingFiles, path)
		return
	}
	a.openPaths([]string{path}, "", false)
}

func (a *App) openDropped(paths []string) { a.openPaths(paths, "", true) }

func isSupportedAudioPath(p string) bool {
	return slices.Contains(desktop.OpenableExtensions, strings.ToLower(filepath.Ext(p)))
}

type openIssue struct{ path, key string }

// Explicit opens accept short recordings without widening what the library scanner imports.
func collectOpenPaths(args []string, workingDir string, dropped bool) (files, folders []string, issues []openIssue) {
	seen := make(map[string]struct{}, len(args))
	for _, arg := range args {
		if strings.TrimSpace(arg) == "" || arg == "--" {
			continue
		}
		path := arg
		if !filepath.IsAbs(path) {
			path = filepath.Join(workingDir, path)
		}
		path, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		id := path
		if runtime.GOOS == "windows" {
			id = strings.ToLower(id)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		info, err := os.Stat(path)
		if err != nil && !dropped && (strings.HasPrefix(arg, "-") || !isSupportedAudioPath(path)) {
			continue
		}
		var key string
		switch {
		case errors.Is(err, os.ErrNotExist):
			key = "fileAssoc.openMissing"
		case err != nil:
			key = "fileAssoc.openUnreadable"
		case info.IsDir():
			if dropped {
				folders = append(folders, path)
			}
			continue
		case !info.Mode().IsRegular() || !isSupportedAudioPath(path):
			key = "fileAssoc.openUnsupported"
		case info.Size() == 0:
			key = "fileAssoc.openEmpty"
		default:
			f, err := os.Open(path)
			if err == nil {
				f.Close()
				files = append(files, path)
				continue
			}
			key = "fileAssoc.openUnreadable"
		}
		issues = append(issues, openIssue{path, key})
	}
	return
}

func (a *App) openPaths(args []string, workingDir string, dropped bool) {
	if len(args) == 0 {
		return
	}
	if a.cancelFiles != nil {
		a.cancelFiles()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelFiles = cancel
	go func() {
		files, folders, issues := collectOpenPaths(args, workingDir, dropped)
		for _, folder := range folders {
			go a.scanFolder(folder)
		}
		list := make([]Track, 0, len(files))
		byID := make(map[string]Track, len(files))
		for _, p := range files {
			if ctx.Err() != nil {
				return
			}
			t := a.buildLocalTrack(ctx, p)
			list = append(list, t)
			byID[t.ID] = t
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			if len(list) > 0 {
				a.externalTracks.Set(byID)
				a.playTrackList(list, 0)
				a.npFullscreen.Set(true)
			}
			if len(issues) > 0 {
				msg := i18n.Tf(a.lang.Peek(), issues[0].key, map[string]string{"name": filepath.Base(issues[0].path)})
				if len(issues) > 1 {
					msg += " · " + i18n.Tf(a.lang.Peek(), "fileAssoc.openMoreFailed", map[string]string{"count": strconv.Itoa(len(issues) - 1)})
				}
				a.showToast(msg)
			}
		})
	}()
}

func (a *App) buildLocalTrack(ctx context.Context, path string) Track {
	meta, _ := library.ReadMetadata(ctx, path)
	id := library.PathID(path)
	if len(meta.Cover) > 0 {
		a.artwork.cache.Put(id, meta.Cover)
	}
	if meta.Title == "" {
		meta.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return Track{
		ID: id, Path: path, Title: meta.Title, Artist: meta.Artist, Album: meta.Album,
		AlbumArtist: meta.AlbumArtist, TrackNum: meta.TrackNumber, DiscNum: meta.DiscNumber, Lyrics: meta.Lyrics,
		Genre: meta.Genre, Year: meta.Year, AliasTitle: meta.AliasTitle, DurationMS: meta.DurationMS, HasCover: meta.HasCover,
		SampleRate: meta.SampleRate, Channels: meta.Channels, BitDepth: meta.BitDepth, Codec: meta.Codec, Profile: meta.Profile,
		Bitrate: int(meta.Bitrate / 1000), Format: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."), Source: "local",
	}
}

func (a *App) selectedTrack(id string, libraryTracks []Track, external map[string]Track) Track {
	if i, ok := a.trackIndex[id]; ok && i < len(libraryTracks) && libraryTracks[i].ID == id {
		return libraryTracks[i]
	}
	if a.trackIndex == nil {
		for i := range libraryTracks {
			if libraryTracks[i].ID == id {
				return libraryTracks[i]
			}
		}
	}
	if t, ok := external[id]; ok {
		return t
	}
	return Track{Title: "未在播放"}
}
