package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeShellRendersAndNavigates(t *testing.T) {
	a := New(t.TempDir())
	tt := ui.NewTester(a.view, 1152, 864)
	defer tt.Close()

	// Verify exact 9-item navigation rail matching Project Carminium v1.3
	for _, label := range []string{"发现", "漫游", "音乐", "专辑", "艺术家", "媒体库", "历史", "喜爱", "歌单"} {
		if !tt.HasExactText(label) {
			t.Fatalf("native shell missing nav rail item %q", label)
		}
	}
	if err := tt.Click("音乐"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("没有匹配的音乐") {
		t.Fatal("music route did not render empty state")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("owned signal writes: %v", got)
	}
}
