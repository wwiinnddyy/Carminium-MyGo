package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCorruptSettingsBackupAndFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{corrupt json`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("corrupt settings returned hard error instead of fallback: %v", err)
	}
	if got.Volume != Defaults().Volume || got.Theme != Defaults().Theme {
		t.Fatalf("expected defaults after corrupt file, got %+v", got)
	}
	if b, err := os.ReadFile(path + ".bak"); err != nil || string(b) != `{corrupt json` {
		t.Fatalf("corrupt settings backup missing or wrong: %q err=%v", string(b), err)
	}
}
