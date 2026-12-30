package library

import (
	"context"
	"errors"
	"io/fs"

	"path/filepath"
	"sort"
	"sync"
	"time"
)

// FolderWatchStatus is intentionally data-only so callers can forward it to
// any UI or log sink without coupling this package to a UI toolkit.
type FolderWatchStatus struct {
	Path    string    `json:"path"`
	Phase   string    `json:"phase"`
	Changed bool      `json:"changed"`
	Files   int       `json:"files"`
	At      time.Time `json:"at"`
}

type FolderWatchCallbacks struct {
	OnStatus func(FolderWatchStatus)
	OnChange func(string)
	OnError  func(error)
}

// FolderWatcher polls folders rather than relying on platform-specific file
// events. This is deliberately deterministic: paths are sorted and a change
// callback is emitted once after the debounce interval for each poll batch.
type FolderWatcher struct {
	Paths     []string
	Interval  time.Duration
	Debounce  time.Duration
	Callbacks FolderWatchCallbacks
}

func (w FolderWatcher) Run(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	paths := append([]string(nil), w.Paths...)
	sort.Strings(paths)
	if len(paths) == 0 {
		return errors.New("library: folder watcher has no paths")
	}
	interval := w.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	debounce := w.Debounce
	if debounce < 0 {
		debounce = 0
	}
	previous := make(map[string]map[string]fileStamp, len(paths))
	first := true
	for {
		changedRoots := make([]string, 0)
		for _, root := range paths {
			files, count, err := snapshotFolder(root)
			if err != nil {
				if w.Callbacks.OnError != nil {
					w.Callbacks.OnError(err)
				}
				continue
			}
			if !first && stampsChanged(previous[root], files) {
				changedRoots = append(changedRoots, root)
			}
			previous[root] = files
			if w.Callbacks.OnStatus != nil {
				w.Callbacks.OnStatus(FolderWatchStatus{Path: root, Phase: "polled", Files: count, At: time.Now()})
			}
		}
		if len(changedRoots) > 0 {
			if err := waitContext(ctx, debounce); err != nil {
				return err
			}
			for _, root := range changedRoots {
				if w.Callbacks.OnChange != nil {
					w.Callbacks.OnChange(root)
					if w.Callbacks.OnStatus != nil {
						w.Callbacks.OnStatus(FolderWatchStatus{Path: root, Phase: "changed", Changed: true, At: time.Now()})
					}
				}
			}
		}
		first = false
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type fileStamp struct {
	size int64
	mod  int64
	mode fs.FileMode
}

func snapshotFolder(root string) (map[string]fileStamp, int, error) {
	root = filepath.Clean(root)
	out := make(map[string]fileStamp)
	count := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		out[path] = fileStamp{size: info.Size(), mod: info.ModTime().UnixNano(), mode: info.Mode()}
		count++
		return nil
	})
	return out, count, err
}
func stampsChanged(a, b map[string]fileStamp) bool {
	if len(a) != len(b) {
		return true
	}
	for p, x := range a {
		if y, ok := b[p]; !ok || x != y {
			return true
		}
	}
	return false
}
func waitContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// RemoteSyncScheduler reports lifecycle and errors explicitly; it has no UI
// dependencies and can therefore be driven by tests or an application service.
type RemoteSyncScheduler interface {
	Start(context.Context)
	Stop()
	Running() bool
}
type RemoteSyncCallbacks struct {
	OnStatus func(kind string, id int64, status string)
	OnError  func(kind string, id int64, err error)
}
type RemoteSyncSchedulerConfig struct {
	Sources     []RemoteSource
	ListSources func(context.Context) ([]RemoteSource, error)
	Interval    time.Duration
	Sync        func(context.Context, RemoteSource) error
	Callbacks   RemoteSyncCallbacks
}

type remoteScheduler struct {
	cfg     RemoteSyncSchedulerConfig
	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
	done    chan struct{}
}

func NewRemoteSyncScheduler(cfg RemoteSyncSchedulerConfig) RemoteSyncScheduler {
	return &remoteScheduler{cfg: cfg}
}
func (s *remoteScheduler) Start(parent context.Context) {
	if parent == nil {
		parent = context.Background()
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.running = true
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()
	go s.run(ctx, done)
}
func (s *remoteScheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	running := s.running
	done := s.done
	s.mu.Unlock()
	if running && cancel != nil {
		cancel()
		<-done
	}
}
func (s *remoteScheduler) Running() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.running }
func (s *remoteScheduler) run(ctx context.Context, done chan struct{}) {
	defer func() { s.mu.Lock(); s.running = false; s.cancel = nil; s.mu.Unlock(); close(done) }()
	interval := s.cfg.Interval
	if interval <= 0 {
		interval = time.Hour
	}
	for {
		sources := s.cfg.Sources
		if s.cfg.ListSources != nil {
			var err error
			sources, err = s.cfg.ListSources(ctx)
			if err != nil && s.cfg.Callbacks.OnError != nil && ctx.Err() == nil {
				s.cfg.Callbacks.OnError("library", 0, err)
			}
		}
		for _, src := range sources {
			if ctx.Err() != nil {
				return
			}
			if s.cfg.Callbacks.OnStatus != nil {
				s.cfg.Callbacks.OnStatus(src.Kind, src.ID, "syncing")
			}
			if s.cfg.Sync == nil {
				if s.cfg.Callbacks.OnError != nil {
					s.cfg.Callbacks.OnError(src.Kind, src.ID, errors.New("library: remote sync callback is nil"))
				}
			} else if err := s.cfg.Sync(ctx, src); err != nil {
				if s.cfg.Callbacks.OnError != nil {
					s.cfg.Callbacks.OnError(src.Kind, src.ID, err)
				}
			} else if s.cfg.Callbacks.OnStatus != nil {
				s.cfg.Callbacks.OnStatus(src.Kind, src.ID, "done")
			}
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
