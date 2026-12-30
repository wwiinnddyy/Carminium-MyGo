package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSavePreservesUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	input := `{"volume":37,"future_flag":{"enabled":true},"future_list":[1,"x"]}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 37 {
		t.Fatalf("volume = %d, want 37", got.Volume)
	}
	got.Theme = "dark"
	if err := Save(path, got); err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	var flag map[string]any
	var list []any
	if err := json.Unmarshal(out["future_flag"], &flag); err != nil || flag["enabled"] != true {
		t.Fatalf("unknown object was not preserved: %s", data)
	}
	if err := json.Unmarshal(out["future_list"], &list); err != nil || len(list) != 2 || list[1] != "x" {
		t.Fatalf("unknown list was not preserved: %s", data)
	}
	if string(out["theme"]) != `"dark"` {
		t.Fatalf("known setting was not saved: %s", data)
	}
}

func TestLoadNormalizesLegacySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"gapless":true,"automix_v2":true,"automix_wsola":false,"spatial_intensity":100,"spatial_width":50,"future":42}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults := Defaults()
	if !got.AutoMix || got.SpatialIntensity != defaults.SpatialIntensity || got.SpatialWidth != defaults.SpatialWidth || got.SpatialTuningV2 != 1 {
		t.Fatalf("legacy migration did not apply: %+v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, legacy := range []string{"gapless", "automix_v2", "automix_wsola"} {
		if strings.Contains(text, `"`+legacy+`"`) {
			t.Fatalf("legacy key %q survived migration: %s", legacy, text)
		}
	}
	if !strings.Contains(text, `"future": 42`) {
		t.Fatalf("unknown key did not survive migration: %s", text)
	}
}
