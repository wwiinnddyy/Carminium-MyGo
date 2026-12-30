package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

// backgroundRuntime owns all cancellable work started by StartBackground.  It
// deliberately lives outside App so the app shell can keep its small, stable
// state shape while shutdown still has one owner for these goroutines.
type backgroundRuntime struct {
	ctx    context.Context
	cancel context.CancelFunc

	watcher  library.FolderWatcher
	remote   library.RemoteSyncScheduler
	watchWG  sync.WaitGroup
	scanMu   sync.Mutex
	stopped  chan struct{}
	stopOnce sync.Once
}

var (
	backgroundMu sync.Mutex
	backgrounds  = make(map[*App]*backgroundRuntime)
)

// StartBackground starts local folder polling and remote synchronization for a
// loaded app. Calling it more than once replaces the previous runtime. The
// function returns an error when the app has no usable library; callers may
// still choose to continue in the library-less UI mode.
func StartBackground(a *App) error {
	if a == nil {
		return errors.New("app: nil app")
	}
	if a.lib == nil {
		err := errors.New("app: library is unavailable")
		postBackgroundError(a, err)
		return err
	}

	// Snapshot configuration before starting goroutines. Settings are owned by
	// the app thread; this also prevents a settings edit from changing a
	// running watcher half way through a poll.
	folders, cfgErr := backgroundFolders(a)
	if cfgErr != nil {
		postBackgroundError(a, cfgErr)
		return cfgErr
	}

	backgroundMu.Lock()
	old := backgrounds[a]
	delete(backgrounds, a)
	backgroundMu.Unlock()
	if old != nil {
		old.stop()
	}

	ctx, cancel := context.WithCancel(context.Background())
	rt := &backgroundRuntime{ctx: ctx, cancel: cancel, stopped: make(chan struct{})}
	settings := a.settings

	backgroundMu.Lock()
	backgrounds[a] = rt
	backgroundMu.Unlock()

	if settings.LibraryAutoRefresh && settings.LibraryAutoWatch && len(folders) > 0 {
		interval := time.Duration(settings.LibraryWatchPollMinutes) * time.Minute
		if interval <= 0 {
			interval = time.Minute
		}
		debounce := time.Duration(settings.LibraryWatchDebounceMS) * time.Millisecond
		rt.watcher = library.FolderWatcher{
			Paths: folders, Interval: interval, Debounce: debounce,
			Callbacks: library.FolderWatchCallbacks{
				OnStatus: func(s library.FolderWatchStatus) {
					postBackgroundStatus(a, fmt.Sprintf("库监视：%s (%d)", backgroundPhase(s.Phase), s.Files))
				},
				OnChange: func(path string) { rt.scanFolder(a, path) },
				OnError: func(err error) {
					if err != nil {
						postBackgroundError(a, fmt.Errorf("library watcher: %w", err))
					}
				},
			},
		}
		rt.watchWG.Add(1)
		go func() {
			defer rt.watchWG.Done()
			if err := rt.watcher.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				postBackgroundError(a, fmt.Errorf("library watcher: %w", err))
			}
		}()
	} else if settings.LibraryAutoRefresh && settings.LibraryAutoWatch {
		postBackgroundStatus(a, "库监视：没有音乐文件夹")
	}

	if settings.LibraryAutoRefresh && settings.SubsonicAutoSync {
		interval := time.Duration(settings.SubsonicSyncIntervalMinute) * time.Minute
		if interval <= 0 {
			interval = 30 * time.Minute
		}
		rt.remote = library.NewRemoteSyncScheduler(library.RemoteSyncSchedulerConfig{
			ListSources: a.lib.ListRemoteSources,
			Interval:    interval,
			Sync: func(ctx context.Context, source library.RemoteSource) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				return a.syncRemoteSourceSilent(ctx, source)
			},
			Callbacks: library.RemoteSyncCallbacks{
				OnStatus: func(kind string, id int64, status string) {
					postBackgroundStatus(a, fmt.Sprintf("远程源 %s/%d：%s", kind, id, status))
				},
				OnError: func(kind string, id int64, err error) {
					if err != nil {
						postBackgroundError(a, fmt.Errorf("remote source %s/%d: %w", kind, id, err))
					}
				},
			},
		})
		rt.remote.Start(ctx)
	}

	return nil
}

// StopBackground cancels local and remote background work and waits until all
// callbacks have returned. It is safe to call repeatedly, including when no
// background runtime was started.
func StopBackground(a *App) {
	if a == nil {
		return
	}
	a.mediaSessions.stop()
	backgroundMu.Lock()
	rt := backgrounds[a]
	delete(backgrounds, a)
	backgroundMu.Unlock()
	if rt != nil {
		rt.stop()
	}
}

func (rt *backgroundRuntime) stop() {
	if rt == nil {
		return
	}
	rt.stopOnce.Do(func() {
		rt.cancel()
		if rt.remote != nil {
			rt.remote.Stop()
		}
		rt.watchWG.Wait()
		close(rt.stopped)
	})
}

func (rt *backgroundRuntime) scanFolder(a *App, folder string) {
	if rt == nil || a == nil || a.lib == nil || strings.TrimSpace(folder) == "" {
		return
	}
	// A poll can observe several changed files in one interval. Serialize
	// scans so a later scan cannot race the folder's transaction or refresh.
	rt.scanMu.Lock()
	defer rt.scanMu.Unlock()
	postBackgroundStatus(a, "正在自动扫描："+folder)
	_, err := a.lib.ScanFolder(rt.ctx, folder, func(s library.ScanStatus) {
		if s.Err != nil {
			postBackgroundError(a, fmt.Errorf("scan %s: %w", folder, s.Err))
			return
		}
		if s.Phase == "done" {
			postBackgroundStatus(a, fmt.Sprintf("扫描完成：%d 首", s.Total))
			return
		}
		if s.Total > 0 {
			postBackgroundStatus(a, fmt.Sprintf("扫描中：%d/%d", s.Scanned, s.Total))
		}
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		postBackgroundError(a, fmt.Errorf("scan %s: %w", folder, err))
		return
	}
	if err == nil {
		a.post(func() { _ = a.refreshTracks(rt.ctx) })
	}
}

func backgroundFolders(a *App) ([]string, error) {
	ctx := context.Background()
	seen := make(map[string]struct{})
	paths := make([]string, 0, len(a.settings.MusicFolders))
	for _, path := range a.settings.MusicFolders {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		path = filepath.Clean(path)
		if _, ok := seen[path]; !ok {
			seen[path] = struct{}{}
			paths = append(paths, path)
		}
	}
	folders, err := a.lib.GetFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list library folders: %w", err)
	}
	for _, folder := range folders {
		path := filepath.Clean(strings.TrimSpace(folder.Path))
		if path == "." || path == "" {
			continue
		}
		if _, ok := seen[path]; !ok {
			seen[path] = struct{}{}
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)

	return paths, nil
}

func backgroundPhase(phase string) string {
	switch phase {
	case "polled":
		return "已检查"
	case "changed":
		return "发现变化"
	default:
		return phase
	}
}

func postBackgroundStatus(a *App, status string) {
	if a == nil || strings.TrimSpace(status) == "" {
		return
	}
	a.post(func() { a.status.Set(status) })
}

func postBackgroundError(a *App, err error) {
	if a == nil || err == nil {
		return
	}
	a.post(func() { a.status.Set("后台服务错误：" + err.Error()) })
}

var (
	notifyMu     sync.Mutex
	lastNotifyID string
	lastNotifyAt time.Time
)

// RecordCurrentTrack records one playback event and optionally sends the
// native now-playing notification (only when playing & window not focused,
// with dedupe so rapid skips never spam balloons).
func RecordCurrentTrack(a *App, track *player.Track, artwork []byte) error {
	if a == nil {
		return errors.New("app: nil app")
	}
	if track == nil || strings.TrimSpace(track.ID) == "" {
		return errors.New("app: playback track is empty")
	}
	if a.lib == nil {
		err := errors.New("app: library is unavailable")
		postBackgroundError(a, err)
		return err
	}
	ctx := context.Background()
	backgroundMu.Lock()
	if rt := backgrounds[a]; rt != nil && rt.ctx != nil {
		ctx = rt.ctx
	}
	backgroundMu.Unlock()

	recordErr := a.lib.RecordPlay(ctx, track.ID)
	a.requestMediaLyrics(ctx, track.ID, track.Source == "subsonic" || strings.HasPrefix(track.Path, "subsonic://"))
	if recordErr != nil {
		postBackgroundError(a, fmt.Errorf("record playback: %w", recordErr))
	}
	if a.settings.TrackNotify {
		shouldNotify := a.playing.Peek()
		if a.win != nil && a.win.IsVisible() && a.win.IsFocused() {
			shouldNotify = false
		}
		if shouldNotify {
			notifyMu.Lock()
			dup := track.ID == lastNotifyID && time.Since(lastNotifyAt) < 4*time.Second
			if !dup {
				lastNotifyID = track.ID
				lastNotifyAt = time.Now()
			}
			notifyMu.Unlock()
			if !dup {
				if artwork == nil && a.artwork != nil {
					artwork, _ = a.lib.ReadCover(ctx, track.ID, a.artwork.cache, a.coverCacheDir())
				}
				go func(t player.Track, art []byte) {
					time.Sleep(700 * time.Millisecond)
					if a.pl != nil {
						if cur := a.pl.Current(); cur == nil || cur.ID != t.ID {
							return
						}
					}
					_ = desktop.NotifyTrack(ctx, t.Title, t.Artist, t.Album, art)
				}(*track, artwork)
			}
		}
	}
	return recordErr
}
