package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeLegacyDSPAndShortcutOverrides(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(`{"vbe_cutoff":120,"vbe_amount":30,"volume":70,"automix_album_gapless":false,"future_option":true,"shortcuts":{"play_pause":"Space","volume_up":"Alt+U","toggle_like":""}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 70 || got.VBEAmount != 100 || got.Shortcuts["volume_up"] != "Alt+U" || got.ShortcutsGlobalEnabled {
		t.Fatalf("migration changed unrelated settings or bindings: %+v", got)
	}
	if key, ok := got.Shortcuts["toggle_like"]; !ok || key != "" {
		t.Fatal("explicitly unbound action was lost")
	}
	if _, ok := got.Shortcuts["play_pause"]; ok {
		t.Fatal("legacy default should inherit the current key")
	}
	raw, err := os.ReadFile(p)
	var values map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &values) != nil || values["vbe_cutoff"] != nil || values["automix_album_gapless"] != nil || string(values["future_option"]) != "true" {
		t.Fatalf("bad migrated settings: %s, %v", raw, err)
	}
	got.VBEAmount = 0
	got.Shortcuts["play_pause"] = "Space"
	got.ShortcutsGlobal["next_track"] = "Ctrl+Alt+N"
	if err := Save(p, got); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(p)
	if err != nil || reloaded.VBEAmount != 0 || reloaded.Shortcuts["play_pause"] != "Space" || reloaded.ShortcutsGlobal["next_track"] != "Ctrl+Alt+N" {
		t.Fatalf("migration ran twice or discarded user overrides: %+v, %v", reloaded, err)
	}
}
