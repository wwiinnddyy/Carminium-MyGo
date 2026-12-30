package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// UpdateMenuItem returns MyGo updater's native menu item. The updater plugin
// must be enabled by the application before this item is used.
func UpdateMenuItem() *mygo.MenuItem { return updater.MenuItem() }

// CheckForUpdates opens the updater window immediately. Errors are surfaced
// through the updater UI; this function is intentionally non-blocking.
func CheckForUpdates() { updater.CheckForUpdates() }

// OnUpdateChange subscribes to updater state changes.
func OnUpdateChange(fn func()) func() { return updater.OnChange(fn) }

// UpdateState is a snapshot useful to settings/diagnostics views.
type UpdateState struct {
	AvailableVersion                    string
	LastCheck                           string
	AutomaticChecks, AutomaticDownloads bool
}

func UpdateStatus() UpdateState {
	lastCheck := ""
	if t := updater.LastCheck(); !t.IsZero() {
		lastCheck = t.Format("2006-01-02T15:04:05Z07:00")
	}
	return UpdateState{
		AvailableVersion:   updater.AvailableVersion(),
		LastCheck:          lastCheck,
		AutomaticChecks:    updater.AutomaticChecks(),
		AutomaticDownloads: updater.AutomaticDownloads(),
	}
}
