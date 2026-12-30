package desktop

import "testing"

func TestAssociationDefaultsRespectPrecedence(t *testing.T) {
	defaults := map[string]string{}
	mergeAssociationDefaults(defaults, "[Added Associations]\naudio/aac=carminium.desktop;\n[Default Applications]\r\naudio/flac = other.desktop;carminium.desktop;\r\n")
	mergeAssociationDefaults(defaults, "[Default Applications]\naudio/flac=carminium.desktop;\naudio/x-wav=; carminium.desktop;\n[Removed Associations]\naudio/mp4=carminium.desktop;\n")
	if len(defaults) != 2 || defaults["audio/flac"] != "other.desktop" || defaults["audio/x-wav"] != associationDesktopFile {
		t.Fatalf("wrong selected handlers: %v", defaults)
	}
}

func TestAssociationExecEscapesDesktopFieldCodes(t *testing.T) {
	got := associationExecLine(`/opt/100% "$HOME"/My Player`)
	if got != `Exec="/opt/100%% \\"\\$HOME\\"/My Player" %F` {
		t.Fatalf("unsafe desktop Exec: %q", got)
	}
}
