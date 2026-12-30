package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
)

// Only inspect bounded header regions; ambiguous, truncated or unsupported
// containers fall through to ffprobe. Never read the whole mdat or cover art.
type containerReader struct {
	ctx   context.Context
	file  *os.File
	size  int64
	reads int
}

func (r *containerReader) read(at int64, dst []byte) bool {
	if at < 0 || at > r.size-int64(len(dst)) || r.reads >= 512 || r.ctx.Err() != nil {
		return false
	}
	r.reads++
	_, err := r.file.ReadAt(dst, at)
	return err == nil
}

func probeContainer(ctx context.Context, path string) MediaInfo {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() < 16 {
		return MediaInfo{}
	}
	f, err := os.Open(path)
	if err != nil {
		return MediaInfo{}
	}
	defer f.Close()
	r := containerReader{ctx: ctx, file: f, size: st.Size()}
	var h [42]byte
	if !r.read(0, h[:16]) {
		return MediaInfo{}
	}
	var m MediaInfo
	switch {
	case string(h[:4]) == "fLaC":
		if !r.read(0, h[:]) || h[4]&0x7f != 0 || binary.BigEndian.Uint32(h[4:])&0xffffff < 34 {
			return MediaInfo{}
		}
		v := binary.BigEndian.Uint64(h[18:])
		m = MediaInfo{Codec: "flac", Format: "flac", SampleRate: int(v >> 44), Channels: int(v>>41&7) + 1, Bits: int(v>>36&31) + 1}
		if m.SampleRate > 0 {
			m.Duration = float64(v&0xfffffffff) / float64(m.SampleRate)
		}
	case string(h[:4]) == "RIFF" && string(h[8:12]) == "WAVE":
		m = r.wav()
	case string(h[:4]) == "OggS":
		m = r.ogg()
	case string(h[4:8]) == "ftyp" || string(h[4:8]) == "moov" || string(h[4:8]) == "styp":
		m = r.mp4()
	case string(h[:3]) == "ID3" || h[0] == 0xff && h[1]&0xe0 == 0xe0:
		m = r.mpeg(h[:16])
	}
	if m.Codec == "" || m.SampleRate <= 0 || m.Channels <= 0 || m.Duration <= 0 {
		return MediaInfo{}
	}
	if m.Bitrate == 0 {
		m.Bitrate = int64(float64(r.size) * 8 / m.Duration)
	}
	m.BitDepth = m.Bits
	switch m.Channels {
	case 1:
		m.Layout = "mono"
	case 2:
		m.Layout = "stereo"
	}
	return m
}

func (r *containerReader) wav() MediaInfo {
	var h [40]byte
	var size, rate uint32
	var m MediaInfo
	le := binary.LittleEndian
	for off := int64(12); r.read(off, h[:8]); {
		n := le.Uint32(h[4:])
		off += 8
		if n == 0xffffffff || off+int64(n) > r.size {
			break
		}
		switch string(h[:4]) {
		case "fmt ":
			if n < 16 || !r.read(off, h[:min(n, 40)]) {
				return MediaInfo{}
			}
			kind := le.Uint16(h[:])
			m = MediaInfo{Format: "wav", Channels: int(le.Uint16(h[2:])), SampleRate: int(le.Uint32(h[4:])), Bits: int(le.Uint16(h[14:]))}
			rate = le.Uint32(h[8:])
			if kind == 0xfffe && n >= 40 {
				kind = le.Uint16(h[24:])
				if valid := int(le.Uint16(h[18:])); valid > 0 && valid <= m.Bits {
					m.Bits = valid
				}
			}
			switch kind {
			case 1:
				m.Codec = map[int]string{8: "pcm_u8", 16: "pcm_s16le", 24: "pcm_s24le", 32: "pcm_s32le"}[m.Bits]
			case 3:
				m.Codec = map[int]string{32: "pcm_f32le", 64: "pcm_f64le"}[m.Bits]
			case 6:
				m.Codec = "pcm_alaw"
			case 7:
				m.Codec = "pcm_mulaw"
			}
		case "data":
			size = n
		}
		if size > 0 && rate > 0 {
			m.Duration = float64(size) / float64(rate)
			m.Bitrate = int64(rate) * 8
			return m
		}
		off += int64(n) + int64(n&1)
	}
	return MediaInfo{}
}

func (r *containerReader) mpeg(h []byte) MediaInfo {
	var off int64
	if string(h[:3]) == "ID3" {
		for _, b := range h[6:10] {
			off = off<<7 | int64(b&0x7f)
		}
		off += 10
		if h[5]&16 != 0 {
			off += 10
		}
	}
	if off >= r.size {
		return MediaInfo{}
	}
	b := make([]byte, min(32768, r.size-off))
	if !r.read(off, b) {
		return MediaInfo{}
	}
	be := binary.BigEndian
	for pos := 0; pos+4 <= len(b); pos++ {
		f := b[pos:]
		if f[0] != 0xff || f[1]&0xe0 != 0xe0 {
			continue
		}
		ver, layer, br, freq := f[1]>>3&3, f[1]>>1&3, f[2]>>4, f[2]>>2&3
		if ver == 1 || layer == 0 || freq == 3 || br == 0 || br == 15 {
			continue
		}
		rate := [3]int{44100, 48000, 32000}[freq]
		if ver == 2 {
			rate /= 2
		} else if ver == 0 {
			rate /= 4
		}
		kbps := [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[br]
		if ver != 3 {
			kbps = [15]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[br]
			if layer == 3 {
				kbps = [15]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256}[br]
			}
		} else if layer == 2 {
			kbps = [15]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384}[br]
		} else if layer == 3 {
			kbps = [15]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}[br]
		}
		samples := 1152
		if layer == 3 {
			samples = 384
		} else if layer == 1 && ver != 3 {
			samples = 576
		}
		frame := samples*kbps*1000/8/rate + int(f[2]>>1&1)
		if layer == 3 {
			frame = (12*kbps*1000/rate + int(f[2]>>1&1)) * 4
		}
		if frame+4 > len(f) || f[frame] != 0xff || f[frame+1]&0xfe != f[1]&0xfe {
			continue
		}
		m := MediaInfo{Format: "mp3", Codec: [4]string{"", "mp3", "mp2", "mp1"}[layer], Channels: 2, SampleRate: rate, Bitrate: int64(kbps) * 1000}
		if f[3]>>6 == 3 {
			m.Channels = 1
		}
		n := r.size - off - int64(pos)
		m.Duration = float64(n) * 8 / float64(m.Bitrate)
		var frames uint32
		if layer == 1 {
			x := 4 + 17
			if ver == 3 && m.Channels == 2 {
				x = 4 + 32
			} else if ver != 3 && m.Channels == 1 {
				x = 4 + 9
			}
			if x+12 <= frame && (string(f[x:x+4]) == "Xing" || string(f[x:x+4]) == "Info") && be.Uint32(f[x+4:])&1 != 0 {
				frames = be.Uint32(f[x+8:])
			} else if frame >= 54 && string(f[36:40]) == "VBRI" {
				frames = be.Uint32(f[50:])
			}
		}
		if frames > 0 {
			m.Duration = float64(frames) * float64(samples) / float64(rate)
			m.Bitrate = int64(float64(n) * 8 / m.Duration)
		}
		return m
	}
	return MediaInfo{}
}

func (r *containerReader) ogg() MediaInfo {
	var h [48]byte
	if !r.read(0, h[:27]) || h[4] != 0 || h[26] == 0 {
		return MediaInfo{}
	}
	le := binary.LittleEndian
	serial := le.Uint32(h[14:])
	if !r.read(27+int64(h[26]), h[:19]) {
		return MediaInfo{}
	}
	m := MediaInfo{Format: "ogg"}
	var skip uint64
	switch {
	case string(h[:8]) == "OpusHead":
		m.Codec, m.SampleRate, m.Channels, skip = "opus", 48000, int(h[9]), uint64(le.Uint16(h[10:]))
	case string(h[:7]) == "\x01vorbis":
		m.Codec, m.SampleRate, m.Channels = "vorbis", int(le.Uint32(h[12:])), int(h[11])
	default:
		return MediaInfo{}
	}
	end := make([]byte, min(65536, r.size))
	if !r.read(r.size-int64(len(end)), end) {
		return MediaInfo{}
	}
	if i := bytes.LastIndex(end, []byte("OggS")); i >= 0 && i+27 <= len(end) && le.Uint32(end[i+14:]) == serial && end[i+5]&4 != 0 {
		samples := le.Uint64(end[i+6:])
		if samples > skip && samples != ^uint64(0) && m.SampleRate > 0 {
			m.Duration = float64(samples-skip) / float64(m.SampleRate)
		}
	}
	return m
}

// box is an ISO base media payload range (excludes the atom header).
type box struct{ start, end int64 }

func (r *containerReader) findBox(parent box, name string) box {
	var h [16]byte
	be := binary.BigEndian
	for at := parent.start; at+8 <= parent.end && r.read(at, h[:8]); {
		size, header := int64(be.Uint32(h[:])), int64(8)
		switch size {
		case 0:
			size = parent.end - at
		case 1:
			if !r.read(at+8, h[8:]) {
				return box{}
			}
			size, header = int64(be.Uint64(h[8:])), 16
		}
		if size < header || size > parent.end-at {
			return box{}
		}
		if string(h[4:8]) == name {
			return box{at + header, at + size}
		}
		at += size
	}
	return box{}
}

func (r *containerReader) mp4() MediaInfo {
	moov := r.findBox(box{0, r.size}, "moov")
	be := binary.BigEndian
	var h [44]byte
	for moov.start < moov.end {
		trak := r.findBox(moov, "trak")
		if trak.end == 0 {
			break
		}
		moov.start = trak.end
		mdia := r.findBox(trak, "mdia")
		hdlr := r.findBox(mdia, "hdlr")
		if hdlr.end-hdlr.start < 12 || !r.read(hdlr.start, h[:12]) || string(h[8:12]) != "soun" {
			continue
		}
		mdhd := r.findBox(mdia, "mdhd")
		if mdhd.end-mdhd.start < 20 || !r.read(mdhd.start, h[:20]) {
			break
		}
		scale, length := be.Uint32(h[12:]), uint64(be.Uint32(h[16:]))
		if h[0] == 1 {
			if mdhd.end-mdhd.start < 32 || !r.read(mdhd.start, h[:32]) {
				break
			}
			scale, length = be.Uint32(h[20:]), be.Uint64(h[24:])
		}
		if scale == 0 || length == 0 {
			break
		}
		stsd := r.findBox(r.findBox(r.findBox(mdia, "minf"), "stbl"), "stsd")
		if stsd.end-stsd.start < 44 || !r.read(stsd.start, h[:]) || be.Uint32(h[4:]) == 0 {
			break
		}
		size := int64(be.Uint32(h[8:]))
		if size < 36 || size > stsd.end-stsd.start-8 || be.Uint16(h[24:]) != 0 {
			break
		}
		m := MediaInfo{Format: "m4a", Duration: float64(length) / float64(scale), Channels: int(be.Uint16(h[32:])), SampleRate: int(be.Uint32(h[40:]) >> 16)}
		ext := box{stsd.start + 44, stsd.start + 8 + size}
		switch string(h[12:16]) {
		case "alac":
			m.Codec = "alac"
			cfg := r.findBox(ext, "alac")
			if cfg.end-cfg.start < 28 || !r.read(cfg.start, h[:28]) {
				return MediaInfo{}
			}
			m.Bits, m.Channels, m.SampleRate = int(h[9]), int(h[13]), int(be.Uint32(h[24:]))
		case "mp4a":
			m.Codec = "aac"
			// The sample entry often says stereo even for mono or 5.1.
			// Use the AudioSpecificConfig when present, otherwise defer to ffprobe.
			cfg := r.findBox(ext, "esds")
			if cfg.end-cfg.start < 8 || cfg.end-cfg.start > 4096 {
				return MediaInfo{}
			}
			b := make([]byte, cfg.end-cfg.start)
			if !r.read(cfg.start, b) {
				return MediaInfo{}
			}
			for i := 4; i+4 <= len(b); i++ {
				if b[i] != 5 {
					continue
				}
				j := i + 1
				for j < len(b) && j < i+5 && b[j]&128 != 0 {
					j++
				}
				if j+3 > len(b) || b[j] < 2 || int(b[j]) > len(b)-j-1 {
					continue
				}
				asc := be.Uint16(b[j+1:])
				rate := [16]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}[asc>>7&15]
				ch := [16]int{0, 1, 2, 3, 4, 5, 6, 8}[asc>>3&15]
				if asc>>11 != 2 || ch == 0 || rate == 0 {
					return MediaInfo{}
				}
				m.Channels, m.SampleRate, m.Profile = ch, rate, "LC"
				return m
			}
			return MediaInfo{}
		case "Opus":
			m.Codec, m.SampleRate = "opus", 48000
		default:
			return MediaInfo{}
		}
		return m
	}
	return MediaInfo{}
}
