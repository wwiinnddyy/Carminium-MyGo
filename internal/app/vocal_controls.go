package app

import (
	"math"

	s "github.com/egoist/mygo/style"
)

func (a *App) vocalRows(pal visualPalette) []func(s.Attr) {
	off := !a.vocalControl.Get()
	apply := func() { a.pushDSPConfig(); a.saveSettings() }
	warning := ""
	if a.vocalQuality.Get() == "quality" {
		warning = a.T("np.vocalQuality.warning")
	}
	return []func(s.Attr){
		settingsToggleRow(a.T("np.vocalControl"), "", a.vocalControl, pal, func(enabled bool) {
			a.settings.VocalControl = enabled
			apply()
		}),
		settingsSliderRowDisabled(a.T("np.vocalVolume"), "", a.vocalVolume, 0, 200, 1, "%", off, pal, func(v float64) {
			a.settings.VocalVolume = int(math.Round(v))
			apply()
		}),
		settingsSliderRowDisabled(a.T("np.instrumentalVolume"), "", a.instrumentalVolume, 0, 200, 1, "%", off, pal, func(v float64) {
			a.settings.VocalInstrumentalVolume = int(math.Round(v))
			apply()
		}),
		settingsSelectRowDisabled(a.T("np.vocalQuality"), warning, a.vocalQuality.Get, []selectOption{
			{"performance", a.T("np.vocalQuality.performance")},
			{"balanced", a.T("np.vocalQuality.balanced")},
			{"quality", a.T("np.vocalQuality.quality")},
		}, off, pal, func(v string) {
			a.settings.VocalQualityMode = v
			a.vocalQuality.Set(v)
			apply()
		}),
	}
}
