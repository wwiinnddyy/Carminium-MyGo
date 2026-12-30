package analysis

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os/exec"
	"time"

	"carminium-mygo/internal/player"
)

const (
	analysisRate  = 8000
	analysisLimit = 20 * time.Minute
)

// FFmpegAnalyzer decodes one bounded mono stream, retaining only per-second
// features and a 100 Hz onset envelope, never whole-track PCM.
type FFmpegAnalyzer struct{ Binary string }

func (a FFmpegAnalyzer) Analyze(ctx context.Context, path string, meta TrackMeta) (Profile, error) {
	p, err := a.Measure(ctx, path, meta)
	if err != nil {
		return nil, err
	}
	return Profile{"version": p.Version, "durationMs": p.DurationMS, "sampleRate": analysisRate, "title": meta.Title, "artist": meta.Artist, "tempo": map[string]any{"primary": p.BPM, "confidence": p.BPMConfidence}, "beats": map[string]any{"timesMs": p.BeatTimesMS}, "edges": map[string]any{"headSilenceMs": p.StartSilence.Milliseconds(), "tailSilenceMs": p.EndSilence.Milliseconds(), "tailKnown": p.DurationMS < analysisLimit.Milliseconds()}, "frames": p.Frames}, nil
}

func (a FFmpegAnalyzer) Measure(ctx context.Context, path string, meta TrackMeta) (*player.AudioProfile, error) {
	if meta.Duration > analysisLimit {
		return nil, &UnsupportedError{"track exceeds analysis limit"}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cfg := player.DecoderConfig{FFmpeg: a.Binary, SampleRate: analysisRate, Channels: 1, Limit: analysisLimit}
	cmd, err := player.BuildFFmpegCommandContext(ctx, cfg, path)
	if err != nil {
		return nil, err
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, &UnsupportedError{"ffmpeg unavailable"}
		}
		return nil, err
	}
	p, err := measureFeatures(ctx, pipe)
	if err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return nil, err
	}
	if waitErr != nil {
		return nil, waitErr
	}
	if p.DurationMS >= analysisLimit.Milliseconds() {
		return nil, &UnsupportedError{"truncated analysis"}
	}
	p.SourceHash = meta.SourceHash
	return p, nil
}

func measureFeatures(ctx context.Context, r io.Reader) (*player.AudioProfile, error) {
	const hop = analysisRate / 100
	p := &player.AudioProfile{Version: player.ProfileVersion}
	var raw [hop * 4 * 100]byte
	var onset []float32
	var prev, low, fast, lastLevel, totalPower float64
	var samples, first, last int
	first = -1
	for {
		n, err := io.ReadFull(r, raw[:])
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		if n < 4 {
			break
		}
		var energy, bass, bright, attacks, mid float64
		for i := 0; i+4 <= n; {
			var power float64
			end := min(n/4, i/4+hop) * 4
			count := (end - i) / 4
			for ; i < end; i += 4 {
				x := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i:])))
				if !(x >= -8 && x <= 8) {
					x = 0
				}
				// One-pole 170 Hz low and 2 kHz low-pass bands. A sustained
				// mid-band ratio is a vocal proxy, not speech recognition.
				low += .125 * (x - low)
				fast += .792 * (x - fast)
				power += x * x
				bass += low * low
				mid += (fast - low) * (fast - low)
				bright += (x - prev) * (x - prev)
				prev = x
			}
			level := math.Sqrt(power / float64(count))
			if level > .0018 {
				if first < 0 {
					first = samples
				}
				last = samples + count
			}
			attack := max(0, level-lastLevel)
			attacks += attack
			lastLevel = level
			energy += power
			samples += count
			onset = append(onset, float32(attack))
		}
		totalPower += energy
		rms := math.Sqrt(energy / float64(n/4))
		e := max(energy, 1e-10)
		transient := min(1, attacks/max(1e-6, rms*20))
		vocal := min(1, max(0, (mid/e-.14)*1.6)) * (1 - .6*transient)
		if rms < .004 {
			vocal = 0
		}
		p.Frames = append(p.Frames, player.MixFrame{RMSDB: float32(20 * math.Log10(max(1e-6, rms))), Low: float32(min(1, bass/e)), Brightness: float32(min(1, bright/(2*e))), Vocal: float32(vocal), Transient: float32(transient)})
		if err != nil {
			break
		}
	}
	if samples == 0 || first < 0 {
		return nil, errors.New("no audible samples")
	}
	p.DurationMS = int64(samples) * 1000 / analysisRate
	p.StartSilence = time.Duration(first) * time.Second / analysisRate
	p.EndSilence = time.Duration(samples-last) * time.Second / analysisRate
	p.Energy = math.Sqrt(totalPower / float64(samples))
	p.BPM, p.BPMConfidence, p.BeatTimesMS = beatGrid(onset)
	return p, nil
}

// Autocorrelate onset strength rather than raw waveform. Derive phase from
// measured peaks and refine each grid location to the strongest nearby onset.
func beatGrid(onset []float32) (float64, float64, []float64) {
	if len(onset) < 400 {
		return 0, 0, nil
	}
	var sum float64
	for _, v := range onset {
		sum += float64(v)
	}
	mean := float32(sum / float64(len(onset)))
	var norm float64
	for i, v := range onset {
		v = max(0, v-mean)
		onset[i] = v
		norm += float64(v * v)
	}
	if norm < 1e-8 {
		return 0, 0, nil
	}
	var score [102]float64
	best := 0
	for lag := 29; lag <= 101; lag++ {
		var dot float64
		for i := lag; i < len(onset); i++ {
			dot += float64(onset[i] * onset[i-lag])
		}
		score[lag] = dot / norm
		if lag >= 30 && lag <= 100 && score[lag] > score[best] {
			best = lag
		}
	}
	if best == 0 || score[best] < .08 {
		return 0, 0, nil
	}
	// Fit the fractional lag so a 128 BPM drum does not drift over minutes.
	lag := float64(best)
	if den := 2 * (2*score[best] - score[best-1] - score[best+1]); den > 0 {
		lag += (score[best+1] - score[best-1]) / den
	}
	phase := make([]float64, best)
	for i, v := range onset {
		j := int(math.Round(math.Mod(float64(i), lag))) % best
		phase[j] += float64(v)
	}
	peak := 0
	for i, v := range phase {
		if v > phase[peak] {
			peak = i
		}
	}
	beats := make([]float64, 0, len(onset)/best+1)
	for at := float64(peak); at < float64(len(onset))-.5; at += lag {
		ix := int(math.Round(at))
		pick := ix
		for j := max(0, ix-4); j <= min(len(onset)-1, ix+4); j++ {
			if onset[j] > onset[pick] {
				pick = j
			}
		}
		beats = append(beats, float64(pick*10))
	}
	return 6000 / lag, min(1, score[best]), beats
}
