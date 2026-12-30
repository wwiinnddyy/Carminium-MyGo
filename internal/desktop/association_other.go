//go:build !windows && !linux

package desktop

import "runtime"

func readAssociations(status *AssociationStatus) error {
	status.HintKey = "settings.fileAssoc.hint.unsupported"
	if runtime.GOOS == "darwin" {
		// Launch Services reads the bundle's document types. The user chooses
		// the handler through Finder or System Settings.
		status.HintKey = "settings.fileAssoc.hint.mac"
		status.SettingsURL = "x-apple.systempreferences:com.apple.Desktop-Settings.extension"
	}
	return nil
}

func registerAssociations(name, exe string) error { return ErrUnsupported }
