package analysis

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Analyzer produces a profile. Implementations should honor context cancellation.
type Analyzer interface {
	Analyze(context.Context, string, TrackMeta) (Profile, error)
}

// TrackMeta contains stable metadata passed to analyzers.
type TrackMeta struct {
	Title, Artist string
	Duration      time.Duration
	SourceHash    string
}

// Outcome is an explicit status, never a fabricated successful profile.
type Outcome struct {
	State   State
	Profile Profile
	Err     error
}

// UnsupportedError identifies missing ffmpeg/native analysis support.
type UnsupportedError struct{ Reason string }

func (e *UnsupportedError) Error() string {
	if e.Reason == "" {
		return "analysis unavailable"
	}
	return "analysis unavailable: " + e.Reason
}

// Service coalesces same-track work and serializes analysis globally.
type Service struct {
	Store     *Store
	Analyzer  Analyzer
	mu        sync.Mutex
	inflight  map[analysisKey]*job
	queue     chan request
	closeOnce sync.Once
	closed    bool
	stats     Stats
	close     chan struct{}
	workerCtx context.Context
	cancel    context.CancelFunc
}

type analysisKey struct{ id, hash string }
type job struct {
	done    chan struct{}
	result  Outcome
	waiters int
	cancel  context.CancelFunc
}

type request struct {
	key  analysisKey
	path string
	meta TrackMeta
	ctx  context.Context
	job  *job
}

// Stats reports analyzer activity.
type Stats struct {
	Analyzed, Failures, CacheHits int64
	TotalCost                     time.Duration
	Pending                       int
}

func NewService(store *Store, a Analyzer) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{Store: store, Analyzer: a, inflight: make(map[analysisKey]*job), queue: make(chan request, 64), close: make(chan struct{}), workerCtx: ctx, cancel: cancel}
	go s.worker()
	return s
}

// Analyze coalesces the same revision and cancels decoding when the last
// interested caller leaves. Never block other callers on an unqueued job.
func (s *Service) Analyze(ctx context.Context, id, path string, meta TrackMeta) Outcome {
	if id == "" || path == "" {
		return Outcome{State: StateUnsupported, Err: &UnsupportedError{"missing track path"}}
	}
	if err := ctx.Err(); err != nil {
		return Outcome{State: StatePending, Err: err}
	}
	key := analysisKey{id, meta.SourceHash}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return Outcome{State: StateError, Err: context.Canceled}
	}
	j := s.inflight[key]
	if j == nil {
		work, cancel := context.WithCancel(s.workerCtx)
		j = &job{done: make(chan struct{}), cancel: cancel}
		select {
		case s.queue <- request{key, path, meta, work, j}:
			s.inflight[key] = j
		default:
			cancel()
			s.mu.Unlock()
			return Outcome{State: StatePending, Err: errors.New("analysis queue full")}
		}
	}
	j.waiters++
	s.mu.Unlock()
	select {
	case <-j.done:
		return j.result
	case <-s.close:
		return Outcome{State: StateError, Err: context.Canceled}
	case <-ctx.Done():
		s.mu.Lock()
		j.waiters--
		if j.waiters == 0 && s.inflight[key] == j {
			delete(s.inflight, key)
			j.cancel()
		}
		s.mu.Unlock()
		return Outcome{State: StatePending, Err: ctx.Err()}
	}
}

func (s *Service) worker() {
	for r := range s.queue {
		start := time.Now()
		out, hit := s.run(r)
		r.job.cancel()
		s.mu.Lock()
		if hit {
			s.stats.CacheHits++
		} else if out.State == StateReady {
			s.stats.Analyzed++
			s.stats.TotalCost += time.Since(start)
		} else if !errors.Is(out.Err, context.Canceled) {
			s.stats.Failures++
		}
		if s.inflight[r.key] == r.job {
			delete(s.inflight, r.key)
		}
		r.job.result = out
		close(r.job.done)
		s.mu.Unlock()
	}
}

func (s *Service) run(r request) (Outcome, bool) {
	if err := r.ctx.Err(); err != nil {
		return Outcome{State: StateError, Err: err}, false
	}
	if s.Store != nil {
		if record, ok, e := s.Store.Get(r.ctx, r.key.id, r.key.hash); e == nil && ok {
			return Outcome{State: StateReady, Profile: record.Profile}, true
		}
	}
	if s.Analyzer == nil {
		return Outcome{State: StateUnsupported, Err: &UnsupportedError{"no analyzer configured"}}, false
	}
	start := time.Now()
	p, err := s.Analyzer.Analyze(r.ctx, r.path, r.meta)
	if err == nil {
		err = r.ctx.Err()
	}
	if err == nil && s.Store != nil {
		err = s.Store.Set(r.ctx, r.key.id, r.key.hash, p, time.Since(start))
	}
	if err != nil {
		state := StateError
		var unsupported *UnsupportedError
		if errors.As(err, &unsupported) {
			state = StateUnsupported
		}
		return Outcome{State: state, Err: err}, false
	}
	return Outcome{State: StateReady, Profile: p}, false
}

func (s *Service) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stats
	st.Pending = len(s.inflight)
	return st
}

func (s *Service) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closed = true
		s.cancel()
		close(s.close)
		close(s.queue)
	})
}

// UnsupportedAnalyzer explicitly reports native/ffmpeg absence.
type UnsupportedAnalyzer struct{ Reason string }

func (a UnsupportedAnalyzer) Analyze(context.Context, string, TrackMeta) (Profile, error) {
	return nil, &UnsupportedError{a.Reason}
}

// Loudness is a cached EBU-R128 style measurement.
type Loudness struct {
	IntegratedLUFS float64 `json:"integrated_lufs"`
	TruePeak       float64 `json:"true_peak"`
	GainDB         float64 `json:"gain_db"`
	State          State   `json:"state"`
	Error          string  `json:"error,omitempty"`
}

var (
	eburIntegratedRE = regexp.MustCompile(`I:\s*(-?\d+(?:\.\d+)?)\s*LUFS`)
	eburPeakRE       = regexp.MustCompile(`Peak:\s*(-?\d+(?:\.\d+)?)\s*dBFS`)
)

// MeasureLoudness measures EBU R128 integrated loudness and true peak via FFmpeg.
func MeasureLoudness(ctx context.Context, ffmpegBin, path string, targetLUFS float64) Loudness {
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}
	if targetLUFS == 0 {
		targetLUFS = -14.0
	}
	cmd := exec.CommandContext(ctx, ffmpegBin, "-v", "info", "-nostdin", "-nostats", "-hide_banner", "-i", path, "-map", "0:a:0", "-af", "ebur128=peak=true:framelog=verbose", "-f", "null", "-")
	hideWindow(cmd)
	var log loudnessLog
	cmd.Stderr = &log
	err := cmd.Run()
	if err != nil {
		return Loudness{State: StateError, Error: err.Error()}
	}
	text := string(log.data)
	im := eburIntegratedRE.FindAllStringSubmatch(text, -1)
	if len(im) == 0 {
		return Loudness{State: StateError, Error: "missing ebur128 integrated loudness"}
	}
	lufs, _ := strconv.ParseFloat(im[len(im)-1][1], 64)
	tp := 0.0
	if pm := eburPeakRE.FindAllStringSubmatch(text, -1); len(pm) > 0 {
		tp, _ = strconv.ParseFloat(pm[len(pm)-1][1], 64)
	}
	gainDB := targetLUFS - lufs
	if gainDB > 12 {
		gainDB = 12
	} else if gainDB < -24 {
		gainDB = -24
	}
	// Peak ceiling at -1 dBFS (matching audio_engine.js:1474-1540)
	if tp+gainDB > -1.0 {
		gainDB = -1.0 - tp
	}
	return Loudness{
		IntegratedLUFS: lufs,
		TruePeak:       tp,
		GainDB:         gainDB,
		State:          StateReady,
	}
}

// LinearGain converts dB gain to a bounded linear multiplier.
func (l Loudness) LinearGain() float64 {
	if l.State != StateReady {
		return 1.0
	}
	return math.Pow(10, l.GainDB/20.0)
}

// Quality classifies decoded audio without guessing when metadata is absent.
type Quality struct {
	Class      string `json:"class"`
	Codec      string `json:"codec,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Bits       int    `json:"bits,omitempty"`
	Bitrate    int64  `json:"bitrate,omitempty"`
	State      State  `json:"state"`
}

var (
	atmosJOCRE  = regexp.MustCompile(`\bjoc\b`)
	losslessSet = map[string]bool{"flac": true, "alac": true, "ape": true, "wavpack": true, "wv": true, "truehd": true, "mlp": true, "tta": true, "tak": true, "als": true, "dst": true, "dsf": true, "dff": true, "aiff": true, "aif": true, "aifc": true, "wav": true, "wave": true, "mp4als": true, "shorten": true, "wmalossless": true, "wmav2lossless": true}
)

// ClassifyQuality maps codec metadata to standard/lossless/hires/atmos.
func ClassifyQuality(codec string, sampleRate, bits, channels int, profile string) Quality {
	return ClassifyQualityWithPath(codec, sampleRate, bits, channels, profile, "")
}

// ClassifyQualityDetailed is the probe-facing form. Bitrate is retained as
// display metadata and never affects lossless classification.
func ClassifyQualityDetailed(codec string, sampleRate, bits, channels int, bitrate int64, profile, path string) Quality {
	q := ClassifyQualityWithPath(codec, sampleRate, bits, channels, profile, path)
	q.Bitrate = bitrate
	q.Channels = channels
	return q
}

// ClassifyQualityWithPath also considers file extension when codec metadata is missing.
func ClassifyQualityWithPath(codec string, sampleRate, bits, channels int, profile, path string) Quality {
	q := Quality{Codec: codec, SampleRate: sampleRate, Channels: channels, Bits: bits, State: StateReady}
	c := strings.ToLower(strings.TrimSpace(codec))
	hints := strings.ToLower(profile)
	if strings.Contains(hints, "atmos") || atmosJOCRE.MatchString(hints) || c == "ac4" || (c == "truehd" && channels >= 8) {
		q.Class = "atmos"
		return q
	}
	if c == "" {
		if i := strings.IndexAny(path, "?#"); i >= 0 {
			path = path[:i]
		}
		c = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		switch c {
		case "mp3", "mp2", "aac", "ogg", "oga", "opus", "wma", "webm", "weba", "mpc", "ac3", "eac3", "ec3":
			q.Class = "standard"
		default:
			if losslessSet[c] {
				q.Class = "lossless"
			} else {
				q.State = StateUnsupported
			}
		}
		return q
	}
	q.Class = "standard"
	if losslessSet[c] || c == "pcm" || strings.HasPrefix(c, "pcm_") || strings.HasPrefix(c, "dsd_") {
		q.Class = "lossless"
		if sampleRate > 48000 || bits > 24 {
			q.Class = "hires"
		}
	}
	return q
}

// Keep only FFmpeg's final summary, even for files with very large tags.
type loudnessLog struct{ data []byte }

func (w *loudnessLog) Write(p []byte) (int, error) {
	const limit = 4096
	n := len(p)
	if n >= limit {
		p = p[n-limit:]
		w.data = w.data[:0]
	} else if drop := n + len(w.data) - limit; drop > 0 {
		w.data = w.data[:copy(w.data, w.data[drop:])]
	}
	w.data = append(w.data, p...)
	return n, nil
}
