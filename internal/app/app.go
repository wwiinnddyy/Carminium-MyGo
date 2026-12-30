package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/audio"
	"carminium-mygo/internal/cache"
	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/library"
	lyricspkg "carminium-mygo/internal/lyrics"
	"carminium-mygo/internal/player"
	"carminium-mygo/internal/settings"
)

// Route is the native shell's top-level page.
type Route string

const (
	RouteYourMix    Route = "your_mix"
	RouteRoam       Route = "roam"
	RouteMusic      Route = "music"
	RouteAlbums     Route = "albums"
	RouteArtists    Route = "artists"
	RouteFolders    Route = "folders"
	RouteHistory    Route = "history"
	RouteLiked      Route = "liked"
	RoutePlaylists  Route = "playlists"
	RouteSearch     Route = "search"
	RouteYearly     Route = "yearly_report"
	RouteNowPlaying Route = "now_playing"
	RouteSettings   Route = "settings"
	RouteAbout      Route = "about"
)

// Track is the UI-facing projection of a library track.
type Track struct {
	ID          string
	Path        string
	Title       string
	Artist      string
	Album       string
	AlbumArtist string
	DiscNum     int
	Genre       string
	Year        int
	TrackNum    int
	Bitrate     int
	SampleRate  int
	BitDepth    int
	Channels    int
	Codec       string
	Profile     string
	Format      string
	DurationMS  int64
	HasCover    bool
	Lyrics      string
	AliasTitle  string
	Liked       bool
	Source      string
	ServerID    string
	SubsonicID  string
	CoverID     string
	Suffix      string
	WebDAVPath  string
}

// App owns all native UI state. Background services call post, never write
// signals directly from their goroutines.
type App struct {
	mu      sync.Mutex
	dataDir string
	win     *mygo.Window
	uiCtx   *ui.Context
	closed  sync.Once

	settingsPath   string
	settings       settings.Settings
	lib            *library.DB
	pl             *player.Player
	backend        *nativeBackend
	cast           *castController
	mediaSessions  mediaSessions
	lyricSearch    lyricSearchState
	lyricCache     parsedLyricCache
	playback       playbackUIState
	positionPosted atomic.Bool
	trackIndex     map[string]int
	updates        updateState
	pendingFiles   []string
	cancelFiles    context.CancelFunc
	externalTracks *ui.Signal[map[string]Track]
	nowPlaying     *desktop.NowPlaying
	tray           *desktop.Tray
	shortcuts      *desktop.ShortcutManager
	cacheStore     *cache.Store
	streamCache    *player.StreamCache
	artwork        *artworkState

	// Navigation & layout signals
	route              *ui.Signal[Route]
	navStack           []Route
	canGoBack          *ui.Signal[bool]
	mobileTab          *ui.Signal[int]
	mobileMoreOpen     *ui.Signal[bool]
	mobileSettingsList *ui.Signal[bool]
	query              *ui.Signal[string]
	status             *ui.Signal[string]
	busy               *ui.Signal[bool]
	navWide            *ui.Signal[bool]
	npPaneOpen         *ui.Signal[bool]
	npFullscreen       *ui.Signal[bool]
	npMode             *ui.Signal[string] // "solo" | "duo" | "lyrics"
	npTab              *ui.Signal[string] // "info" | "queue" | "lyrics"
	npLogoEgg          *ui.Signal[bool]
	npTheater          *ui.Signal[bool]
	roamActive         *ui.Signal[bool]
	titleMenuOpen      *ui.Signal[bool]
	playlistsMenuOp    *ui.Signal[bool]
	navPlaylistsMode   *ui.Signal[string]
	sidebarPlaylists   *ui.Signal[[]library.Playlist]
	lyricsSourceOpen   *ui.Signal[bool]
	lyricsSettingsOp   *ui.Signal[bool]

	// Detail navigation state
	detailAlbumKey   *ui.Signal[string]
	detailArtistName *ui.Signal[string]
	detailArtistTab  *ui.Signal[string] // "songs" | "albums" | "bio"
	detailPlaylist   *ui.Signal[string]
	homeSearch       *ui.Signal[string]
	musicLetter      *ui.Signal[string]
	newPlaylistName  *ui.Signal[string]
	playlistQuery    *ui.Signal[string]
	artistMoreOpen   *ui.Signal[bool]
	musicSort        *ui.Signal[string] // "az" | "za" | "artist" | "album" | "year"
	albumsSort       *ui.Signal[string]
	artistsSort      *ui.Signal[string]
	musicQuery       *ui.Signal[string]
	albumsQuery      *ui.Signal[string]
	artistsQuery     *ui.Signal[string]
	foldersQuery     *ui.Signal[string]
	historyQuery     *ui.Signal[string]
	likedQuery       *ui.Signal[string]
	likedTab         *ui.Signal[string] // "tracks" | "albums" | "artists"
	searchScope      *ui.Signal[string] // "all" | "tracks" | "albums" | "artists" | "playlists"
	settingsSection  *ui.Signal[string]
	settingsQuery    *ui.Signal[string]
	settingsTarget   *ui.Signal[string]
	addLibTab        *ui.Signal[string] // "local" | "subsonic" | "webdav" | "smb"

	// Appearance & Monet theme signals
	themeMode          *ui.Signal[string]
	acrylicOn          *ui.Signal[bool]
	titlebarIconStyle  *ui.Signal[string]
	colorScheme        *ui.Signal[string]
	colorSpec          *ui.Signal[string]
	monetSource        *ui.Signal[string]
	waveProgress       *ui.Signal[bool]
	circularCover      *ui.Signal[bool]
	miniLyrics         *ui.Signal[bool]
	showQuality        *ui.Signal[bool]
	qualityRev         *ui.Signal[int]
	npBgMode           *ui.Signal[string]
	npLayout           *ui.Signal[string]
	nomandEffect       *ui.Signal[string]
	reduceMotion       *ui.Signal[bool]
	dynamicCover       *ui.Signal[bool]
	lyricsShowFurigana *ui.Signal[bool]
	npInfoPos          *ui.Signal[string]
	npDefaultView      *ui.Signal[string]
	videoBg            *ui.Signal[bool]
	appDisplayName     *ui.Signal[string]
	customFont         *ui.Signal[bool]
	uiFontInput        *ui.Signal[string]
	uiJpFont           *ui.Signal[bool]
	lyricsFontInput    *ui.Signal[string]
	lyricsJPFontInput  *ui.Signal[string]
	lyricsJPDistinct   *ui.Signal[bool]
	lyricsCreditFilt   *ui.Signal[string]
	lyricsBlur         *ui.Signal[bool]
	lyricsCenter       *ui.Signal[bool]
	lyricsFontSize     *ui.Signal[float64]
	lyricsOffsetMS     *ui.Signal[int]
	lyricsShowTrans    *ui.Signal[bool]
	lyricsShowRomaji   *ui.Signal[bool]
	lyricsSource       *ui.Signal[string]
	desktopLyrics      *ui.Signal[bool]
	taskbarLyrics      *ui.Signal[bool]
	visualRev          *ui.Signal[int]
	palLight           *ui.Signal[visualPalette]
	palDark            *ui.Signal[visualPalette]

	// Extended settings & modal dialogs
	artistSep          *ui.Signal[string]
	audioDevice        *ui.Signal[string]
	gamepadLayout      *ui.Signal[string]
	npSecondaryActions *ui.Signal[[]string]
	npActionsEditorOp  *ui.Signal[bool]
	eqBandSigs         [16]*ui.Signal[float64]
	shortcutRecording  *ui.Signal[string]
	shortcutRev        *ui.Signal[int]
	debugUnlocked      *ui.Signal[bool]
	aboutLogoClicks    int
	aboutLogoClickAt   time.Time
	tbPosition         *ui.Signal[string]
	tbAutoMaxWidth     *ui.Signal[bool]
	tbAutoAdjust       *ui.Signal[bool]
	tbMaxWidth         *ui.Signal[float64]
	tbLeftMargin       *ui.Signal[float64]
	tbRightMargin      *ui.Signal[float64]
	tbColorMode        *ui.Signal[string]
	tbShowBg           *ui.Signal[bool]
	tbFontSize         *ui.Signal[float64]
	tbFontWeight       *ui.Signal[float64]
	tbShowCover        *ui.Signal[bool]
	tbWordByWord       *ui.Signal[bool]
	tbDoubleLine       *ui.Signal[bool]
	tbShowTrans        *ui.Signal[bool]
	discordClientID    *ui.Signal[string]
	discordBriefFmt    *ui.Signal[string]
	tagEditorPath      *ui.Signal[string]
	cacheDirInput      *ui.Signal[string]
	toastMsg           *ui.Signal[string]

	// Modal confirmation & info dialog state
	confirmOpen   *ui.Signal[bool]
	confirmTitle  *ui.Signal[string]
	confirmBody   *ui.Signal[string]
	confirmOKText *ui.Signal[string]
	confirmNoText *ui.Signal[string]
	confirmOnOK   func()
	infoOpen      *ui.Signal[bool]
	infoTitle     *ui.Signal[string]
	infoBody      *ui.Signal[string]
	infoMono      *ui.Signal[bool]
	promptOpen    *ui.Signal[bool]
	promptTitle   *ui.Signal[string]
	promptValue   *ui.Signal[string]
	promptHint    *ui.Signal[string]
	promptOnOK    func(string)

	// Onboarding wizard state (1:1 web/onboarding.js)
	onboardingActive   *ui.Signal[bool]
	onboardingStep     *ui.Signal[int]
	onboardingRestart  bool
	onboardingScanning *ui.Signal[bool]

	// Multi-source Media Library & Sync Overlay state (1:1 web/pages/folders.js)
	addLibOpen      *ui.Signal[bool]
	addLibMainTab   *ui.Signal[string] // "local" | "streaming"
	addLibStreamTab *ui.Signal[string] // "subsonic" | "webdav" | "smb"
	editRemoteOpen  *ui.Signal[bool]
	editRemoteKind  *ui.Signal[string]
	editRemoteID    *ui.Signal[int64]
	syncOverlayOpen *ui.Signal[bool]
	syncServerName  *ui.Signal[string]
	syncPhaseText   *ui.Signal[string]
	syncCurrentItem *ui.Signal[string]
	syncProgress    *ui.Signal[float64]
	syncDone        *ui.Signal[bool]
	syncError       *ui.Signal[string]
	remoteRev       *ui.Signal[int]

	// Online lyrics, Artwork Viewer, Exclusion Filter & Audio Devices
	lyricsSearchOpen   *ui.Signal[bool]
	lyricsSearchQuery  *ui.Signal[string]
	lyricsSearchBusy   *ui.Signal[bool]
	lyricsOnlineText   *ui.Signal[string]
	lyricsOnlineTrans  *ui.Signal[string]
	lyricsOnlineTID    string
	artViewerOpen      *ui.Signal[bool]
	artViewerTrackID   *ui.Signal[string]
	musicFilterOpen    *ui.Signal[bool]
	musicExclArtists   *ui.Signal[[]string]
	musicExclAlbums    *ui.Signal[[]string]
	audioDevices       *ui.Signal[[]audio.Device]
	cacheRev           *ui.Signal[int]
	lang               *ui.Signal[string]
	multiSelectOn      *ui.Signal[bool]
	multiSelected      *ui.Signal[[]string]
	artistEditOpen     *ui.Signal[bool]
	artistEditName     *ui.Signal[string]
	artistLinkOpen     *ui.Signal[bool]
	artistRev          *ui.Signal[int]
	roamDislikeRev     *ui.Signal[int]
	roamDislikeOpen    *ui.Signal[bool]
	roamDislikeTrack   Track
	vocalControl       *ui.Signal[bool]
	vocalVolume        *ui.Signal[float64]
	instrumentalVolume *ui.Signal[float64]
	vocalQuality       *ui.Signal[string]
	pitchFollowSpeed   *ui.Signal[bool]
	discordStatus      *ui.Signal[string]
	desktopLrcWin      *mygo.Window
	taskbarLrcWin      *mygo.Window
	floatingWin        *mygo.Window
	discordClient      *desktop.DiscordRPC
	gamepadStop        chan struct{}
	videoFrame         *ui.Signal[*ui.Bitmap]
	visuals            playbackVisuals

	// Playback & Library signals
	tracks          *ui.Signal[[]Track]
	selected        *ui.Signal[string]
	playing         *ui.Signal[bool]
	shuffle         *ui.Signal[bool]
	repeatMode      *ui.Signal[string] // "off" | "all" | "one"
	muted           *ui.Signal[bool]
	prevVolume      float64
	position        *ui.Signal[time.Duration]
	positionSeconds *ui.Signal[float64]
	durationSeconds *ui.Signal[float64]
	queueRev        *ui.Signal[int]
	volume          *ui.Signal[float64]
	liked           *ui.Signal[bool]
	history         *ui.Signal[[]Track]
	playlists       *ui.Signal[[]string]
	foldersRev      *ui.Signal[int]

	// DSP & System settings signals
	eqEnabled       *ui.Signal[bool]
	eqRev           *ui.Signal[int]
	dynamicBass     *ui.Signal[bool]
	compressor      *ui.Signal[bool]
	volumeNorm      *ui.Signal[bool]
	hearingProtect  *ui.Signal[bool]
	vocalEnhance    *ui.Signal[bool]
	guitarFriendly  *ui.Signal[bool]
	spatial         *ui.Signal[bool]
	spatialInt      *ui.Signal[float64]
	spatialExt      *ui.Signal[float64]
	spatialWidth    *ui.Signal[float64]
	spatialDepth    *ui.Signal[float64]
	spatialRoom     *ui.Signal[float64]
	spatialRefl     *ui.Signal[float64]
	spatialTail     *ui.Signal[float64]
	vbe             *ui.Signal[bool]
	vbeAmount       *ui.Signal[float64]
	autoMix         *ui.Signal[bool]
	radicalTrans    *ui.Signal[bool]
	wasapiExclusive *ui.Signal[bool]
	autoRefresh     *ui.Signal[bool]
	autoWatch       *ui.Signal[bool]
	albumSmartGroup *ui.Signal[bool]
	titleTrans      *ui.Signal[bool]
	bgTray          *ui.Signal[bool]
	smtcLyrics      *ui.Signal[bool]
	thumbControls   *ui.Signal[bool]
	trackNotify     *ui.Signal[bool]
	discordRPC      *ui.Signal[bool]
	discordPaused   *ui.Signal[bool]
	streamCacheOn   *ui.Signal[bool]
	streamCacheMB   *ui.Signal[float64]
	dLrcFontSize    *ui.Signal[float64]
	dLrcWidth       *ui.Signal[float64]
	dLrcOpacity     *ui.Signal[float64]
	dLrcDoubleLine  *ui.Signal[bool]
	dLrcShowTrans   *ui.Signal[bool]
	dLrcWordByWord  *ui.Signal[bool]
	dLrcLocked      *ui.Signal[bool]

	lastErr         error
	quitting        bool
	lastSMTCLyricID string
	lastSMTCLyricIx int
	nowPlayingGen   atomic.Uint64
	playbackRate    *ui.Signal[float64]
	pitchSemitones  *ui.Signal[int]
}

// New creates the in-process app state. Disk access is deferred to Start so
// unit tests can construct the shell without a running MyGo backend.
func New(dataDir string) *App {
	defs := settings.Defaults()
	a := &App{
		dataDir:            dataDir,
		settingsPath:       filepath.Join(dataDir, "settings.json"),
		settings:           defs,
		route:              ui.NewSignal(RouteYourMix),
		canGoBack:          ui.NewSignal(false),
		mobileTab:          ui.NewSignal(0),
		mobileMoreOpen:     ui.NewSignal(false),
		mobileSettingsList: ui.NewSignal(true),
		query:              ui.NewSignal(""),
		status:             ui.NewSignal("就绪"),
		busy:               ui.NewSignal(false),
		navWide:            ui.NewSignal(false),
		npPaneOpen:         ui.NewSignal(false),
		npFullscreen:       ui.NewSignal(false),
		npMode:             ui.NewSignal(defs.NowPlayingContentMode),
		npTab:              ui.NewSignal("info"),
		npLogoEgg:          ui.NewSignal(false),
		npTheater:          ui.NewSignal(false),
		roamActive:         ui.NewSignal(false),
		titleMenuOpen:      ui.NewSignal(false),
		playlistsMenuOp:    ui.NewSignal(false),
		navPlaylistsMode:   ui.NewSignal(defs.NavPlaylistsMode),
		sidebarPlaylists:   ui.NewSignalFunc([]library.Playlist(nil), nil),
		externalTracks:     ui.NewSignalFunc(map[string]Track(nil), nil),
		lyricsSourceOpen:   ui.NewSignal(false),
		lyricsSettingsOp:   ui.NewSignal(false),

		detailAlbumKey:   ui.NewSignal(""),
		detailArtistName: ui.NewSignal(""),
		detailArtistTab:  ui.NewSignal("songs"),
		detailPlaylist:   ui.NewSignal(""),
		homeSearch:       ui.NewSignal(""),
		musicLetter:      ui.NewSignal(""),
		newPlaylistName:  ui.NewSignal(""),
		playlistQuery:    ui.NewSignal(""),
		artistMoreOpen:   ui.NewSignal(false),
		musicSort:        ui.NewSignal("az"),
		albumsSort:       ui.NewSignal("az"),
		artistsSort:      ui.NewSignal("az"),
		musicQuery:       ui.NewSignal(""),
		albumsQuery:      ui.NewSignal(""),
		artistsQuery:     ui.NewSignal(""),
		foldersQuery:     ui.NewSignal(""),
		historyQuery:     ui.NewSignal(""),
		likedQuery:       ui.NewSignal(""),
		likedTab:         ui.NewSignal("tracks"),
		searchScope:      ui.NewSignal("all"),
		settingsSection:  ui.NewSignal("appearance"),
		settingsQuery:    ui.NewSignal(""),
		settingsTarget:   ui.NewSignal(""),
		addLibTab:        ui.NewSignal("local"),

		themeMode:          ui.NewSignal(defs.Theme),
		acrylicOn:          ui.NewSignal(defs.AcrylicBackground),
		titlebarIconStyle:  ui.NewSignal(defs.TitlebarIconStyle),
		colorScheme:        ui.NewSignal(defs.ColorScheme),
		colorSpec:          ui.NewSignal(defs.ColorSpec),
		monetSource:        ui.NewSignal(defs.MonetSource),
		waveProgress:       ui.NewSignal(defs.WaveProgress),
		circularCover:      ui.NewSignal(defs.CircularCover),
		miniLyrics:         ui.NewSignal(defs.MiniPlayerLyrics),
		showQuality:        ui.NewSignal(defs.ShowQuality),
		qualityRev:         ui.NewSignal(0),
		npBgMode:           ui.NewSignal(defs.NowPlayingBackgroundMode),
		npLayout:           ui.NewSignal(defs.NPFullscreenLayout),
		nomandEffect:       ui.NewSignal(defs.NomandBGEffect),
		reduceMotion:       ui.NewSignal(defs.ReduceMotion),
		dynamicCover:       ui.NewSignal(defs.DynamicCover),
		lyricsShowFurigana: ui.NewSignal(defs.LyricsShowFurigana),
		npInfoPos:          ui.NewSignal(defs.NowPlayingInfoPosition),
		npDefaultView:      ui.NewSignal(defs.NowPlayingDefaultView),
		videoBg:            ui.NewSignal(defs.VideoBackground),
		appDisplayName:     ui.NewSignal(defs.AppDisplayName),
		customFont:         ui.NewSignal(defs.CustomFontEnabled),
		uiFontInput:        ui.NewSignal(defs.UIFont),
		uiJpFont:           ui.NewSignal(defs.UIJapaneseFont),
		lyricsFontInput:    ui.NewSignal(defs.LyricsFont),
		lyricsJPFontInput:  ui.NewSignal(defs.LyricsJapaneseFont),
		lyricsJPDistinct:   ui.NewSignal(defs.LyricsJapaneseDistinct),
		lyricsCreditFilt:   ui.NewSignal(defs.LyricsCreditFilters),
		lyricsBlur:         ui.NewSignal(defs.LyricsProgressiveBlur),
		lyricsCenter:       ui.NewSignal(defs.LyricsCenter),
		lyricsFontSize:     ui.NewSignal(float64(defs.LyricsFontSize)),
		lyricsOffsetMS:     ui.NewSignal(0),
		lyricsShowTrans:    ui.NewSignal(true),
		lyricsShowRomaji:   ui.NewSignal(false),
		lyricsSource:       ui.NewSignal("embedded"),
		desktopLyrics:      ui.NewSignal(defs.DesktopLyrics),
		taskbarLyrics:      ui.NewSignal(defs.TaskbarLyrics),
		visualRev:          ui.NewSignal(0),
		palLight:           ui.NewSignal(canonicalLightPalette()),
		palDark:            ui.NewSignal(canonicalDarkPalette()),

		artistSep:          ui.NewSignal(defs.ArtistSeparators),
		audioDevice:        ui.NewSignal(defs.AudioOutputDevice),
		gamepadLayout:      ui.NewSignal(defs.GamepadButtonLayout),
		npSecondaryActions: ui.NewSignalFunc(append([]string(nil), defs.NPSecondaryActions...), sameStrings),
		npActionsEditorOp:  ui.NewSignal(false),
		shortcutRecording:  ui.NewSignal(""),
		shortcutRev:        ui.NewSignal(0),
		debugUnlocked:      ui.NewSignal(false),
		updates:            newUpdateState(),
		tbPosition:         ui.NewSignal(defs.TaskbarLyricsPosition),
		tbAutoMaxWidth:     ui.NewSignal(defs.TaskbarLyricsAutoMaxWidth),
		tbAutoAdjust:       ui.NewSignal(defs.TaskbarLyricsAutoAdjust),
		tbMaxWidth:         ui.NewSignal(float64(defs.TaskbarLyricsMaxWidth)),
		tbLeftMargin:       ui.NewSignal(float64(defs.TaskbarLyricsLeftMargin)),
		tbRightMargin:      ui.NewSignal(float64(defs.TaskbarLyricsRightMargin)),
		tbColorMode:        ui.NewSignal(defs.TaskbarLyricsColorMode),
		tbShowBg:           ui.NewSignal(defs.TaskbarLyricsBackground),
		tbFontSize:         ui.NewSignal(float64(defs.TaskbarLyricsFontSize)),
		tbFontWeight:       ui.NewSignal(float64(defs.TaskbarLyricsFontWeight)),
		tbShowCover:        ui.NewSignal(defs.TaskbarLyricsShowCover),
		tbWordByWord:       ui.NewSignal(defs.TaskbarLyricsWordByWord),
		tbDoubleLine:       ui.NewSignal(defs.TaskbarLyricsDoubleLine),
		tbShowTrans:        ui.NewSignal(defs.TaskbarLyricsTranslation),
		discordClientID:    ui.NewSignal(defs.DiscordRPCClientID),
		discordBriefFmt:    ui.NewSignal(defs.DiscordRPCBriefFormat),
		tagEditorPath:      ui.NewSignal(defs.TagEditorPath),
		cacheDirInput:      ui.NewSignal(defs.CacheDir),
		toastMsg:           ui.NewSignal(""),
		confirmOpen:        ui.NewSignal(false),
		confirmTitle:       ui.NewSignal(""),
		confirmBody:        ui.NewSignal(""),
		confirmOKText:      ui.NewSignal("确定"),
		confirmNoText:      ui.NewSignal("取消"),
		infoOpen:           ui.NewSignal(false),
		infoTitle:          ui.NewSignal(""),
		infoBody:           ui.NewSignal(""),
		infoMono:           ui.NewSignal(false),
		promptOpen:         ui.NewSignal(false),
		promptTitle:        ui.NewSignal(""),
		promptValue:        ui.NewSignal(""),
		promptHint:         ui.NewSignal(""),

		onboardingActive:   ui.NewSignal(false),
		onboardingStep:     ui.NewSignal(0),
		onboardingScanning: ui.NewSignal(false),

		addLibOpen:      ui.NewSignal(false),
		addLibMainTab:   ui.NewSignal("local"),
		addLibStreamTab: ui.NewSignal("subsonic"),
		editRemoteOpen:  ui.NewSignal(false),
		editRemoteKind:  ui.NewSignal("subsonic"),
		editRemoteID:    ui.NewSignal(int64(0)),
		syncOverlayOpen: ui.NewSignal(false),
		syncServerName:  ui.NewSignal(""),
		syncPhaseText:   ui.NewSignal(""),
		syncCurrentItem: ui.NewSignal(""),
		syncProgress:    ui.NewSignal(0.0),
		syncDone:        ui.NewSignal(false),
		syncError:       ui.NewSignal(""),
		remoteRev:       ui.NewSignal(0),

		lyricsSearchOpen:   ui.NewSignal(false),
		lyricsSearchQuery:  ui.NewSignal(""),
		lyricsSearchBusy:   ui.NewSignal(false),
		lyricsOnlineText:   ui.NewSignal(""),
		lyricsOnlineTrans:  ui.NewSignal(""),
		artViewerOpen:      ui.NewSignal(false),
		artViewerTrackID:   ui.NewSignal(""),
		musicFilterOpen:    ui.NewSignal(false),
		musicExclArtists:   ui.NewSignalFunc([]string{}, sameStrings),
		musicExclAlbums:    ui.NewSignalFunc([]string{}, sameStrings),
		audioDevices:       ui.NewSignalFunc([]audio.Device{}, sameAudioDevices),
		cacheRev:           ui.NewSignal(0),
		lang:               ui.NewSignal(defs.Language),
		multiSelectOn:      ui.NewSignal(false),
		multiSelected:      ui.NewSignalFunc([]string{}, sameStrings),
		artistEditOpen:     ui.NewSignal(false),
		artistEditName:     ui.NewSignal(""),
		artistLinkOpen:     ui.NewSignal(false),
		artistRev:          ui.NewSignal(0),
		roamDislikeRev:     ui.NewSignal(0),
		roamDislikeOpen:    ui.NewSignal(false),
		vocalControl:       ui.NewSignal(defs.VocalControl),
		vocalVolume:        ui.NewSignal(float64(defs.VocalVolume)),
		instrumentalVolume: ui.NewSignal(float64(defs.VocalInstrumentalVolume)),
		vocalQuality:       ui.NewSignal(defs.VocalQualityMode),
		pitchFollowSpeed:   ui.NewSignal(defs.PitchFollowSpeed),
		discordStatus:      ui.NewSignal("未启用"),
		videoFrame:         ui.NewSignal[*ui.Bitmap](nil),

		tracks:          ui.NewSignalFunc([]Track{}, slices.Equal[[]Track]),
		selected:        ui.NewSignal(""),
		playing:         ui.NewSignal(false),
		shuffle:         ui.NewSignal(defs.Shuffle),
		repeatMode:      ui.NewSignal(defs.Repeat),
		muted:           ui.NewSignal(false),
		prevVolume:      0.8,
		position:        ui.NewSignal(time.Duration(0)),
		positionSeconds: ui.NewSignal(0.0),
		durationSeconds: ui.NewSignal(0.0),
		queueRev:        ui.NewSignal(0),
		volume:          ui.NewSignal(float64(defs.Volume) / 100),
		liked:           ui.NewSignal(false),
		history:         ui.NewSignalFunc([]Track{}, slices.Equal[[]Track]),
		playlists:       ui.NewSignalFunc([]string{}, func(a, b []string) bool { return sameStrings(a, b) }),
		foldersRev:      ui.NewSignal(0),

		eqEnabled:       ui.NewSignal(defs.EQEnabled),
		eqRev:           ui.NewSignal(0),
		dynamicBass:     ui.NewSignal(defs.DynamicBass),
		compressor:      ui.NewSignal(defs.CompressorEnabled),
		volumeNorm:      ui.NewSignal(defs.VolumeNormalization),
		hearingProtect:  ui.NewSignal(defs.HearingProtection),
		vocalEnhance:    ui.NewSignal(defs.VocalEnhance),
		guitarFriendly:  ui.NewSignal(defs.GuitarFriendly),
		spatial:         ui.NewSignal(defs.SpatialAudio),
		spatialInt:      ui.NewSignal(float64(defs.SpatialIntensity)),
		spatialExt:      ui.NewSignal(float64(defs.SpatialExternalization)),
		spatialWidth:    ui.NewSignal(float64(defs.SpatialWidth)),
		spatialDepth:    ui.NewSignal(float64(defs.SpatialDepth)),
		spatialRoom:     ui.NewSignal(float64(defs.SpatialRoom)),
		spatialRefl:     ui.NewSignal(float64(defs.SpatialReflections)),
		spatialTail:     ui.NewSignal(float64(defs.SpatialTail)),
		vbe:             ui.NewSignal(defs.VBEEnabled),
		vbeAmount:       ui.NewSignal(float64(defs.VBEAmount)),
		autoMix:         ui.NewSignal(defs.AutoMix),
		radicalTrans:    ui.NewSignal(defs.RadicalTransitions),
		wasapiExclusive: ui.NewSignal(defs.WasapiExclusive),
		autoRefresh:     ui.NewSignal(defs.LibraryAutoRefresh),
		autoWatch:       ui.NewSignal(defs.LibraryAutoWatch),
		albumSmartGroup: ui.NewSignal(defs.AlbumSmartGrouping),
		titleTrans:      ui.NewSignal(defs.TitleTranslation),
		bgTray:          ui.NewSignal(defs.BackgroundTray),
		smtcLyrics:      ui.NewSignal(defs.SMTCLyrics),
		thumbControls:   ui.NewSignal(defs.TaskbarThumbControls),
		trackNotify:     ui.NewSignal(defs.TrackNotify),
		discordRPC:      ui.NewSignal(defs.DiscordRPC),
		discordPaused:   ui.NewSignal(defs.DiscordRPCShowPaused),
		streamCacheOn:   ui.NewSignal(defs.StreamCacheEnabled),
		streamCacheMB:   ui.NewSignal(float64(defs.StreamCacheLimitMB)),
		dLrcFontSize:    ui.NewSignal(float64(defs.DesktopLyricsFontSize)),
		dLrcWidth:       ui.NewSignal(float64(defs.DesktopLyricsWidth)),
		dLrcOpacity:     ui.NewSignal(float64(defs.DesktopLyricsOpacity)),
		dLrcDoubleLine:  ui.NewSignal(defs.DesktopLyricsDoubleLine),
		dLrcShowTrans:   ui.NewSignal(defs.DesktopLyricsTranslation),
		dLrcWordByWord:  ui.NewSignal(defs.DesktopLyricsWordByWord),
		dLrcLocked:      ui.NewSignal(defs.DesktopLyricsLocked),
		playbackRate:    ui.NewSignal(1.0),
		pitchSemitones:  ui.NewSignal(0),
	}
	a.artwork = newArtworkState(24 << 20)
	for i := 0; i < 16; i++ {
		a.eqBandSigs[i] = ui.NewSignal(0.0)
	}
	a.backend = newNativeBackend(func(msg string) { a.post(func() { a.status.Set(msg) }) })
	a.backend.SetResolver(a.resolvePlaybackSource)
	a.backend.qualityEnabled.Store(defs.ShowQuality)
	a.cast = newCastController(a)
	a.pl = player.NewPlayer(a.cast, player.Callbacks{
		OnState: func(st player.PlayerState) {
			a.cast.playerState(st)
			a.post(func() { a.applyPlaybackState(st) })
		},
		OnTrack: func(t *player.Track) {
			if t == nil {
				return
			}
			_ = RecordCurrentTrack(a, t, nil)
			a.post(a.loadHistory)
		},
		OnPosition: func(time.Duration) {
			// A slow frame should never queue a backlog of obsolete positions.
			if a.win != nil && a.positionPosted.CompareAndSwap(false, true) {
				a.post(a.applyLatestPosition)
			}
		},
		OnError: func(err error) {
			a.post(func() {
				if t, ok := a.externalTracks.Peek()[a.selected.Peek()]; ok {
					a.showToast(i18n.Tf(a.lang.Peek(), "fileAssoc.openPlayFailed", map[string]string{"name": filepath.Base(t.Path)}))
				}
				a.status.Set("音频提示：" + err.Error())
			})
		},
	})
	a.backend.onSourceInfo = func() { a.post(func() { a.qualityRev.Update(func(n int) int { return n + 1 }) }) }
	a.backend.onFailure = func(isCurrent func() bool) {
		a.pl.StopIfCurrent(func() bool { return !a.cast.remote() && isCurrent() })
	}
	a.backend.SetPlaybackCallbacks(
		func(pos time.Duration) {
			if a.pl != nil && !a.cast.remote() {
				a.pl.SetPosition(pos)
			}
		},
		func(isCurrent func() bool) {
			a.pl.AdvanceIfCurrent(func() bool { return !a.cast.remote() && isCurrent() })
		},
	)
	a.backend.SetPromoteCallback(func(next player.Track, elapsed time.Duration) bool {
		if a.pl == nil || a.cast.remote() {
			return false
		}
		return a.pl.PromoteNext(next, elapsed)
	})
	a.backend.SetAutoMix(
		func() player.TransitionSettings {
			return player.TransitionSettings{
				AutoMix:   a.autoMix.Peek(),
				Radical:   a.radicalTrans.Peek(),
				Crossfade: 4 * time.Second,
			}
		},
		func() *player.Track {
			if a.pl == nil {
				return nil
			}
			return a.pl.PeekNext()
		},
	)
	return a
}

func sameAudioDevices(a, b []audio.Device) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Start is registered with mygo.App.WhenReady.
func (a *App) Start() {
	if err := a.loadData(); err != nil {
		a.lastErr = err
		a.status.Set("数据只读/不可用：" + err.Error())
	} else {
		a.status.Set("就绪")
		if err := StartBackground(a); err != nil {
			log.Printf("carminium: background services: %v", err)
		}
	}
	a.registerFonts()
	if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
		a.backend.Configure(resources)
	}
	a.initCaches()
	a.refreshAudioDevices()
	a.applyAudioOutputSettings()
	a.pushDSPConfig()
	a.refreshMonetPalette()
	if a.pl != nil {
		a.pl.SetShuffle(a.settings.Shuffle)
		a.pl.SetRepeat(player.RepeatMode(a.settings.Repeat))
		a.pl.SetVolume(float32(a.volume.Peek()))
	}
	if !a.settings.OnboardingComplete {
		a.startOnboarding(false)
	}
	if a.settings.TitleTranslation {
		a.startTitleTranslationWorker()
	}

	// Only enable Acrylic vibrancy at window creation when supported (Win11 22H2+)
	// and requested, avoiding Transparent: true + Acrylic resize/flash bugs.
	useAcrylic := a.settings.AcrylicBackground && desktop.SupportsAcrylic()
	vibrancy := mygo.VibrancyNone
	if useAcrylic {
		vibrancy = mygo.VibrancyAcrylic
	}
	windowOptions := mygo.WindowOptions{
		Title:           a.displayName(),
		Width:           1152,
		Height:          864,
		MinWidth:        960,
		MinHeight:       560,
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  int(titleBarHeight),
		Transparent:     useAcrylic,
		Vibrancy:        vibrancy,
		BackgroundColor: "light-dark(#E2EEF8, #111318)",
		StateKey:        "main",
		Content:         ui.View(a.view),
	}
	a.win = mygo.NewWindow(windowOptions)
	a.win.OnShow(a.syncVideoBackground)
	hideVisuals := func() { a.stopVideoBackground(); a.artwork.trimIdle() }
	a.win.OnHide(hideVisuals)
	a.win.OnMinimize(hideVisuals)
	a.win.OnRestore(a.syncVideoBackground)
	a.win.OnFocus(a.startGamepadPoller)
	a.win.OnBlur(a.stopGamepadPoller)
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.settings.BackgroundTray && a.tray != nil && !a.quitting {
			e.PreventDefault()
			a.win.Hide()
			if !a.settings.TrayHintShown {
				a.settings.TrayHintShown = true
				a.saveSettings()
				_ = desktop.NotifyTrack(context.Background(), a.displayName(), "已最小化到系统托盘", "点击托盘图标可重新打开主窗口", nil)
			}
		}
	})
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.openDropped(e.Paths) })

	if now, err := desktop.BindNowPlaying(a); err != nil {
		log.Printf("carminium: now playing unavailable: %v", err)
	} else {
		a.nowPlaying = now
	}
	trayActions := desktop.Actions{
		Controls: a,
		ShowMain: a.ShowMain,
		HideMain: func() {
			if a.win != nil {
				a.win.Hide()
			}
		},
		ToggleMain: func() {
			if a.win != nil {
				if a.win.IsVisible() {
					a.win.Hide()
				} else {
					a.ShowMain()
				}
			}
		},
		OpenSettings: func() { a.Navigate(RouteSettings); a.ShowMain() },
		Quit: func() {
			a.quitting = true
			mygo.App.Quit()
		},
		CheckForUpdates: func() { a.ShowMain(); a.openUpdates(); a.checkUpdates(false) },
	}
	var trayIcon []byte
	if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
		trayIcon, _ = os.ReadFile(filepath.Join(resources, "icon.png"))
	}
	if tray, err := desktop.NewTray(trayActions, trayIcon); err != nil {
		log.Printf("carminium: tray unavailable: %v", err)
	} else {
		a.tray = tray
		a.tray.SetVisible(a.settings.BackgroundTray)
	}
	a.registerGlobalShortcuts()
	a.updateThumbBar()
	a.syncDesktopLyricsWindow()
	a.syncTaskbarLyricsWindow()
	a.syncDiscordRPC()
	if a.win.IsFocused() {
		a.startGamepadPoller()
	}
	a.startUpdates()
	if len(a.pendingFiles) != 0 {
		a.openPaths(a.pendingFiles, "", false)
		a.pendingFiles = nil
	}
}

func (a *App) T(key string) string {
	return i18n.T(a.lang.Get(), key)
}

func (a *App) setLanguage(code string) {
	if code == "" {
		code = "zh-CN"
	}
	a.settings.Language = code
	a.lang.Set(code)
	a.visualRev.Update(func(v int) int { return v + 1 })
	a.saveSettings()
}

func (a *App) displayName() string {
	if a.settings.AppDisplayName == "zh" {
		return "茜草音乐"
	}
	return "Project Carminium"
}

func (a *App) refreshWindowTitle() {
	name := a.displayName()
	t := a.currentTrackPeek()
	title := name
	if t.ID != "" {
		if t.Artist != "" {
			title = t.TitleOrPath() + " - " + t.Artist + " | " + name
		} else {
			title = t.TitleOrPath() + " | " + name
		}
	}
	if a.win != nil {
		a.win.SetTitle(title)
	}
	if a.tray != nil {
		a.tray.SetToolTip(title)
	}
}

func (a *App) resolvedUIFont() string {
	if a.customFont.Get() {
		if f := strings.TrimSpace(a.uiFontInput.Get()); f != "" {
			return f
		}
	}
	return "Google Sans Flex"
}

func (a *App) resolvedLyricsFont(text string) string {
	if a.lyricsJPDistinct.Get() {
		if lyricspkg.Lang([]lyricspkg.Line{{Text: text}}) == "ja" {
			if f := strings.TrimSpace(a.lyricsJPFontInput.Get()); f != "" {
				return f
			}
			return "MiSans Japanese VF"
		}
	}
	if a.customFont.Get() {
		if f := strings.TrimSpace(a.lyricsFontInput.Get()); f != "" {
			return f
		}
	}
	return a.resolvedUIFont()
}

// TrayResident reports whether closing the main window keeps the app alive in the tray.
func (a *App) TrayResident() bool {
	return a.settings.BackgroundTray && a.tray != nil && !a.quitting
}

func normalizationTargetLUFS(mode string) float64 {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "quiet", "-18":
		return -18.0
	case "loud", "-11":
		return -11.0
	case "-16":
		return -16.0
	case "-23":
		return -23.0
	default:
		return -14.0
	}
}

func (a *App) pushDSPConfig() {
	if a.backend == nil {
		return
	}
	if len(a.settings.EQBands) != 16 {
		a.settings.EQBands = make([]float64, 16)
	}
	if config, err := json.Marshal(map[string]any{
		"eq_enabled": a.settings.EQEnabled, "eq_bands": a.settings.EQBands,
		"dynamic_bass": a.settings.DynamicBass, "vocal_enhance": a.settings.VocalEnhance,
		"guitar_friendly": a.settings.GuitarFriendly, "volume_normalization": a.settings.VolumeNormalization,
		"volume_normalization_target": normalizationTargetLUFS(a.settings.VolumeNormalizationTarget),
		"vocal_control":               a.settings.VocalControl, "vocal_volume": a.settings.VocalVolume,
		"vocal_instrumental_volume": a.settings.VocalInstrumentalVolume, "vocal_quality_mode": a.settings.VocalQualityMode,
		"compressor_enabled": a.settings.CompressorEnabled, "hearing_protection": a.settings.HearingProtection,
		"vbe_enabled": a.settings.VBEEnabled, "vbe_amount": a.settings.VBEAmount,
		"spatial_audio": a.settings.SpatialAudio, "spatial_width": a.settings.SpatialWidth,
		"spatial_depth": a.settings.SpatialDepth, "spatial_intensity": a.settings.SpatialIntensity,
		"spatial_externalization": a.settings.SpatialExternalization, "spatial_room": a.settings.SpatialRoom,
		"spatial_reflections": a.settings.SpatialReflections, "spatial_tail": a.settings.SpatialTail,
	}); err == nil {
		a.backend.ConfigureDSP(string(config))
	}
	a.backend.ConfigureNormalization(a.settings.VolumeNormalization, normalizationTargetLUFS(a.settings.VolumeNormalizationTarget))
	a.backend.ConfigureVBE(a.settings.VBEEnabled, a.settings.VBEAmount)
}

func (a *App) saveSettings() {
	if a.settingsPath == "" {
		return
	}
	if err := settings.Save(a.settingsPath, a.settings); err != nil {
		a.status.Set("设置保存失败：" + err.Error())
	}
}

func (a *App) applyAcrylic(on bool) {
	a.settings.AcrylicBackground = on
	a.acrylicOn.Set(on)
	if a.win != nil {
		if on {
			a.win.SetVibrancy(mygo.VibrancyAcrylic)
		} else {
			a.win.SetVibrancy(mygo.VibrancyNone)
		}
	}
	a.visualRev.Update(func(v int) int { return v + 1 })
	a.saveSettings()
}

func (a *App) refreshMonetPalette() {
	t := a.currentTrackPeek()
	seed := a.artworkSeed(t)
	spec := ColorSpec(a.settings.ColorSpec)
	scheme := a.settings.ColorScheme
	light := MaterialScheme(seed, false, spec, scheme)
	dark := MaterialScheme(seed, true, spec, scheme)
	a.palLight.Set(light)
	a.palDark.Set(dark)
	a.visualRev.Update(func(v int) int { return v + 1 })
}

// activePalette resolves the live Monet visualPalette for the current frame
// (light or dark) while tracking all palette/theme signal changes safely.
func (a *App) activePalette() visualPalette {
	dark := false
	if a.uiCtx != nil {
		dark = a.uiCtx.Theme().Dark
	}
	if dark {
		return a.palDark.Get()
	}
	return a.palLight.Get()
}

func (a *App) loadData() error {
	if err := os.MkdirAll(a.dataDir, 0o755); err != nil {
		return err
	}
	loaded, err := settings.Load(a.settingsPath)
	if err != nil {
		return err
	}
	a.settings = loaded
	if len(a.settings.EQBands) != 16 {
		a.settings.EQBands = make([]float64, 16)
	}
	a.syncSignalsFromSettings()

	ctx := context.Background()
	db, err := library.Open(ctx, filepath.Join(a.dataDir, "library.db"))
	if err != nil {
		return err
	}
	db.SetCoverFetcher(a.fetchRemoteCover)
	_ = db.CleanupOrphans(ctx)
	a.lib = db
	if err := a.refreshTracks(ctx); err != nil {
		return err
	}
	a.loadHistory()
	a.refreshPlaylists()
	// Restore saved playback session when ResumePlayback is enabled.
	if a.settings.ResumePlayback {
		a.restorePlaybackSession()
	}
	// Pre-select the most recent track or first track so bottom mini-player
	// displays artwork & Monet theme immediately (without auto-playing).
	if a.selected.Peek() == "" {
		if h := a.history.Peek(); len(h) > 0 {
			a.selected.Set(h[0].ID)
			a.liked.Set(h[0].Liked)
			a.durationSeconds.Set(float64(h[0].DurationMS) / 1000)
		} else if tr := a.tracks.Peek(); len(tr) > 0 {
			a.selected.Set(tr[0].ID)
			a.liked.Set(tr[0].Liked)
			a.durationSeconds.Set(float64(tr[0].DurationMS) / 1000)
		}
	}
	return nil
}

func (a *App) syncSignalsFromSettings() {
	st := a.settings
	a.themeMode.Set(st.Theme)
	a.acrylicOn.Set(st.AcrylicBackground)
	a.titlebarIconStyle.Set(st.TitlebarIconStyle)
	a.colorScheme.Set(st.ColorScheme)
	a.colorSpec.Set(st.ColorSpec)
	a.monetSource.Set(st.MonetSource)
	a.waveProgress.Set(st.WaveProgress)
	a.circularCover.Set(st.CircularCover)
	a.miniLyrics.Set(st.MiniPlayerLyrics)
	a.showQuality.Set(st.ShowQuality)
	a.backend.qualityEnabled.Store(st.ShowQuality)
	a.npBgMode.Set(st.NowPlayingBackgroundMode)
	a.npLayout.Set(st.NPFullscreenLayout)
	a.nomandEffect.Set(st.NomandBGEffect)
	a.navPlaylistsMode.Set(st.NavPlaylistsMode)
	a.dynamicCover.Set(st.DynamicCover)
	a.reduceMotion.Set(st.ReduceMotion)
	a.lyricsShowFurigana.Set(st.LyricsShowFurigana)
	a.updates.auto.Set(st.UpdateAutoCheck)
	a.updates.notify.Set(st.UpdateNotify)
	a.npInfoPos.Set(st.NowPlayingInfoPosition)
	if st.NowPlayingDefaultView != "" {
		a.npDefaultView.Set(st.NowPlayingDefaultView)
	} else {
		a.npDefaultView.Set("side")
	}
	if st.NowPlayingContentMode != "" {
		a.npMode.Set(st.NowPlayingContentMode)
	}
	a.videoBg.Set(st.VideoBackground)
	a.appDisplayName.Set(st.AppDisplayName)
	a.customFont.Set(st.CustomFontEnabled)
	a.uiFontInput.Set(st.UIFont)
	a.uiJpFont.Set(st.UIJapaneseFont)
	a.lyricsFontInput.Set(st.LyricsFont)
	a.lyricsJPFontInput.Set(st.LyricsJapaneseFont)
	a.lyricsJPDistinct.Set(st.LyricsJapaneseDistinct)
	a.lyricsCreditFilt.Set(st.LyricsCreditFilters)
	a.lyricsBlur.Set(st.LyricsProgressiveBlur)
	a.lyricsCenter.Set(st.LyricsCenter)
	a.lyricsFontSize.Set(float64(st.LyricsFontSize))
	a.desktopLyrics.Set(st.DesktopLyrics)
	a.taskbarLyrics.Set(st.TaskbarLyrics)
	a.artistSep.Set(st.ArtistSeparators)
	a.audioDevice.Set(st.AudioOutputDevice)
	if st.GamepadButtonLayout != "" {
		a.gamepadLayout.Set(st.GamepadButtonLayout)
	} else {
		a.gamepadLayout.Set("eastern")
	}
	acts := st.NPSecondaryActions
	if len(acts) == 0 {
		acts = []string{"shuffle", "repeat", "like", "audio_mode"}
	}
	a.npSecondaryActions.Set(append([]string(nil), acts...))
	for i := 0; i < 16; i++ {
		if i < len(st.EQBands) {
			a.eqBandSigs[i].Set(st.EQBands[i])
		} else {
			a.eqBandSigs[i].Set(0)
		}
	}
	a.tbPosition.Set(st.TaskbarLyricsPosition)
	a.tbAutoMaxWidth.Set(st.TaskbarLyricsAutoMaxWidth)
	a.tbAutoAdjust.Set(st.TaskbarLyricsAutoAdjust)
	a.tbMaxWidth.Set(float64(st.TaskbarLyricsMaxWidth))
	a.tbLeftMargin.Set(float64(st.TaskbarLyricsLeftMargin))
	a.tbRightMargin.Set(float64(st.TaskbarLyricsRightMargin))
	a.tbColorMode.Set(st.TaskbarLyricsColorMode)
	a.tbShowBg.Set(st.TaskbarLyricsBackground)
	a.tbFontSize.Set(float64(st.TaskbarLyricsFontSize))
	a.tbFontWeight.Set(float64(st.TaskbarLyricsFontWeight))
	a.tbShowCover.Set(st.TaskbarLyricsShowCover)
	a.tbWordByWord.Set(st.TaskbarLyricsWordByWord)
	a.tbDoubleLine.Set(st.TaskbarLyricsDoubleLine)
	a.tbShowTrans.Set(st.TaskbarLyricsTranslation)
	a.discordClientID.Set(st.DiscordRPCClientID)
	a.discordBriefFmt.Set(st.DiscordRPCBriefFormat)
	a.tagEditorPath.Set(st.TagEditorPath)
	a.cacheDirInput.Set(st.CacheDir)
	a.shuffle.Set(st.Shuffle)
	a.repeatMode.Set(st.Repeat)
	a.eqEnabled.Set(st.EQEnabled)
	a.dynamicBass.Set(st.DynamicBass)
	a.compressor.Set(st.CompressorEnabled)
	a.volumeNorm.Set(st.VolumeNormalization)
	a.hearingProtect.Set(st.HearingProtection)
	a.vocalEnhance.Set(st.VocalEnhance)
	a.guitarFriendly.Set(st.GuitarFriendly)
	a.spatial.Set(st.SpatialAudio)
	a.spatialInt.Set(float64(st.SpatialIntensity))
	a.spatialExt.Set(float64(st.SpatialExternalization))
	a.spatialWidth.Set(float64(st.SpatialWidth))
	a.spatialDepth.Set(float64(st.SpatialDepth))
	a.spatialRoom.Set(float64(st.SpatialRoom))
	a.spatialRefl.Set(float64(st.SpatialReflections))
	a.spatialTail.Set(float64(st.SpatialTail))
	a.vbe.Set(st.VBEEnabled)
	a.vbeAmount.Set(float64(st.VBEAmount))
	a.autoMix.Set(st.AutoMix)
	a.radicalTrans.Set(st.RadicalTransitions)
	a.wasapiExclusive.Set(st.WasapiExclusive)
	a.autoRefresh.Set(st.LibraryAutoRefresh)
	a.autoWatch.Set(st.LibraryAutoWatch)
	a.albumSmartGroup.Set(st.AlbumSmartGrouping)
	a.titleTrans.Set(st.TitleTranslation)
	if st.Language != "" {
		a.lang.Set(st.Language)
	}
	a.vocalControl.Set(st.VocalControl)
	a.vocalVolume.Set(float64(st.VocalVolume))
	a.instrumentalVolume.Set(float64(st.VocalInstrumentalVolume))
	a.vocalQuality.Set(st.VocalQualityMode)
	a.pitchFollowSpeed.Set(st.PitchFollowSpeed)
	a.bgTray.Set(st.BackgroundTray)
	a.smtcLyrics.Set(st.SMTCLyrics)
	a.thumbControls.Set(st.TaskbarThumbControls)
	a.trackNotify.Set(st.TrackNotify)
	a.discordRPC.Set(st.DiscordRPC)
	a.discordPaused.Set(st.DiscordRPCShowPaused)
	a.streamCacheOn.Set(st.StreamCacheEnabled)
	a.streamCacheMB.Set(float64(st.StreamCacheLimitMB))
	a.dLrcFontSize.Set(float64(st.DesktopLyricsFontSize))
	a.dLrcWidth.Set(float64(st.DesktopLyricsWidth))
	a.dLrcOpacity.Set(float64(st.DesktopLyricsOpacity))
	a.dLrcDoubleLine.Set(st.DesktopLyricsDoubleLine)
	a.dLrcShowTrans.Set(st.DesktopLyricsTranslation)
	a.dLrcWordByWord.Set(st.DesktopLyricsWordByWord)
	a.dLrcLocked.Set(st.DesktopLyricsLocked)
	if st.Volume >= 0 && st.Volume <= 100 {
		a.volume.Set(float64(st.Volume) / 100)
	}
	a.visualRev.Update(func(v int) int { return v + 1 })
}

func (a *App) refreshTracks(ctx context.Context) error {
	if a.lib == nil {
		return nil
	}
	rows, err := a.lib.Query(ctx, `SELECT id, path, COALESCE(title,''), COALESCE(artist,''), COALESCE(album,''), COALESCE(duration_ms,0), COALESCE(has_cover,0), EXISTS(SELECT 1 FROM liked_tracks l WHERE l.track_id=tracks.id), COALESCE(lyrics,''), COALESCE(genre,''), COALESCE(year,0), COALESCE(track_number,0), COALESCE(source,'local'), COALESCE(server_id,''), COALESCE(subsonic_id,''), COALESCE(cover_id,''), COALESCE(suffix,''), COALESCE(webdav_path,''), COALESCE(alias_title,''), COALESCE(album_artist,''), COALESCE(disc_number,0) FROM tracks ORDER BY COALESCE(artist,''), COALESCE(album,''), COALESCE(track_number,0), COALESCE(title,''), id`)
	if err != nil {
		// Fallback to minimal schema query if columns differ
		rows, err = a.lib.Query(ctx, `SELECT id, path, COALESCE(title,''), COALESCE(artist,''), COALESCE(album,''), COALESCE(duration_ms,0), COALESCE(has_cover,0), EXISTS(SELECT 1 FROM liked_tracks l WHERE l.track_id=tracks.id), COALESCE(lyrics,'') FROM tracks ORDER BY COALESCE(artist,''), COALESCE(album,''), COALESCE(track_number,0), COALESCE(title,''), id`)
		if err != nil {
			return err
		}
	}
	tracks := make([]Track, 0, len(rows.Values))
	for _, row := range rows.Values {
		if len(row) < 9 {
			continue
		}
		t := Track{
			ID: stringValue(row[0]), Path: stringValue(row[1]), Title: stringValue(row[2]),
			Artist: stringValue(row[3]), Album: stringValue(row[4]), DurationMS: intValue(row[5]),
			HasCover: intValue(row[6]) != 0, Liked: intValue(row[7]) != 0, Lyrics: stringValue(row[8]),
		}
		if len(row) >= 18 {
			t.Genre = stringValue(row[9])
			t.Year = int(intValue(row[10]))
			t.TrackNum = int(intValue(row[11]))
			t.Source = stringValue(row[12])
			t.ServerID = stringValue(row[13])
			t.SubsonicID = stringValue(row[14])
			t.CoverID = stringValue(row[15])
			t.Suffix = stringValue(row[16])
			t.Format = t.Suffix
			t.WebDAVPath = stringValue(row[17])
		}
		if len(row) >= 19 {
			t.AliasTitle = stringValue(row[18])
		}
		if len(row) >= 21 {
			t.AlbumArtist = stringValue(row[19])
			t.DiscNum = int(intValue(row[20]))
		}
		tracks = append(tracks, t)
	}
	a.trackIndex = make(map[string]int, len(tracks))
	for i := range tracks {
		a.trackIndex[tracks[i].ID] = i
	}
	a.tracks.Set(tracks)
	return nil
}

func stringValue(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(toString(v), "\""), "\""))
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intValue(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}

func (a *App) registerFonts() {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return
	}
	fonts := []struct{ file, family string }{
		{"GoogleSans-VariableFont.ttf", "Google Sans"},
		{"GoogleSansFlex-VariableFont.ttf", "Google Sans Flex"},
		{"GoogleSansFlexRounded-VariableFont.ttf", "Google Sans Flex Rounded"},
		{"MiSans-VF.ttf", "MiSans VF"},
		{"MiSansJapanese-VF.ttf", "MiSans Japanese VF"},
		{"MiSansKorean-VF.ttf", "MiSans Korean VF"},
		{"SarasaUiCL-Regular.ttf", "Sarasa UI CL"},
		{"MaterialSymbolsRounded-VariableFont.ttf", "Material Symbols Rounded"},
	}
	for _, font := range fonts {
		if err := registerFontFile(filepath.Join(resources, "fonts", font.file), font.family); err != nil {
			log.Printf("carminium: register font %s: %v", font.file, err)
		}
	}
}

func (a *App) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(fn)
}

func (a *App) ShowMain() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.Focus()
	mygo.App.Focus()
}

func (a *App) savePlaybackSession() {
	if a.pl == nil {
		return
	}
	sess := a.pl.PersistentState()
	raw, err := json.Marshal(sess)
	if err != nil {
		return
	}
	a.settings.PlaybackState = raw
}

func (a *App) restorePlaybackSession() {
	if a.pl == nil || len(a.settings.PlaybackState) == 0 {
		return
	}
	var sess player.Session
	if err := json.Unmarshal(a.settings.PlaybackState, &sess); err != nil || len(sess.Queue) == 0 {
		return
	}
	a.pl.Restore(sess)
	if cur := a.pl.Current(); cur != nil {
		a.selected.Set(cur.ID)
		a.durationSeconds.Set(float64(cur.DurationMS) / 1000)
		a.position.Set(time.Duration(sess.PositionMS) * time.Millisecond)
		a.positionSeconds.Set(float64(sess.PositionMS) / 1000)
	}
}

func (a *App) coverCacheDir() string {
	if a.cacheStore != nil {
		return a.cacheStore.Path(cache.CoverCache)
	}
	if a.dataDir != "" {
		return filepath.Join(a.dataDir, "cache", cache.CoverCache)
	}
	return ""
}

func (a *App) scanFolder(root string) {
	if a.lib == nil {
		return
	}
	a.post(func() { a.busy.Set(true) })
	ctx := context.Background()
	_, err := a.lib.ScanFolder(ctx, root, func(st library.ScanStatus) {
		a.post(func() {
			if st.Err != nil {
				a.status.Set("扫描错误：" + st.Err.Error())
			} else if st.Phase == "done" {
				a.status.Set(fmt.Sprintf("扫描完成：%d 首", st.Total))
			} else if st.Total > 0 {
				a.status.Set(fmt.Sprintf("扫描中：%d/%d", st.Scanned, st.Total))
			}
		})
	})
	a.post(func() {
		a.busy.Set(false)
		a.foldersRev.Update(func(v int) int { return v + 1 })
		if err == nil {
			_ = a.refreshTracks(ctx)
			a.refreshMonetPalette()
		} else {
			a.status.Set("扫描失败：" + err.Error())
		}
	})
}

func (a *App) BeforeQuit() {
	a.quitting = true
	a.savePlaybackSession()
	if a.streamCache != nil {
		a.streamCache.Flush()
	}
	if a.settingsPath != "" {
		if err := settings.Save(a.settingsPath, a.settings); err != nil {
			log.Printf("carminium: save settings: %v", err)
		}
	}
}

func (a *App) Close() {
	a.closed.Do(func() {
		a.quitting = true
		StopBackground(a)
		if a.nowPlaying != nil {
			a.nowPlaying.Close()
		}
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
		if a.shortcuts != nil {
			a.shortcuts.Close()
		}
		a.stopGamepadPoller()
		a.updates.cancel()
		a.playback.cancelTrim()
		a.clearLyricCache()
		if a.cancelFiles != nil {
			a.cancelFiles()
		}
		a.cast.Close()
		a.stopVideoBackground()
		if a.discordClient != nil {
			_ = a.discordClient.Clear()
			a.discordClient.Close()
			a.discordClient = nil
		}
		if a.desktopLrcWin != nil {
			w := a.desktopLrcWin
			a.desktopLrcWin = nil
			w.Close()
		}
		if a.taskbarLrcWin != nil {
			w := a.taskbarLrcWin
			a.taskbarLrcWin = nil
			w.Close()
		}
		if a.floatingWin != nil {
			w := a.floatingWin
			a.floatingWin = nil
			w.Close()
		}
		if a.backend != nil {
			_ = a.backend.Close()
		}
		if a.lib != nil {
			_ = a.lib.Close()
		}
	})
}

// Navigate transitions to a top-level route and records history for the
// titlebar back button.
func (a *App) Navigate(route Route) {
	if route == RouteNowPlaying {
		a.npFullscreen.Set(true)
		a.route.Set(RouteNowPlaying)
		return
	}
	a.npFullscreen.Set(false)
	a.npLogoEgg.Set(false)
	cur := a.route.Peek()
	if cur != route && cur != "" && cur != RouteNowPlaying {
		a.navStack = append(a.navStack, cur)
		if len(a.navStack) > 40 {
			a.navStack = a.navStack[len(a.navStack)-40:]
		}
		a.canGoBack.Set(true)
	}
	if route != RouteAlbums {
		a.detailAlbumKey.Set("")
	}
	if route != RouteArtists {
		a.detailArtistName.Set("")
	}
	if route != RoutePlaylists {
		a.detailPlaylist.Set("")
	}
	if route != RouteSettings {
		a.settingsTarget.Set("")
		a.settingsQuery.Set("")
	}
	a.route.Set(route)
}

// NavigateBack pops either a detail view, fullscreen Now Playing, or route history.
func (a *App) NavigateBack() {
	if a.npLogoEgg.Peek() {
		a.npLogoEgg.Set(false)
		return
	}
	if a.roamActive.Peek() {
		a.roamActive.Set(false)
		return
	}
	if a.npFullscreen.Peek() || a.route.Peek() == RouteNowPlaying {
		a.npFullscreen.Set(false)
		if a.route.Peek() == RouteNowPlaying {
			a.route.Set(RouteYourMix)
		}
		return
	}
	if a.route.Peek() == RouteSettings && len(a.navStack) == 0 {
		a.route.Set(RouteYourMix)
		return
	}
	if a.route.Peek() == RouteAlbums && a.detailAlbumKey.Peek() != "" {
		a.detailAlbumKey.Set("")
		return
	}
	if a.route.Peek() == RouteArtists && a.detailArtistName.Peek() != "" {
		a.detailArtistName.Set("")
		return
	}
	if a.route.Peek() == RoutePlaylists && a.detailPlaylist.Peek() != "" {
		a.detailPlaylist.Set("")
		return
	}
	if len(a.navStack) == 0 {
		return
	}
	prev := a.navStack[len(a.navStack)-1]
	a.navStack = a.navStack[:len(a.navStack)-1]
	a.canGoBack.Set(len(a.navStack) > 0)
	a.route.Set(prev)
}

func (a *App) chooseFolder() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "添加音乐文件夹", Directory: true})
	if err != nil || len(paths) == 0 {
		return
	}
	go a.scanFolder(paths[0])
}

func (a *App) PlayPause() { a.TogglePlaying() }
func (a *App) Play() {
	if a.pl == nil {
		return
	}
	if a.pl.Current() == nil {
		if ts := a.tracks.Peek(); len(ts) > 0 {
			a.playTrackList(ts, 0)
		}
		return
	}
	a.pl.Play()
}
func (a *App) Pause() {
	if a.pl != nil {
		a.pl.Pause()
	}
}
func (a *App) Stop() {
	if a.pl != nil {
		a.pl.Stop()
	}
}
func (a *App) VolumeUp() {
	a.SetVolume(min(1.0, a.volume.Peek()+0.05))
	a.saveSettings()
}
func (a *App) VolumeDown() {
	a.SetVolume(max(0.0, a.volume.Peek()-0.05))
	a.saveSettings()
}
func (a *App) Next() {
	if a.pl != nil {
		a.pl.Next()
	}
}
func (a *App) Previous() {
	if a.pl != nil {
		a.pl.Prev()
	}
}
func (a *App) Seek(pos time.Duration) {
	if a.pl != nil {
		a.pl.Seek(pos)
	}
	a.position.Set(pos)
	a.positionSeconds.Set(pos.Seconds())
}
func (a *App) TogglePlaying() {
	if a.pl == nil {
		return
	}
	if a.playing.Peek() {
		a.pl.Pause()
		return
	}
	if a.pl.Current() == nil {
		if ts := a.tracks.Peek(); len(ts) > 0 {
			a.playTrackList(ts, 0)
			return
		}
		a.status.Set("当前曲库为空，请先添加音乐文件夹")
		return
	}
	a.pl.Play()
}
func (a *App) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	a.volume.Set(v)
	if v > 0 {
		a.muted.Set(false)
		a.prevVolume = v
	}
	a.settings.Volume = int(v * 100)
	if a.pl != nil {
		a.pl.SetVolume(float32(v))
	}
}

func (a *App) ToggleMute() {
	if a.muted.Peek() || a.volume.Peek() == 0 {
		restore := a.prevVolume
		if restore <= 0 {
			restore = 0.8
		}
		a.muted.Set(false)
		a.SetVolume(restore)
	} else {
		a.prevVolume = a.volume.Peek()
		a.muted.Set(true)
		a.volume.Set(0)
		if a.pl != nil {
			a.pl.SetVolume(0)
		}
	}
}

func (a *App) ToggleShuffle() {
	next := !a.shuffle.Peek()
	a.shuffle.Set(next)
	a.settings.Shuffle = next
	if a.pl != nil {
		a.pl.SetShuffle(next)
	}
	a.saveSettings()
}

func (a *App) CycleRepeat() {
	cur := a.repeatMode.Peek()
	next := "all"
	switch cur {
	case "off":
		next = "all"
	case "all":
		next = "one"
	default:
		next = "off"
	}
	a.repeatMode.Set(next)
	a.settings.Repeat = next
	if a.pl != nil {
		a.pl.SetRepeat(player.RepeatMode(next))
	}
	a.saveSettings()
}

func (a *App) initCaches() {
	root := strings.TrimSpace(a.settings.CacheDir)
	if root == "" {
		root = filepath.Join(a.dataDir, "cache")
	}
	limitBytes := int64(max(a.settings.StreamCacheLimitMB, 128)) << 20
	if st, err := cache.New(root, limitBytes); err == nil {
		a.cacheStore = st
	}
	streamDir := filepath.Join(root, cache.StreamCache)
	if sc, err := player.NewStreamCache(streamDir, limitBytes); err == nil {
		a.streamCache = sc
	}
	a.cacheRev.Update(func(v int) int { return v + 1 })
}

func (a *App) migrateCacheDir(newDir string) {
	oldRoot := strings.TrimSpace(a.settings.CacheDir)
	if oldRoot == "" {
		oldRoot = filepath.Join(a.dataDir, "cache")
	}
	target := strings.TrimSpace(newDir)
	if target == "" {
		target = filepath.Join(a.dataDir, "cache")
	}
	limitBytes := int64(max(a.settings.StreamCacheLimitMB, 128)) << 20
	if st, err := cache.New(target, limitBytes); err == nil {
		if merr := st.Migrate(context.Background(), oldRoot); merr != nil {
			a.showToast("缓存迁移失败：" + merr.Error())
			return
		}
		a.cacheStore = st
	}
	if a.artwork != nil {
		a.artwork.clear()
	}
	if sc, err := player.NewStreamCache(filepath.Join(target, cache.StreamCache), limitBytes); err == nil {
		a.streamCache = sc
	}
	a.settings.CacheDir = strings.TrimSpace(newDir)
	a.cacheDirInput.Set(a.settings.CacheDir)
	a.cacheRev.Update(func(v int) int { return v + 1 })
	a.saveSettings()
}

func (a *App) clearStreamCache() {
	if a.cacheStore != nil {
		_ = a.cacheStore.ClearSubdir(context.Background(), cache.StreamCache)
	}
	a.initCaches()
	a.showToast("流缓存已清空")
}

func (a *App) streamCacheUsageText() string {
	_ = a.cacheRev.Get()
	if !a.streamCacheOn.Get() {
		return "未启用"
	}
	var bytes int64
	if a.streamCache != nil {
		bytes = a.streamCache.Size()
	} else if a.cacheStore != nil {
		bytes = a.cacheStore.Size()
	}
	mb := float64(bytes) / (1024 * 1024)
	return fmt.Sprintf("已使用 %.1f MB / %d MB", mb, a.settings.StreamCacheLimitMB)
}

func (a *App) refreshAudioDevices() {
	if a.backend == nil {
		return
	}
	if devs, err := a.backend.Devices(); err == nil {
		a.audioDevices.Set(devs)
	}
}

func (a *App) applyAudioOutputSettings() {
	if a.backend == nil {
		return
	}
	a.backend.SetOutputOptions(a.settings.WasapiExclusive, a.settings.AudioOutputDevice)
	if a.playing.Peek() && a.pl != nil {
		// Re-open audio stream seamlessly at current position with new output settings
		a.pl.Seek(a.position.Peek())
	}
}

func (a *App) maybeUpdateSMTCLyric(pos time.Duration) {
	if a.nowPlaying == nil {
		return
	}
	t := a.currentTrackPeek()
	if t.ID == "" {
		return
	}
	lines := a.activeLyricLinesPeek(t)
	if len(lines) == 0 {
		a.syncSystemPosition(pos)
		return
	}
	adj := pos + time.Duration(a.lyricsOffsetMS.Peek())*time.Millisecond
	idx := lyricspkg.Index(lines, adj)
	if t.ID == a.lastSMTCLyricID && idx == a.lastSMTCLyricIx {
		a.syncSystemPosition(pos)
		return
	}
	a.lastSMTCLyricID = t.ID
	a.lastSMTCLyricIx = idx
	a.updateSystemNowPlaying()
}

// displayFont returns the rounded Google Sans Flex Rounded stack when the
// default font is active (matching html.font-default in Project-Carminium 7e2b5b1),
// or the user's configured UI font when customized.
func (a *App) displayFont() string {
	if !a.customFont.Get() {
		return "Google Sans Flex Rounded"
	}
	cur := strings.TrimSpace(a.uiFontInput.Get())
	if cur == "" || cur == settings.DefaultUIFont || strings.Contains(cur, "Google Sans Flex") {
		return "Google Sans Flex Rounded"
	}
	return cur
}

func (a *App) SetPlaybackRate(rate float64) {
	if rate < 0.5 {
		rate = 0.5
	} else if rate > 2.0 {
		rate = 2.0
	}
	rate = math.Round(rate*100) / 100
	a.playbackRate.Set(rate)
	if a.pitchFollowSpeed.Peek() {
		a.pitchSemitones.Set(int(math.Round(12 * math.Log2(rate))))
		a.backend.SetTempoPitch(rate, rate)
	} else {
		a.backend.SetTempo(rate)
	}
}

func (a *App) setPitchFollowSpeed(enabled bool) {
	a.pitchFollowSpeed.Set(enabled)
	a.settings.PitchFollowSpeed = enabled
	if enabled {
		a.SetPlaybackRate(a.playbackRate.Peek())
	}
	a.saveSettings()
}

func (a *App) SetPitchSemitones(st int) {
	if st < -12 {
		st = -12
	} else if st > 12 {
		st = 12
	}
	a.pitchSemitones.Set(st)
	if a.backend != nil {
		ratio := mathPow2(float64(st) / 12.0)
		a.backend.SetPitch(ratio)
	}
}

func mathPow2(exp float64) float64 {
	return math.Pow(2, exp)
}

func (a *App) updateSystemNowPlaying() {
	a.refreshWindowTitle()
	if a.nowPlaying == nil {
		return
	}
	gen := a.nowPlayingGen.Add(1)
	t := a.currentTrackPeek()
	if t.ID == "" {
		a.nowPlaying.Clear()
		return
	}
	if t.ID != a.lastSMTCLyricID {
		a.lastSMTCLyricID = t.ID
		a.lastSMTCLyricIx = -1
	}
	title := t.TitleOrPath()
	artist := t.Artist
	if a.smtcLyrics.Peek() {
		if lines := a.activeLyricLinesPeek(t); len(lines) > 0 {
			pos := a.position.Peek() + time.Duration(a.lyricsOffsetMS.Peek())*time.Millisecond
			if idx := lyricspkg.Index(lines, pos); idx >= 0 && idx < len(lines) {
				if lineTxt := strings.TrimSpace(lines[idx].Text); lineTxt != "" {
					title = lineTxt
					if t.Artist != "" {
						artist = t.TitleOrPath() + " - " + t.Artist
					} else {
						artist = t.TitleOrPath()
					}
				}
			}
		}
	}
	var artBytes []byte
	if t.HasCover && a.lib != nil && a.artwork != nil {
		artBytes, _ = a.lib.ReadCover(context.Background(), t.ID, a.artwork.cache, a.coverCacheDir())
	}
	if a.nowPlayingGen.Load() != gen || a.currentTrackPeek().ID != t.ID {
		return
	}
	a.nowPlaying.Update(title, artist, t.Album, artBytes, time.Duration(t.DurationMS)*time.Millisecond, a.position.Peek(), a.playing.Peek())
}

func (a *App) revealInExplorer(p string) {
	p = strings.TrimSpace(p)
	if p == "" || strings.HasPrefix(p, "subsonic://") || strings.HasPrefix(p, "webdav://") {
		a.showToast("远端流媒体曲目无本地文件路径")
		return
	}
	if runtime.GOOS == "windows" {
		_ = exec.Command("explorer.exe", "/select,"+filepath.Clean(p)).Start()
		return
	}
	a.showToast("文件路径：" + p)
}

func (a *App) openTagEditor(p string) {
	p = strings.TrimSpace(p)
	if p == "" || strings.HasPrefix(p, "subsonic://") || strings.HasPrefix(p, "webdav://") {
		a.showToast("远端曲目不支持外部标签编辑")
		return
	}
	editor := strings.TrimSpace(a.settings.TagEditorPath)
	if editor == "" {
		a.showToast("请先在「设置 → 系统集成 → 外部应用」中配置标签编辑器路径")
		return
	}
	if err := exec.Command(editor, p).Start(); err != nil {
		a.showToast("启动标签编辑器失败：" + err.Error())
	}
}

func (a *App) ToggleLiked() {
	id := a.selected.Peek()
	if id == "" || a.lib == nil {
		return
	}
	now := timeNowUnix()
	liked := !a.liked.Peek()
	if liked {
		_, _ = a.lib.Exec(context.Background(), `INSERT INTO liked_tracks(track_id, liked_at) VALUES(?, ?) ON CONFLICT(track_id) DO UPDATE SET liked_at=excluded.liked_at`, id, now)
	} else {
		_, _ = a.lib.Exec(context.Background(), `DELETE FROM liked_tracks WHERE track_id=?`, id)
	}
	a.liked.Set(liked)
	a.updateThumbBar()
	_ = a.refreshTracks(context.Background())
}

func (a *App) currentTrackPeek() Track {
	return a.withMediaLyrics(a.selectedTrack(a.selected.Peek(), a.tracks.Peek(), a.externalTracks.Peek()), false)
}

func timeNowUnix() float64 { return float64(time.Now().UnixNano()) / 1e9 }

func (a *App) MarshalSession() []byte {
	payload := struct {
		Route   Route  `json:"route"`
		TrackID string `json:"track_id"`
		Playing bool   `json:"playing"`
		Volume  int    `json:"volume"`
	}{a.route.Peek(), a.selected.Peek(), a.playing.Peek(), int(a.volume.Peek() * 100)}
	data, _ := json.Marshal(payload)
	return data
}

var errNoLibrary = errors.New("carminium: library unavailable")
