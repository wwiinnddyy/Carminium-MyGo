package player

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalProbeWithoutFFprobe(t *testing.T) {
	dir := t.TempDir()
	cfg := DecoderConfig{FFprobe: filepath.Join(dir, "absent")}
	flac := make([]byte, 42)
	copy(flac, "fLaC")
	flac[4] = 128
	flac[7] = 34
	binary.BigEndian.PutUint64(flac[18:], uint64(96000)<<44|uint64(5)<<41|uint64(23)<<36|192000)
	wav := make([]byte, 12+10+24+8+16000)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEJUNK")
	wav[16] = 1
	copy(wav[22:], "fmt ")
	wav[26] = 16
	wav[30] = 1
	wav[32] = 1
	binary.LittleEndian.PutUint32(wav[34:], 8000)
	binary.LittleEndian.PutUint32(wav[38:], 16000)
	wav[42] = 2
	wav[44] = 16
	copy(wav[46:], "data")
	binary.LittleEndian.PutUint32(wav[50:], 16000)
	for _, tc := range []struct {
		data         []byte
		codec        string
		sr, ch, bits int
		duration     float64
		rate         int64
	}{{flac, "flac", 96000, 6, 24, 2, 168}, {wav, "pcm_s16le", 8000, 1, 16, 1, 128000}} {
		path := filepath.Join(dir, tc.codec)
		if err := os.WriteFile(path, tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		info, err := Probe(context.Background(), cfg, path)
		if err != nil || info.Codec != tc.codec || info.SampleRate != tc.sr || info.Channels != tc.ch || info.BitDepth != tc.bits || info.Duration != tc.duration || info.Bitrate != tc.rate {
			t.Fatalf("probe %s: %+v %v", tc.codec, info, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err = Probe(ctx, cfg, path); !errors.Is(err, context.Canceled) {
			t.Fatalf("probe ignored cancellation: %v", err)
		}
	}
	// The same fmt chunk with an oversized data chunk cannot certify duration.
	if err := os.WriteFile(filepath.Join(dir, "truncated"), wav[:128], 0600); err != nil {
		t.Fatal(err)
	}
	if got := probeContainer(context.Background(), filepath.Join(dir, "truncated")); got.Codec != "" {
		t.Fatalf("truncated WAV treated as complete: %+v", got)
	}
}

func TestProbePrefersAudioStreamAndRawSampleDepth(t *testing.T) {
	m, err := parseProbe([]byte(`{"format":{"bit_rate":"8000000","duration":"N/A","tags":{"TITLE":"Tune"}},"streams":[{"codec_name":"eac3","bits_per_sample":32,"bits_per_raw_sample":"24","channels":8,"sample_rate":"48000","duration":"1.5","bit_rate":"640000","tags":{"comment":"Dolby JOC"}}]}`))
	if err != nil || m.Bitrate != 640000 || m.Bits != 24 || m.Duration != 1.5 || m.Tags["title"] != "Tune" || !strings.Contains(m.Profile, "Atmos") {
		t.Fatalf("+%v: %v", m, err)
	}
}
