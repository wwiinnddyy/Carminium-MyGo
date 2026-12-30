package app

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/cast"
	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/player"
)

// castController is the player's backend. Local playback remains synchronous
// with the native backend. Renderer calls only update the session's intent.
type castController struct {
	a                             *App
	ctx                           context.Context
	cancel                        context.CancelFunc
	session                       atomic.Pointer[cast.Session]
	playing                       atomic.Bool
	open, scanning, disconnecting *ui.Signal[bool]
	connecting                    *ui.Signal[string]
	active                        *ui.Signal[cast.Device]
	devices                       *ui.Signal[[]cast.Device]
}

func newCastController(a *App) *castController {
	ctx, cancel := context.WithCancel(context.Background())
	return &castController{a: a, ctx: ctx, cancel: cancel,
		open: ui.NewSignal(false), scanning: ui.NewSignal(false), disconnecting: ui.NewSignal(false),
		active: ui.NewSignal(cast.Device{}), connecting: ui.NewSignal(""),
		devices: ui.NewSignalFunc([]cast.Device(nil), slices.Equal[[]cast.Device]),
	}
}

func (c *castController) remote() bool { return c.session.Load() != nil }

func (c *castController) Close() {
	c.cancel()
	c.session.Store(nil)
}

func (c *castController) Play(ctx context.Context, t player.Track, pos time.Duration) error {
	if s := c.session.Load(); s != nil {
		s.Load(t, pos, true)
		return nil
	}
	err := c.a.backend.Play(ctx, t, pos)
	// Local restoration can still be resolving a source when a second
	// renderer finishes probing. Don't leave that decoder playing as well.
	if err == nil && c.remote() {
		_ = c.a.backend.Stop()
	}
	return err
}

func (c *castController) Pause() error {
	if s := c.session.Load(); s != nil {
		s.Pause()
		return nil
	}
	return c.a.backend.Pause()
}

func (c *castController) Stop() error {
	if s := c.session.Load(); s != nil {
		s.Stop()
		return nil
	}
	return c.a.backend.Stop()
}

func (c *castController) Seek(pos time.Duration) error {
	if s := c.session.Load(); s != nil {
		s.Seek(pos)
		return nil
	}
	return c.a.backend.Seek(pos)
}

func (c *castController) SetVolume(v float32) error {
	if s := c.session.Load(); s != nil {
		s.SetVolume(v)
		return nil
	}
	return c.a.backend.SetVolume(v)
}

func (c *castController) playerState(st player.PlayerState) {
	c.playing.Store(st.State == "playing")
}

func (c *castController) resolve(ctx context.Context, t player.Track) (cast.Source, error) {
	a := c.a
	input, headers, err := a.resolvePlaybackSource(ctx, t)
	if err != nil {
		return cast.Source{}, err
	}
	src := cast.Source{Input: input, Headers: headers}
	for _, meta := range a.tracks.Peek() {
		if meta.ID == t.ID {
			src.Suffix = meta.Suffix
			break
		}
	}
	if a.lib != nil && t.ID != "" {
		dir := a.coverCacheDir()
		src.Cover = func(ctx context.Context) ([]byte, error) {
			return a.lib.ReadCover(ctx, t.ID, a.artwork.cache, dir)
		}
	}
	return src, nil
}

func (c *castController) scan() {
	if c.scanning.Peek() || c.connecting.Peek() != "" || c.disconnecting.Peek() {
		return
	}
	c.scanning.Set(true)
	c.devices.Set(nil)
	go func() {
		err := cast.Discover(c.ctx, func(d cast.Device) {
			c.a.post(func() {
				if c.ctx.Err() != nil {
					return
				}
				devices := c.devices.Peek()
				i, _ := slices.BinarySearchFunc(devices, d, func(a, b cast.Device) int { return strings.Compare(a.Name, b.Name) })
				c.devices.Set(slices.Insert(devices, i, d))
			})
		})
		c.a.post(func() {
			if c.ctx.Err() != nil {
				return
			}
			c.scanning.Set(false)
			if err != nil && len(c.devices.Peek()) == 0 {
				c.a.showToast(c.a.T("cast.error.noNetwork"))
			}
		})
	}()
}

func (c *castController) connect(d cast.Device) {
	if c.connecting.Peek() != "" || c.disconnecting.Peek() || d.ID == c.active.Peek().ID {
		return
	}
	c.connecting.Set(d.ID)
	go func() {
		err := d.Probe(c.ctx)
		c.a.post(func() {
			if c.ctx.Err() != nil {
				return
			}
			c.connecting.Set("")
			if err != nil {
				c.a.showToast(c.a.T("cast.error.connectFailed"))
				return
			}
			c.transfer(d)
		})
	}()
}

func (c *castController) transfer(d cast.Device) {
	a := c.a
	s := cast.NewSession(c.ctx, d, c.resolve)
	if old := c.session.Swap(s); old != nil {
		old.Close()
	} else {
		_ = a.backend.Stop()
	}
	c.active.Set(d)
	s.SetVolume(a.pl.Volume())
	if current := a.pl.Current(); current != nil {
		s.Load(*current, a.pl.Position(), c.playing.Load())
	}
	go func() {
		err := s.Run(func(st cast.Status) {
			a.post(func() { c.applyStatus(s, st) })
		})
		a.post(func() { c.restore(s, err) })
	}()
}

func (c *castController) applyStatus(s *cast.Session, st cast.Status) {
	if c.session.Load() != s || !s.Current(st) {
		return
	}
	a := c.a
	if st.Ended {
		s.Stop()
		a.pl.SetPosition(0)
		a.pl.AdvanceToNext()
		return
	}
	a.pl.SetPosition(st.Position)
	if st.Duration > 0 {
		a.durationSeconds.Set(st.Duration.Seconds())
	}
	if st.Playing != c.playing.Load() {
		if st.Playing {
			a.pl.Play()
		} else {
			a.pl.Pause()
		}
	}
	if s.CurrentVolume(st) && int(a.pl.Volume()*100+0.5) != st.Volume {
		a.SetVolume(float64(st.Volume) / 100)
	}
}

func (c *castController) disconnect() {
	if s := c.session.Load(); s != nil && c.connecting.Peek() == "" && !c.disconnecting.Peek() {
		c.disconnecting.Set(true)
		s.Close()
	}
}

func (c *castController) restore(s *cast.Session, err error) {
	if c.ctx.Err() != nil || !c.session.CompareAndSwap(s, nil) {
		return
	}
	a := c.a
	c.active.Set(cast.Device{})
	c.disconnecting.Set(false)
	if err != nil {
		key := "cast.error.lost"
		switch err {
		case cast.ErrLoad:
			key = "cast.error.loadFailed"
		case cast.ErrControl:
			key = "cast.error.actionFailed"
		}
		a.showToast(i18n.Tf(a.lang.Peek(), key, map[string]string{"name": s.Device.Name}))
	}
	_ = a.backend.SetVolume(a.pl.Volume())
	if c.playing.Load() {
		// Resolving an SMB or remote stream can involve network I/O. Do not
		// perform it on the window thread, or resume after a newer command.
		generation := a.pl.Generation()
		go func() {
			if c.ctx.Err() == nil && !c.remote() && a.pl.Generation() == generation && c.playing.Load() {
				a.pl.Play()
			}
		}()
	}
}
