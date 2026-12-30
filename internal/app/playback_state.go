package app

import (
	"context"
	"runtime/debug"
	"runtime/metrics"
	"time"

	"carminium-mygo/internal/player"
)

// Window-thread projection. A seek must update the timeline immediately but
// must not decode the cover, rebuild the queue, or restart online lookups.
type playbackUIState struct {
	id, state                 string
	generation, queueRevision uint64
	index                     int
	lastSystemPosition        time.Duration
	trimTimer                 *time.Timer
	lastTrim                  time.Time
}

func (p *playbackUIState) cancelTrim() {
	if p.trimTimer != nil {
		if p.trimTimer.Stop() {
			p.lastTrim = time.Time{}
		}
		p.trimTimer = nil
	}
}

// A stopped player can stay quiet for minutes without another allocation
// triggering GC. Return large bursts after the exit animation, never in the
// decode loop, at gapless transitions, or while dragging the seek handle.
func (p *playbackUIState) trimAfterStop() {
	p.cancelTrim()
	if time.Since(p.lastTrim) < 15*time.Second {
		return
	}
	p.lastTrim = time.Now()
	p.trimTimer = time.AfterFunc(1500*time.Millisecond, func() {
		samples := [...]metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}, {Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}}
		metrics.Read(samples[:])
		free, objects, live := samples[0].Value.Uint64(), samples[1].Value.Uint64(), samples[2].Value.Uint64()
		if free+objects >= live+(8<<20) {
			debug.FreeOSMemory()
		}
	})
}

func (a *App) applyPlaybackState(st player.PlayerState) {
	if a.quitting || st.Generation != a.pl.Generation() {
		return
	}
	last := &a.playback
	if st.State == "playing" {
		last.cancelTrim()
	}
	id := ""
	if st.Current != nil {
		id = st.Current.ID
	}
	changed := last.id != id
	if last.queueRevision != st.QueueRevision || last.index != st.CurrentIndex || changed {
		last.queueRevision, last.index = st.QueueRevision, st.CurrentIndex
		a.queueRev.Update(func(v int) int { return v + 1 })
	}
	if !changed && last.state == st.State && last.generation == st.Generation {
		return
	}
	transportChanged := last.state != st.State
	last.state, last.id, last.generation = st.State, id, st.Generation
	a.playing.Set(st.State == "playing")
	a.position.Set(st.Position)
	a.positionSeconds.Set(st.Position.Seconds())
	if changed || st.Duration > 0 {
		a.durationSeconds.Set(st.Duration.Seconds())
	}
	if st.Current != nil {
		a.selected.Set(id)
	}
	if changed {
		a.clearLyricCache()
		a.lyricsOnlineTID = ""
		a.lyricsOnlineText.Set("")
		a.lyricsOnlineTrans.Set("")
		cur := a.currentTrackPeek()
		a.liked.Set(cur.Liked)
		a.refreshMonetPalette()
		if src := a.lyricsSource.Peek(); src != "" && src != "embedded" && st.State == "playing" {
			a.fetchOnlineLyrics(src, cur)
		}
	}
	if st.State == "stopped" && (changed || transportChanged) {
		a.clearLyricCache()
		a.requestMediaLyrics(context.Background(), "", false)
		a.releasePlaybackFrames()
		a.artwork.trimIdle()
		if a.win != nil {
			last.trimAfterStop()
		}
	}
	if changed || transportChanged {
		if st.Current != nil {
			switch st.State {
			case "playing":
				a.status.Set("正在播放：" + st.Current.Title)
			case "paused":
				a.status.Set("已暂停：" + st.Current.Title)
			default:
				a.status.Set("已停止")
			}
		}
		a.updateSystemNowPlaying()
		a.updateThumbBar()
	} else if a.nowPlaying != nil {
		a.nowPlaying.SetPlayback(a.playing.Peek(), st.Position)
	}
	last.lastSystemPosition = st.Position
	if a.settings.DiscordRPC {
		a.syncDiscordRPC()
	}
}

func (a *App) applyLatestPosition() {
	a.positionPosted.Store(false)
	if a.quitting {
		return
	}
	pos := a.pl.Position()
	a.position.Set(pos)
	a.positionSeconds.Set(pos.Seconds())
	if a.nowPlaying == nil {
		return
	}
	if a.smtcLyrics.Peek() {
		a.maybeUpdateSMTCLyric(pos)
	} else {
		a.syncSystemPosition(pos)
	}
}

// SMTC advances its own clock. On Windows each SetPlayback also re-uploads
// the thumbnail, so correct drift separately from the full-rate UI clock.
func (a *App) syncSystemPosition(pos time.Duration) {
	diff := pos - a.playback.lastSystemPosition
	if diff >= 0 && diff < time.Second {
		return
	}
	a.playback.lastSystemPosition = pos
	a.nowPlaying.SetPlayback(a.playing.Peek(), pos)
}
