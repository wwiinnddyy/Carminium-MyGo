package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/i18n"
)

// Rows in the same section share a destination, but match independently.
// Keys without a prefix refer to settings.<key>.label and .sub.
var searchGroups = []struct{ section, group, rows string }{
	{"general", "language", "language appDisplayName"},
	{"general", "fileAssociation", "fileAssoc"},
	{"general", "library", "libraryAutoRefresh artistSeparators albumSmartGrouping titleTranslation"},
	{"appearance", "theme", "theme colorScheme colorSpec monetSource acrylic titlebarIconStyle"},
	{"appearance", "motion", "reduceMotion"}, {"appearance", "sidebar", "sidebarPlaylists"},
	{"appearance", "nowPlaying", "circularCover npInfoPosition npFullscreenLayout waveProgress miniLyrics showQuality npBackgroundMode nomandBgEffect dynamicCover videoBackground npDefaultView npSecondary"},
	{"font", "fontCustom", "customFont"}, {"font", "fontUi", "uiFont uiJpFont"}, {"font", "fontLyrics", "lyricsFont lyricsJpFont lyricsJpDistinct"},
	{"playback", "playbackBehavior", "shuffle resumePlayback automix radicalTransitions"},
	{"playback", "audioOutput", "wasapiExclusive outputDevice"},
	{"playback", "soundEffects", "eq dynamicBass compressor volumeNormalization volumeNormalizationTarget hearingProtection vocalEnhance guitarFriendly vbe vbeAmount np.vocalControl np.vocalVolume np.instrumentalVolume np.vocalQuality cm.pitchFollowSpeed"},
	{"playback", "spatialAudio", "spatialAudio spatialIntensity spatialExternalization spatialWidth spatialDepth spatialRoom spatialReflections spatialTail"},
	{"lyrics", "lyricsLayout", "lyricsBlur lyricsCenter np.toggleFurigana lyricsFontSize"},
	{"lyrics", "desktopLyrics", "desktopLyrics desktopLyrics.fontSize desktopLyrics.width desktopLyrics.align desktopLyrics.opacity desktopLyrics.doubleLine desktopLyrics.showTranslation desktopLyrics.wordByWord desktopLyrics.locked"},
	{"lyrics", "lyricsCredit", "lyricsCreditFilters"},
	{"shortcuts", "shortcuts", "shortcut.globalEnable.label shortcut.play_pause shortcut.prev_track shortcut.next_track shortcut.volume_up shortcut.volume_down shortcut.toggle_like shortcut.toggle_mute shortcut.seek_back_5 shortcut.seek_fwd_5 shortcut.toggle_shuffle shortcut.cycle_repeat"},
	{"shortcuts", "gamepad", "gamepadLayout"},
	{"services", "systemIntegration", "backgroundTray smtcLyrics thumbar trackNotify"},
	{"services", "taskbarLyrics", "taskbarLyrics taskbarLyrics.position taskbarLyrics.autoMaxWidth taskbarLyrics.autoAdjust taskbarLyrics.maxWidth taskbarLyrics.leftMargin taskbarLyrics.rightMargin taskbarLyrics.colorMode taskbarLyrics.showBackground taskbarLyrics.fontSize taskbarLyrics.fontWeight taskbarLyrics.showCover taskbarLyrics.wordByWord taskbarLyrics.doubleLine taskbarLyrics.showTranslation"},
	{"services", "discordRpc", "discordRpc discordRpc.getId discordRpc.clientId discordRpc.status discordRpc.showPaused discordRpc.briefFormat"},
	{"services", "externalApps", "tagEditorPath"},
	{"system", "cache", "cacheDir streamCache.enabled streamCache.limit streamCache.usage"},
	{"other", "setup", "onboarding"},
	{"update", "", "update.check update.features.entry update.release.title update.settings.autoCheck.label update.settings.notify.label"},
	{"about", "", "settings.section.about about.diagnostic"},
}

var searchOptions = map[string]string{
	"nomandBgEffect":   "dithering halftoneDots flutedGlass lensDistortion paperTexture",
	"npBackgroundMode": "cover material nomand solid", "npFullscreenLayout": "compact fill", "sidebarPlaylists": "inline menu",
	"npSecondary":     "shuffle repeat like audioMode cast seekBack5 seekFwd5 seekBack30 seekFwd30 audioSettings mute floating fullscreen",
	"np.vocalQuality": "performance balanced quality", "theme": "light dark system", "monetSource": "albumCover systemWallpaper",
	"colorScheme":   "tonalSpot fidelity monochrome neutral vibrant expressive content rainbow fruitSalad",
	"npDefaultView": "side fullscreen", "titlebarIconStyle": "segoe material", "npInfoPosition": "aboveCover belowCover",
}

type settingResult struct {
	section, path, title, sub, key string
	score                          int
}

func searchSettings(lang, query string) []settingResult {
	tokens := strings.Fields(strings.ToLower(query))
	if len(tokens) == 0 {
		return nil
	}
	translate := func(key string) string {
		if value := i18n.T(lang, key); value != key {
			return value
		}
		return ""
	}
	var results []settingResult
	for _, group := range searchGroups {
		path := translate("settings.section." + group.section)
		if group.group != "" {
			path += " › " + translate("settings.group."+group.group)
		}
		for _, name := range strings.Fields(group.rows) {
			key := name
			if !strings.HasPrefix(name, "shortcut.") && !strings.HasPrefix(name, "np.") && !strings.HasPrefix(name, "cm.") && !strings.HasPrefix(name, "update.") && !strings.HasPrefix(name, "about.") && !strings.HasPrefix(name, "settings.") {
				key = "settings." + name + ".label"
			}
			title := translate(key)
			if title == "" {
				continue
			}
			base := strings.TrimSuffix(key, ".label")
			sub := translate(base + ".sub")
			text := path + " " + sub + " " + name
			for _, opt := range strings.Fields(searchOptions[name]) {
				text += " " + translate(base+"."+opt)
			}
			label, text := strings.ToLower(title), strings.ToLower(text)
			score := 0
			matched := true
			for _, tok := range tokens {
				switch {
				case label == tok:
					score += 4
				case strings.Contains(label, tok):
					score += 2
				case !strings.Contains(text, tok):
					matched = false
				}
			}
			if matched {
				results = append(results, settingResult{group.section, path, title, sub, key, score})
			}
		}
	}
	slices.SortStableFunc(results, func(x, y settingResult) int { return cmp.Compare(y.score, x.score) })
	return results
}

// A view-local token lets standard row labels reveal a search hit, including
// rows mounted after the result list has been replaced by the selected section.
var settingHighlight = ui.NewThemeKey[string]()

func (a *App) selectSettingsSection(section, key string) {
	a.settingsTarget.Set(key)
	a.settingsSection.Set(section)
	a.settingsQuery.Set("")
	if section != "update" {
		return
	}
	tab := "content"
	if strings.HasPrefix(key, "update.settings.") {
		tab = "settings"
	}
	a.updates.tab.Set(tab)
	if a.win == nil {
		return
	}
	if time.Since(a.updates.latest.Peek().at) > 10*time.Minute {
		a.checkUpdates(false)
	}
	if time.Since(a.updates.notes.Peek().at) > 10*time.Minute {
		a.loadReleases(true, false)
	}
}

func (a *App) settingsSearchBar(pal visualPalette) {
	q := a.settingsQuery
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Radius(24), s.Padding(0, 12), s.Align(s.Center), s.Gap(8), s.Background(pal.SurfaceContainer)).Children(func() {
		ui.Icon(iconSearch).Style(s.Size(18), s.TextColor(pal.OnSurfaceVariant))
		field := ui.TextInputBase(q).Placeholder(a.T("settings.search.placeholder")).OnSubmit(func() {
			if hits := searchSettings(a.lang.Peek(), q.Peek()); len(hits) > 0 {
				a.selectSettingsSection(hits[0].section, hits[0].key)
			}
		})
		field.Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0), s.FontSize(14), s.TextColor(pal.OnSurface), s.Background(s.Transparent))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
		clearLabel := a.T("settings.search.clear")
		ui.Show(func() bool { return q.Get() != "" }, func() {
			m3IconButtonStyled(iconClose, 16, 26, clearLabel, s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() { q.Set(""); field.Focus() })
		})
	})
}

func (a *App) settingsSearchResults(pal visualPalette) {
	query, lang := a.settingsQuery.Get(), a.lang.Get()
	hits := searchSettings(lang, query)
	if len(hits) == 0 {
		m3EmptyState(iconSearch, i18n.Tf(lang, "settings.search.empty", map[string]string{"query": query}), a.T("settings.search.emptyHint"), nil)
		return
	}
	settingsGroupHeader(i18n.Tf(lang, "settings.search.results", map[string]string{"count": strconv.Itoa(len(hits))}), true, pal)
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		for i, hit := range hits {
			row := ui.ButtonBase().Label(hit.title).OnClick(func() { a.selectSettingsSection(hit.section, hit.key) }).Style(s.Width(s.Fill), s.MinHeight(64), s.Padding(12, 16), s.Gap(12), segRadius(i, len(hits)), s.Align(s.Center), s.Background(pal.SurfaceContainerLow), s.Hover(s.Background(pal.SurfaceContainer)), s.Cursor(s.CursorPointer))
			row.Children(func() {
				settingsRowLabel(hit.title, hit.sub, pal)
				ui.Text(hit.path).Style(s.FontSize(12), s.TextColor(pal.Primary), s.NoShrink(true))
				ui.Icon(iconChevron).Style(s.Size(18), s.TextColor(pal.OnSurfaceVariant))
			})
		}
	})
}
