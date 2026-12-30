package desktop

import "testing"

func TestAssociationCommandQuotesBothPaths(t *testing.T) {
	got := associationCommand(`C:\音乐 & Audio\My Player.exe`)
	if got != `"C:\音乐 & Audio\My Player.exe" "%1"` {
		t.Fatalf("unsafe shell command: %s", got)
	}
}
