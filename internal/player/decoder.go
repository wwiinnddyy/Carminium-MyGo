package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	ErrDecoderUnavailable = errors.New("decoder_unavailable")
	ErrDecoderFormat      = errors.New("decoder_format")
)

type DecoderConfig struct {
	FFmpeg     string
	FFprobe    string
	SampleRate int
	Channels   int
	Layout     string
	StartAt    time.Duration
	Headers    string
	Tempo      float64
	ReadTags   bool
	Limit      time.Duration
}

type MediaInfo struct {
	Duration   float64 `json:"duration"`
	SampleRate int
	Channels   int
	Layout     string
	Codec      string
	Profile    string
	Bitrate    int64
	Bits       int
	BitDepth   int
	Format     string
	LongName   string
	Tags       map[string]string
}

func (c DecoderConfig) normalized() DecoderConfig {
	if c.FFmpeg == "" {
		c.FFmpeg = "ffmpeg"
	}
	if c.FFprobe == "" {
		c.FFprobe = "ffprobe"
	}
	return c
}

// FindBinary locates a bundled ffmpeg/ffprobe binary in resourcesDir, next to
// the executable, or on PATH.
func FindBinary(resourcesDir, base string) string {
	exeName := base
	platformDir := runtime.GOOS
	if runtime.GOOS == "windows" {
		exeName += ".exe"
		platformDir = "win32"
	}
	candidates := []string{}
	if resourcesDir != "" {
		candidates = append(candidates,
			filepath.Join(resourcesDir, "bin", platformDir, exeName),
			filepath.Join(resourcesDir, "bin", runtime.GOOS, exeName),
			filepath.Join(resourcesDir, "bin", exeName),
		)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "bin", platformDir, exeName),
			filepath.Join(dir, "resources", "bin", platformDir, exeName),
			filepath.Join(dir, exeName),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath(exeName); err == nil {
		return p
	}
	if p, err := exec.LookPath(base); err == nil {
		return p
	}
	return ""
}

func BuildFFmpegCommand(c DecoderConfig, input string) (*exec.Cmd, error) {
	return BuildFFmpegCommandContext(context.Background(), c, input)
}

func BuildFFmpegCommandContext(ctx context.Context, c DecoderConfig, input string) (*exec.Cmd, error) {
	c = c.normalized()
	if strings.TrimSpace(input) == "" || c.SampleRate <= 0 || c.Channels <= 0 {
		return nil, fmt.Errorf("%w: negotiated sample format is required", ErrDecoderFormat)
	}
	// Explicit f32le output is mandatory. No fallback to a partial/unknown format.
	args := []string{"-v", "error", "-nostdin"}
	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		args = append(args, "-rw_timeout", "12000000")
	}
	if strings.TrimSpace(c.Headers) != "" {
		args = append(args, "-headers", c.Headers)
	}
	if c.StartAt > 0 {
		args = append(args, "-ss", formatSeek(c.StartAt))
	}
	args = append(args, "-i", input, "-f", "f32le", "-ar", strconv.Itoa(c.SampleRate), "-ac", strconv.Itoa(c.Channels), "-acodec", "pcm_f32le")
	if c.Limit > 0 {
		args = append(args, "-t", formatSeek(c.Limit))
	}
	var filters []string
	if c.Tempo >= 0.5 && c.Tempo <= 2.0 && c.Tempo != 1.0 {
		filters = append(filters, "atempo="+strconv.FormatFloat(c.Tempo, 'f', 4, 64))
	}
	if c.Channels > 2 && c.Layout != "" {
		filters = append(filters, "aformat=sample_fmts=flt:channel_layouts="+c.Layout)
	}
	if len(filters) > 0 {
		args = append(args, "-af", strings.Join(filters, ","))
	}
	args = append(args, "pipe:1")
	cmd := exec.CommandContext(ctx, c.FFmpeg, args...)
	hideWindow(cmd)
	return cmd, nil
}

func formatSeek(position time.Duration) string {
	if position < 0 {
		position = 0
	}
	return strconv.FormatFloat(position.Seconds(), 'f', 3, 64)
}

func Probe(ctx context.Context, c DecoderConfig, input string) (MediaInfo, error) {
	c = c.normalized()
	if strings.TrimSpace(input) == "" {
		return MediaInfo{}, fmt.Errorf("%w: empty input", ErrDecoderFormat)
	}
	if err := ctx.Err(); err != nil {
		return MediaInfo{}, err
	}
	var local MediaInfo
	if !strings.Contains(input, "://") {
		local = probeContainer(ctx, input)
		if local.Codec != "" && !c.ReadTags {
			return local, nil
		}
	}
	args := []string{"-v", "error", "-select_streams", "a:0", "-print_format", "json", "-show_format", "-show_streams"}
	if strings.TrimSpace(c.Headers) != "" {
		args = append(args, "-headers", c.Headers)
	}
	args = append(args, "-i", input)
	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, c.FFprobe, args...)
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("%w: %v", ErrDecoderUnavailable, err)
	}
	if err := cmd.Start(); err != nil {
		if probeCtx.Err() != nil {
			return MediaInfo{}, probeCtx.Err()
		}
		if local.Codec != "" {
			return local, nil
		}
		return MediaInfo{}, fmt.Errorf("%w: %v", ErrDecoderUnavailable, err)
	}
	const maxProbe = 512 << 10
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxProbe+1))
	if len(out) > maxProbe || readErr != nil {
		// Never Wait on a writer blocked on a full stdout pipe.
		cancel()
		_ = cmd.Wait()
		return MediaInfo{}, fmt.Errorf("%w: unreadable or oversized ffprobe output", ErrDecoderFormat)
	}
	err = cmd.Wait()
	if probeCtx.Err() != nil {
		return MediaInfo{}, probeCtx.Err()
	}
	if err != nil {
		if local.Codec != "" {
			return local, nil
		}
		return MediaInfo{}, fmt.Errorf("%w: %v", ErrDecoderFormat, err)
	}
	return parseProbe(out)
}

func parseProbe(out []byte) (MediaInfo, error) {
	var raw struct {
		Format struct {
			Duration       string            `json:"duration"`
			BitRate        string            `json:"bit_rate"`
			FormatName     string            `json:"format_name"`
			SampleRate     string            `json:"sample_rate"`
			FormatLongName string            `json:"format_long_name"`
			Tags           map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			CodecName        string            `json:"codec_name"`
			Profile          string            `json:"profile"`
			CodecLongName    string            `json:"codec_long_name"`
			CodecTag         string            `json:"codec_tag_string"`
			Duration         string            `json:"duration"`
			SampleRate       string            `json:"sample_rate"`
			Channels         int               `json:"channels"`
			ChannelLayout    string            `json:"channel_layout"`
			BitsPerRawSample string            `json:"bits_per_raw_sample"`
			BitsPerSample    int               `json:"bits_per_sample"`
			BitRate          string            `json:"bit_rate"`
			Tags             map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return MediaInfo{}, fmt.Errorf("%w: invalid ffprobe output", ErrDecoderFormat)
	}
	if len(raw.Streams) == 0 {
		return MediaInfo{}, fmt.Errorf("%w: no audio stream", ErrDecoderFormat)
	}
	s := raw.Streams[0]
	info := MediaInfo{Channels: s.Channels, Layout: s.ChannelLayout, Codec: s.CodecName, Profile: s.Profile,
		Format: raw.Format.FormatName, LongName: s.CodecLongName, Tags: map[string]string{}}
	info.Bits, _ = strconv.Atoi(s.BitsPerRawSample)
	if info.Bits <= 0 {
		info.Bits = s.BitsPerSample
	}
	info.BitDepth = info.Bits
	for _, duration := range []string{raw.Format.Duration, s.Duration} {
		if sec, err := strconv.ParseFloat(duration, 64); err == nil && sec > 0 && !math.IsInf(sec, 0) {
			info.Duration = sec
			break
		}
	}
	info.SampleRate, _ = strconv.Atoi(s.SampleRate)
	if info.SampleRate <= 0 {
		info.SampleRate, _ = strconv.Atoi(raw.Format.SampleRate)
	}
	info.Bitrate, _ = strconv.ParseInt(s.BitRate, 10, 64)
	if info.Bitrate <= 0 {
		info.Bitrate, _ = strconv.ParseInt(raw.Format.BitRate, 10, 64)
	}
	for k, v := range raw.Format.Tags {
		info.Tags[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	for k, v := range s.Tags {
		key := strings.ToLower(strings.TrimSpace(k))
		if _, ok := info.Tags[key]; !ok {
			info.Tags[key] = strings.TrimSpace(v)
		}
	}
	if info.LongName == "" {
		info.LongName = raw.Format.FormatLongName
	}
	// Keep the short profile usable by existing quality callers even when
	// the Atmos/JOC marker lives in a container tag or codec description.
	atmos := func(text string) bool {
		text = strings.ToLower(text)
		if strings.Contains(text, "atmos") {
			return true
		}
		for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r < 'a' || r > 'z' }) {
			if w == "joc" {
				return true
			}
		}
		return false
	}
	if !atmos(info.Profile) {
		hint := atmos(info.LongName) || atmos(s.CodecTag) || atmos(raw.Format.FormatLongName)
		for k, v := range info.Tags {
			if hint || atmos(k) || atmos(v) {
				hint = true
				break
			}
		}
		if hint {
			info.Profile = strings.TrimSpace(info.Profile + " Atmos")
		}
	}
	if info.Channels <= 0 {
		return MediaInfo{}, fmt.Errorf("%w: missing channels", ErrDecoderFormat)
	}
	return info, nil
}

func StartFFmpeg(ctx context.Context, c DecoderConfig, input string) (*exec.Cmd, error) {
	cmd, err := BuildFFmpegCommandContext(ctx, c, input)
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("%w: %v", ErrDecoderUnavailable, err)
		}
		return nil, fmt.Errorf("%w: %v", ErrDecoderFormat, err)
	}
	return cmd, nil
}
