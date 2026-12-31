package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupRepo(t *testing.T, versionJSON string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"version.json": versionJSON,
		"mygo.json":    "{\n  \"name\": \"App\",\n  \"version\": \"0.0.0.1\",\n  \"updates\": {\"github\": \"me/app\"}\n}\n",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSyncThenCheck(t *testing.T) {
	root := setupRepo(t, `{"version":"1.3.400.0","build":"560.134000","codename":"五月猫"}`)
	if err := run(root, false); err != nil {
		t.Fatal(err)
	}
	if err := run(root, true); err != nil {
		t.Fatalf("check after sync: %v", err)
	}
	mygo, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mygo), `"version": "1.3.400.0"`) || !strings.Contains(string(mygo), `"github": "me/app"`) {
		t.Fatalf("mygo.json was not updated cleanly:\n%s", mygo)
	}
	gen, err := os.ReadFile(filepath.Join(root, "internal", "app", "version_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Version     = "1.3.400.0"`, `buildNumber = "560.134000"`, `codename    = "五月猫"`} {
		if !strings.Contains(string(gen), want) {
			t.Fatalf("version_gen.go missing %q:\n%s", want, gen)
		}
	}
}

func TestCheckRejectsDrift(t *testing.T) {
	root := setupRepo(t, `{"version":"1.3.400.0","build":"560.134000","codename":"五月猫"}`)
	if err := run(root, false); err != nil {
		t.Fatal(err)
	}
	// mygo.json diverges.
	mygoPath := filepath.Join(root, "mygo.json")
	mygo, _ := os.ReadFile(mygoPath)
	if err := os.WriteFile(mygoPath, []byte(strings.Replace(string(mygo), "1.3.400.0", "1.3.367.2", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(root, true); err == nil || !strings.Contains(err.Error(), "mygo.json version") {
		t.Fatalf("expected mygo.json drift error, got %v", err)
	}
	// version_gen.go diverges.
	if err := run(root, false); err != nil {
		t.Fatal(err)
	}
	genPath := filepath.Join(root, "internal", "app", "version_gen.go")
	gen, _ := os.ReadFile(genPath)
	if err := os.WriteFile(genPath, []byte(strings.Replace(string(gen), "560.134000", "1.0.0", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(root, true); err == nil || !strings.Contains(err.Error(), "version_gen.go is out of date") {
		t.Fatalf("expected version_gen.go drift error, got %v", err)
	}
}

func TestRejectsBadVersion(t *testing.T) {
	for _, bad := range []string{"", "1.3", "v1.3.400.0", "1.3.400.x"} {
		root := setupRepo(t, `{"version":"`+bad+`","build":"560.134000","codename":"五月猫"}`)
		if err := run(root, false); err == nil {
			t.Fatalf("version %q should be rejected", bad)
		}
	}
}
