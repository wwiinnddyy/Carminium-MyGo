package desktop

import (
	"os"
	"runtime"
)

// OpenableExtensions covers temporary playback (including recordings), not
// library indexing. Only common music types are offered as OS defaults.
var OpenableExtensions = []string{
	".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac", ".opus", ".wma",
	".oga", ".weba", ".webm", ".amr", ".awb", ".aif", ".aiff", ".m4b", ".m4r",
	".mka", ".caf", ".mp2", ".ac3", ".eac3", ".au", ".snd",
	".alac", ".ape", ".wv", ".dsf", ".dff",
}

var associationTypes = [...]struct{ ext, label, mime string }{
	{".mp3", "MP3", "audio/mpeg"},
	{".flac", "FLAC", "audio/flac"},
	{".wav", "WAV", "audio/x-wav"},
	{".m4a", "M4A", "audio/mp4"},
	{".aac", "AAC", "audio/aac"},
	{".ogg", "OGG", "audio/ogg"},
	{".opus", "Opus", "audio/opus"},
	{".wma", "WMA", "audio/x-ms-wma"},
	{".amr", "AMR", "audio/amr"},
	{".webm", "WebM", "audio/webm"},
	{".aiff", "AIFF", "audio/aiff"},
	{".aif", "AIF", "audio/aiff"},
	{".m4b", "M4B", "audio/mp4"},
	{".m4r", "M4R", "audio/mp4"},
	{".mka", "MKA", "audio/x-matroska"},
	{".caf", "CAF", "audio/x-caf"},
}

type AssociationExtension struct {
	Label               string
	Registered, Default bool
}

type AssociationStatus struct {
	Extensions                       [len(associationTypes)]AssociationExtension
	DefaultCount                     int
	Registered, CanRegister          bool
	Executable, HintKey, SettingsURL string
}

func associationExecutable() (string, error) {
	if runtime.GOOS == "linux" {
		if image := os.Getenv("APPIMAGE"); image != "" {
			return image, nil
		}
	}
	return os.Executable()
}

func GetAssociationStatus() (AssociationStatus, error) {
	var status AssociationStatus
	for i, typ := range associationTypes {
		status.Extensions[i].Label = typ.label
	}
	exe, err := associationExecutable()
	if err != nil {
		return status, err
	}
	status.Executable = exe
	err = readAssociations(&status)
	for _, ext := range status.Extensions {
		if ext.Default {
			status.DefaultCount++
		}
	}
	return status, err
}

// RegisterAssociations is only invoked in response to a user action.
func RegisterAssociations(name string) error {
	exe, err := associationExecutable()
	if err != nil {
		return err
	}
	return registerAssociations(name, exe)
}
