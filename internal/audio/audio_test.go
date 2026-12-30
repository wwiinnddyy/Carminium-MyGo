//go:build !android && !ios

package audio

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ffi"
)

func TestMissingNativeLibraryNamesLibrary(t *testing.T) {
	lib := ffiNewForTest("carminium_audio_missing_for_test")
	var f struct{ Start func() int32 }
	if err := lib.Bind(&f); err == nil || !containsString(err.Error(), "carminium_audio_missing_for_test") {
		t.Fatalf("Bind error = %v, want library name", err)
	}
}

func TestNativeDSPIndependentFiniteProcessing(t *testing.T) {
	path := os.Getenv("MYGO_NATIVE_CARMINIUM_AUDIO")
	if path == "" {
		path = filepath.Join("..", "..", ".mygo", "native", "windows-amd64", "carminium_audio.dll")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("native library unavailable: %v", err)
	}
	t.Setenv("MYGO_NATIVE_CARMINIUM_AUDIO", path)
	// The package-level binding is intentionally exercised through the same
	// FFI path the app uses; no output device is opened.
	first, err := NewDSP(48000, 2, "stereo")
	if err != nil {
		t.Fatalf("NewDSP first: %v", err)
	}
	second, err := NewDSP(48000, 2, "stereo")
	if err != nil {
		_ = first.Close()
		t.Fatalf("NewDSP second: %v", err)
	}
	defer first.Close()
	defer second.Close()
	if err := first.SetConfig(`{"eq_enabled":true,"eq_bands":[3,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]}`); err != nil {
		t.Fatal(err)
	}
	pcm := make([]byte, 2*4*64)
	for i := range len(pcm) / 4 {
		binary.LittleEndian.PutUint32(pcm[i*4:], math.Float32bits(float32(i%7)/7))
	}
	before := append([]byte(nil), pcm...)
	if err := first.Process(pcm, 64); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(pcm); i += 4 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(pcm[i:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("non-finite output at sample %d", i/4)
		}
	}
	if err := second.Process(before, 64); err != nil {
		t.Fatal(err)
	}
	if err := first.Reset(); err != nil {
		t.Fatal(err)
	}
}

func ffiNewForTest(name string) *ffi.Library { return ffi.New(name, nil) }
func containsString(s, sub string) bool      { return strings.Contains(s, sub) }
