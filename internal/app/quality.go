package app

import (
	"fmt"
	"strings"

	"carminium-mygo/internal/analysis"
	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/player"
)

func (a *App) trackSourceInfo(t Track) player.MediaInfo {
	info := a.backend.sourceInfo(t.ID)
	if info.Codec == "" {
		info.Codec = t.Codec
	}
	if info.Profile == "" {
		info.Profile = t.Profile
	}
	if info.SampleRate == 0 {
		info.SampleRate = t.SampleRate
	}
	if info.Channels == 0 {
		info.Channels = t.Channels
	}
	if info.Bits == 0 {
		info.Bits = t.BitDepth
	}
	if info.Bitrate == 0 {
		info.Bitrate = int64(t.Bitrate) * 1000
	}
	return info
}

func sourceQuality(t Track, info player.MediaInfo) string {
	path := t.Path
	if info.Codec == "" && t.Format != "" {
		path = "." + strings.TrimPrefix(t.Format, ".")
	}
	return analysis.ClassifyQualityWithPath(info.Codec, info.SampleRate, info.Bits, info.Channels, info.Profile, path).Class
}

func (a *App) trackQualityLabel(t Track) string {
	if !a.showQuality.Get() || t.ID == "" {
		return ""
	}
	_ = a.qualityRev.Get()
	quality := sourceQuality(t, a.trackSourceInfo(t))
	if quality == "" {
		return ""
	}
	return a.T("np.quality." + quality)
}

func (a *App) showOutputInfo(t Track) {
	lang := a.lang.Peek()
	tr := func(key string) string { return i18n.T(lang, "np.qualityInfo."+key) }
	flag := func(enabled bool) string {
		if enabled {
			return tr("enabled")
		}
		return tr("disabled")
	}
	channelLabel := func(n int) string {
		switch n {
		case 1:
			return tr("mono")
		case 2:
			return tr("stereo")
		case 0:
			return "—"
		default:
			return fmt.Sprintf("%s (%d)", tr("multichannel"), n)
		}
	}
	var body strings.Builder
	row := func(key string, value any) { fmt.Fprintf(&body, "%s: %v\n", tr(key), value) }
	info := a.trackSourceInfo(t)
	if info.Codec != "" {
		row("codec", strings.ToUpper(info.Codec))
	}
	if info.SampleRate > 0 {
		row("sampleRate", fmt.Sprintf("%d Hz", info.SampleRate))
	}
	if info.Bits > 0 {
		row("bitDepth", fmt.Sprintf("%d bit", info.Bits))
	}
	if info.Bitrate > 0 {
		row("bitrate", fmt.Sprintf("%d kbps", info.Bitrate/1000))
	}
	if info.Channels > 0 {
		row("channels", channelLabel(info.Channels))
	}
	if a.cast.remote() {
		row("outputMode", "DLNA")
	} else {
		rate, channels, exclusive, device := a.backend.outputInfo()
		mode := "sharedMode"
		if exclusive {
			mode = "exclusiveMode"
		}
		fmt.Fprintf(&body, "\n%s\n", tr("outputSection"))
		row("outputMode", tr(mode))
		if device != "" {
			row("outputDevice", device)
		}
		if rate > 0 {
			row("sampleRate", fmt.Sprintf("%d Hz", rate))
		}
		if rate > 0 && info.SampleRate > 0 {
			row("resample", flag(rate != info.SampleRate))
		}
		if channels > 0 {
			row("channels", channelLabel(channels))
		}
		fmt.Fprintf(&body, "\n%s\n", tr("processingSection"))
		row("equalizer", flag(a.eqEnabled.Peek()))
		row("tempoPitch", fmt.Sprintf("%.2f× / %+.0f st", a.playbackRate.Peek(), float64(a.pitchSemitones.Peek())))
		row("normalization", flag(a.volumeNorm.Peek()))
		row("limiter", flag(a.compressor.Peek()))
	}
	a.openInfoDialog(tr("title"), strings.TrimSpace(body.String()), false)
}
