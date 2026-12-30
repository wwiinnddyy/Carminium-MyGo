package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
)

var saveMu sync.Mutex

const (
	DefaultUIFont       = "'Google Sans Flex', 'Google Sans', 'Google Sans Flex Rounded', 'MiSans VF', 'MiSans Japanese VF', 'MiSans Korean VF', 'Noto Sans SC', 'Noto Sans', 'Segoe UI Variable', 'Segoe UI', system-ui, 'Noto Color Emoji Flags', sans-serif"
	DefaultJapaneseFont = "'Google Sans Flex', 'Google Sans', 'Google Sans Flex Rounded', 'MiSans Japanese VF', 'MiSans VF', 'MiSans Korean VF', 'Yu Gothic UI', 'Yu Gothic', 'Hiragino Kaku Gothic ProN', 'Meiryo', 'MS PGothic', 'Noto Sans SC', 'Noto Sans', sans-serif"
)

var legacyShortcutDefaults = map[string]string{
	"play_pause": "Space", "next_track": "MediaTrackNext", "prev_track": "MediaTrackPrevious",
	"volume_up": "Ctrl+ArrowUp", "volume_down": "Ctrl+ArrowDown", "toggle_like": "Ctrl+l", "toggle_mute": "Ctrl+m",
}

// Bounds stores the desktop lyric window geometry in device-independent pixels.
type Bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Settings models the persisted Carminium settings. Unknown keys are retained
// through Load and Save so newer versions' settings survive older clients.
type Settings struct {
	Volume                     int             `json:"volume"`
	Shuffle                    bool            `json:"shuffle"`
	Repeat                     string          `json:"repeat"`
	Theme                      string          `json:"theme"`
	ReduceMotion               bool            `json:"reduce_motion"`
	NavPlaylistsMode           string          `json:"nav_playlists_mode"`
	AcrylicBackground          bool            `json:"acrylic_background"`
	TitlebarIconStyle          string          `json:"titlebar_icon_style"`
	MusicFolders               []string        `json:"music_folders"`
	PlaybackState              json.RawMessage `json:"playback_state"`
	AudioOutputDevice          string          `json:"audio_output_device"`
	WasapiExclusive            bool            `json:"wasapi_exclusive"`
	AutoMix                    bool            `json:"automix"`
	RadicalTransitions         bool            `json:"radical_transitions"`
	StreamLocalDecode          bool            `json:"stream_local_decode"`
	LyricsShowFurigana         bool            `json:"lyrics_show_furigana"`
	LyricsProgressiveBlur      bool            `json:"lyrics_progressive_blur"`
	LyricsCenter               bool            `json:"lyrics_center"`
	LyricsFontSize             int             `json:"lyrics_font_size"`
	LyricsFont                 string          `json:"lyrics_font"`
	LyricsJapaneseFont         string          `json:"lyrics_jp_font"`
	LyricsJapaneseDistinct     bool            `json:"lyrics_jp_use_distinct"`
	LyricsCreditFilters        string          `json:"lyrics_credit_filters"`
	ResumePlayback             bool            `json:"resume_playback"`
	CircularCover              bool            `json:"circular_cover"`
	NowPlayingInfoPosition     string          `json:"np_info_position"`
	NPFullscreenLayout         string          `json:"np_fullscreen_layout"`
	NomandBGEffect             string          `json:"nomand_bg_effect"`
	DynamicCover               bool            `json:"dynamic_cover"`
	WaveProgress               bool            `json:"wave_progress"`
	VideoBackground            bool            `json:"video_background"`
	UIFont                     string          `json:"ui_font"`
	UIJapaneseFont             bool            `json:"ui_jp_font"`
	CustomFontEnabled          bool            `json:"custom_font_enabled"`
	MiniPlayerLyrics           bool            `json:"mini_player_lyrics"`
	NowPlayingBackgroundMode   string          `json:"np_background_mode"`
	NowPlayingDefaultView      string          `json:"np_default_view"`
	NowPlayingContentMode      string          `json:"np_content_mode"`
	GamepadButtonLayout        string          `json:"gamepad_button_layout"`
	ColorScheme                string          `json:"color_scheme"`
	ColorSpec                  string          `json:"color_spec"`
	MonetSource                string          `json:"monet_source"`
	Language                   string          `json:"language"`
	TitleTranslation           bool            `json:"title_translation"`
	AppDisplayName             string          `json:"app_display_name"`
	SMTCLyrics                 bool            `json:"smtc_lyrics"`
	TaskbarThumbControls       bool            `json:"taskbar_thumb_controls"`
	TaskbarCoverPreview        bool            `json:"taskbar_cover_preview"`
	BackgroundTray             bool            `json:"background_tray"`
	TrayHintShown              bool            `json:"tray_hint_shown"`
	TrackNotify                bool            `json:"track_notify"`
	TaskbarLyrics              bool            `json:"taskbar_lyrics"`
	TaskbarLyricsPosition      string          `json:"taskbar_lyrics_position"`
	TaskbarLyricsAutoMaxWidth  bool            `json:"taskbar_lyrics_auto_max_width"`
	TaskbarLyricsAutoAdjust    bool            `json:"taskbar_lyrics_auto_adjust_occupied_space"`
	TaskbarLyricsMaxWidth      int             `json:"taskbar_lyrics_max_width"`
	TaskbarLyricsLeftMargin    int             `json:"taskbar_lyrics_left_margin"`
	TaskbarLyricsRightMargin   int             `json:"taskbar_lyrics_right_margin"`
	TaskbarLyricsColorMode     string          `json:"taskbar_lyrics_color_mode"`
	TaskbarLyricsBackground    bool            `json:"taskbar_lyrics_show_background"`
	TaskbarLyricsFontSize      int             `json:"taskbar_lyrics_font_size"`
	TaskbarLyricsFontWeight    int             `json:"taskbar_lyrics_font_weight"`
	TaskbarLyricsShowCover     bool            `json:"taskbar_lyrics_show_cover"`
	TaskbarLyricsWordByWord    bool            `json:"taskbar_lyrics_word_by_word"`
	TaskbarLyricsDoubleLine    bool            `json:"taskbar_lyrics_double_line"`
	TaskbarLyricsTranslation   bool            `json:"taskbar_lyrics_show_translation"`
	DesktopLyrics              bool            `json:"desktop_lyrics"`
	DesktopLyricsFontSize      int             `json:"desktop_lyrics_font_size"`
	DesktopLyricsAlign         string          `json:"desktop_lyrics_align"`
	DesktopLyricsDoubleLine    bool            `json:"desktop_lyrics_double_line"`
	DesktopLyricsTranslation   bool            `json:"desktop_lyrics_show_translation"`
	DesktopLyricsWordByWord    bool            `json:"desktop_lyrics_word_by_word"`
	DesktopLyricsOpacity       int             `json:"desktop_lyrics_opacity"`
	DesktopLyricsLocked        bool            `json:"desktop_lyrics_locked"`
	DesktopLyricsWidth         int             `json:"desktop_lyrics_width"`
	DesktopLyricsBounds        *Bounds         `json:"desktop_lyrics_bounds"`
	ArtistSeparators           string          `json:"artist_separators"`
	AlbumSmartGrouping         bool            `json:"album_smart_grouping"`
	TagEditorPath              string          `json:"tag_editor_path"`
	CacheDir                   string          `json:"cache_dir"`
	StreamCacheEnabled         bool            `json:"stream_cache_enabled"`
	StreamCacheLimitMB         int             `json:"stream_cache_limit_mb"`
	DiscordRPC                 bool            `json:"discord_rpc"`
	DiscordRPCShowPaused       bool            `json:"discord_rpc_show_paused"`
	DiscordRPCBriefFormat      string          `json:"discord_rpc_brief_format"`
	DiscordRPCClientID         string          `json:"discord_rpc_client_id"`
	EQEnabled                  bool            `json:"eq_enabled"`
	EQBands                    []float64       `json:"eq_bands"`
	DynamicBass                bool            `json:"dynamic_bass"`
	CompressorEnabled          bool            `json:"compressor_enabled"`
	VocalEnhance               bool            `json:"vocal_enhance"`
	GuitarFriendly             bool            `json:"guitar_friendly"`
	HearingProtection          bool            `json:"hearing_protection"`
	VocalControl               bool            `json:"vocal_control"`
	VocalVolume                int             `json:"vocal_volume"`
	VocalInstrumentalVolume    int             `json:"vocal_instrumental_volume"`
	VocalQualityMode           string          `json:"vocal_quality_mode"`
	PitchFollowSpeed           bool            `json:"pitch_follow_speed"`
	VolumeNormalization        bool            `json:"volume_normalization"`
	VolumeNormalizationTarget  string          `json:"volume_normalization_target"`
	OnboardingComplete         bool            `json:"onboarding_complete"`
	WhatsNewSeenVersion        string          `json:"whats_new_seen_version"`
	UpdateAutoCheck            bool            `json:"update_auto_check"`
	UpdateNotify               bool            `json:"update_notify"`
	SpatialAudio               bool            `json:"spatial_audio"`
	SpatialIntensity           int             `json:"spatial_intensity"`
	SpatialExternalization     int             `json:"spatial_externalization"`
	SpatialWidth               int             `json:"spatial_width"`
	SpatialDepth               int             `json:"spatial_depth"`
	SpatialRoom                int             `json:"spatial_room"`
	SpatialReflections         int             `json:"spatial_reflections"`
	SpatialTail                int             `json:"spatial_tail"`
	SpatialTuningV2            int             `json:"spatial_tuning_v2"`
	VBEEnabled                 bool            `json:"vbe_enabled"`
	VBEAmount                  int             `json:"vbe_amount"`
	VBELinearV1                bool            `json:"vbe_linear_v1"`
	LibraryAutoRefresh         bool            `json:"library_auto_refresh"`
	LibraryAutoWatch           bool            `json:"library_auto_watch"`
	LibraryWatchPollMinutes    int             `json:"library_watch_poll_minutes"`
	LibraryWatchDebounceMS     int             `json:"library_watch_debounce_ms"`
	SubsonicAutoSync           bool            `json:"subsonic_auto_sync"`
	SubsonicSyncIntervalMinute int             `json:"subsonic_sync_interval_minutes"`
	NPSecondaryActions         []string        `json:"np_secondary_actions"`
	ShowQuality                bool            `json:"show_quality"`
	// Missing actions inherit the built-in binding. An explicit empty string unbinds it.
	Shortcuts              map[string]string `json:"shortcuts"`
	ShortcutsGlobal        map[string]string `json:"shortcuts_global"`
	ShortcutsGlobalEnabled bool              `json:"shortcuts_global_enabled"`
	ShortcutsV2            int               `json:"shortcuts_v2"`

	unknown map[string]json.RawMessage
}

func Defaults() Settings {
	return Settings{
		Volume: 80, Repeat: "off", Theme: "system", TitlebarIconStyle: "segoe",
		MusicFolders: []string{}, PlaybackState: json.RawMessage(`{}`), StreamLocalDecode: true,
		NavPlaylistsMode: "inline", NPFullscreenLayout: "compact", NomandBGEffect: "dithering",
		DynamicCover: true, LyricsShowFurigana: true, UpdateAutoCheck: true, UpdateNotify: true,
		LyricsFontSize: 16, LyricsFont: DefaultUIFont, LyricsJapaneseFont: DefaultJapaneseFont,
		LyricsJapaneseDistinct: true,
		LyricsCreditFilters:    defaultLyricsCreditFilters,
		NowPlayingInfoPosition: "below_cover", WaveProgress: true, UIFont: DefaultUIFont,
		UIJapaneseFont: true, CustomFontEnabled: true, MiniPlayerLyrics: true,
		NowPlayingBackgroundMode: "cover", NowPlayingDefaultView: "side", NowPlayingContentMode: "duo",
		GamepadButtonLayout: "eastern", ColorScheme: "tonal_spot", ColorSpec: "2021",
		MonetSource: "album_cover", Language: "zh-CN", TitleTranslation: true,
		AppDisplayName: "project", TaskbarThumbControls: true, TaskbarCoverPreview: true, BackgroundTray: true,
		TrackNotify: true, TaskbarLyricsPosition: "auto", TaskbarLyricsAutoMaxWidth: true,
		TaskbarLyricsMaxWidth: 400, TaskbarLyricsColorMode: "taskbar", TaskbarLyricsFontSize: 14,
		TaskbarLyricsFontWeight: 400, TaskbarLyricsShowCover: true, TaskbarLyricsWordByWord: true,
		TaskbarLyricsDoubleLine: true, TaskbarLyricsTranslation: true,
		DesktopLyricsFontSize: 40, DesktopLyricsAlign: "left", DesktopLyricsDoubleLine: true,
		DesktopLyricsTranslation: true, DesktopLyricsWordByWord: true, DesktopLyricsOpacity: 100,
		DesktopLyricsWidth: 900, ArtistSeparators: ";", AlbumSmartGrouping: true,
		StreamCacheLimitMB: 2048, DiscordRPCShowPaused: true, DiscordRPCBriefFormat: "{artist}",
		EQBands: make([]float64, 16), VocalVolume: 100, VolumeNormalizationTarget: "-14",
		VocalInstrumentalVolume: 100, VocalQualityMode: "balanced",
		SpatialAudio: true, SpatialIntensity: 50, SpatialExternalization: 45, SpatialWidth: 120,
		SpatialDepth: 45, SpatialRoom: 40, SpatialReflections: 62, SpatialTail: 60,
		SpatialTuningV2: 1, VBEAmount: 100, VBELinearV1: true,
		LibraryAutoWatch: true, LibraryWatchPollMinutes: 10, LibraryWatchDebounceMS: 3000,
		SubsonicAutoSync: true, SubsonicSyncIntervalMinute: 30,
		NPSecondaryActions: []string{"shuffle", "repeat", "like", "audio_mode"}, ShowQuality: true,
		Shortcuts: map[string]string{}, ShortcutsGlobal: map[string]string{}, ShortcutsV2: 1,
	}
}

const defaultLyricsCreditFilters = "作词,作詞,作词人,作詞人,填词,填詞,词作者,詞作者,词,詞,歌詞,词曲,詞曲,作词作曲,作詞作曲,词曲创作,詞曲創作,作曲,作曲人,曲作者,曲,编曲,編曲,编曲人,编曲制作,配器,演唱,原唱,主唱,歌手,领唱,和声,和聲,和音,和声编写,和声演唱,伴唱,对唱,對唱,合唱,童声,念白,朗诵,配唱制作人,配唱製作人,钢琴,鋼琴,键盘,鍵盤,吉他,木吉他,电吉他,電吉他,贝斯,貝斯,低音吉他,鼓,架子鼓,打击乐,打擊樂,弦乐,弦樂,小提琴,大提琴,中提琴,长笛,長笛,萨克斯,萨克斯风,小号,小號,长号,長號,二胡,古筝,古箏,琵琶,笛子,箫,簫,合成器,音色设计,指挥,指揮,制作人,製作人,制作,製作,监制,監製,总监制,出品人,出品,制作助理,助理制作人,执行制作,音乐制作,音乐总监,制作团队,制作公司,混音,混音师,混音師,混音室,混音工程师,混音助理,混缩,缩混,母带,母帶,母带师,母帶師,母带工程师,母带处理,录音,錄音,录音师,錄音師,录音室,錄音室,录音棚,錄音棚,录音助理,录音工程师,音频编辑,剪辑,修音,调音,人声编辑,策划,策劃,企划,企劃,统筹,統籌,宣传,宣傳,发行,發行,发行公司,唱片公司,厂牌,廠牌,版权,版權,出版,OP,SP,ED,美术,美術,设计,設計,封面设计,封面,视觉,視覺,插画,插畫,摄影,攝影,艺术指导,藝術指導,导演,MV导演,MV導演,Lyrics,Lyricist,Songwriter,Writer,Words,Written,Text,Music,Composer,Composition,Composed,Melody,Arrangement,Arranger,Arranged,Instrumentation,Singer,Lead Vocal,Main Vocal,Vocalist,Performer,Artist,Vocals,Vocal,Background Vocals,Backing Vocals,Harmony,Chorus,Choir,Adlibs,Producer,Produced,Co-Producer,Executive Producer,Assistant Producer,Vocal Producer,Production,Music Director,Presented,Beat,Beatmaker,Mixing,Mixer,Mixed,Mix,Mixing Engineer,Mix Engineer,Mastering,Mastered,Master,Mastering Engineer,Recording,Recorded,Recording Engineer,Audio Engineer,Engineer,Editing,Editor,Vocal Editing,Pitch Correction,Tuning,Piano,Pianist,Keyboard,Keys,Guitar,Acoustic Guitar,Guitarist,Bass,Bass Guitar,Bassist,Drums,Drum,Drummer,Percussion,Strings,Violin,Cello,Viola,Flute,Saxophone,Sax,Trumpet,Trombone,Conductor,Synthesizer,Synth,Programming,Distribution,Distributed,Release,Label,Publishing,Publisher,Design,Designer,Art Direction,Art Director,Cover Art,Cover Design,Illustration,Illustrator,Photography,Photographer,Visual,Director,Video Director,Marketing,Promotion,Planning,Coordination,作詞,作曲,編曲,歌,唄,ボーカル,コーラス,ギター,ベース,ドラム,ピアノ,キーボード,シンセサイザー,ストリングス,バイオリン,チェロ,ヴィオラ,フルート,サックス,トランペット,トロンボーン,パーカッション,ミックス,ミキシング,マスタリング,レコーディング,録音,サウンドプロデュース,プロデュース,プロデューサー,ディレクター,アートディレクション,デザイン,イラスト,写真,発売,販売,レーベル,著作権"

// Load reads settings over defaults, normalizes known legacy keys, and writes the
// migrated form atomically so obsolete settings are not reintroduced on restart.
func Load(path string) (Settings, error) {
	s := Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("settings: read %q: %w", path, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		// Back up corrupt settings and fall back to defaults (matching settings.js:285-293).
		_ = os.WriteFile(path+".bak", data, 0o600)
		return s, nil
	}
	if raw == nil {
		_ = os.WriteFile(path+".bak", data, 0o600)
		return s, nil
	}
	if err := json.Unmarshal(data, &s); err != nil {
		_ = os.WriteFile(path+".bak", data, 0o600)
		return s, nil
	}
	known := knownJSONKeys()
	s.unknown = make(map[string]json.RawMessage)
	for key, value := range raw {
		if !known[key] {
			s.unknown[key] = value
		}
	}
	migrated := normalizeLegacy(&s, raw)
	if migrated {
		if err := Save(path, s); err != nil {
			return Settings{}, fmt.Errorf("settings: persist migration in %q: %w", path, err)
		}
	}
	return s, nil
}

// Save atomically replaces path after syncing the complete temporary file.
func Save(path string, settings Settings) error {
	if path == "" {
		return errors.New("settings: save path is empty")
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create directory %q: %w", dir, err)
	}
	payload, err := marshalSettings(settings)
	if err != nil {
		return fmt.Errorf("settings: encode %q: %w", path, err)
	}
	file, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: create temporary file for %q: %w", path, err)
	}
	tmp := file.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := io.Copy(file, bytes.NewReader(payload)); err != nil {
		_ = file.Close()
		return fmt.Errorf("settings: write temporary file for %q: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("settings: sync temporary file for %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("settings: close temporary file for %q: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("settings: replace %q: %w", path, err)
	}
	committed = true
	// Directory fsync makes the rename durable where supported. Some platforms
	// (notably Windows) do not permit opening directories for fsync.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func marshalSettings(settings Settings) ([]byte, error) {
	type settingsAlias Settings
	known, err := json.Marshal(settingsAlias(settings))
	if err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(known, &object); err != nil {
		return nil, err
	}
	knownKeys := knownJSONKeys()
	for key, value := range settings.unknown {
		if !knownKeys[key] {
			object[key] = append(json.RawMessage(nil), value...)
		}
	}
	return json.MarshalIndent(object, "", "  ")
}

func knownJSONKeys() map[string]bool {
	t := reflect.TypeOf(Settings{})
	keys := make(map[string]bool, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
			continue
		}
		tag := strings.Split(field.Tag.Get("json"), ",")[0]
		if tag != "" && tag != "-" {
			keys[tag] = true
		}
	}
	return keys
}

func normalizeLegacy(s *Settings, raw map[string]json.RawMessage) bool {
	migrated := false
	if value, ok := raw["gapless"]; ok {
		var enabled bool
		if json.Unmarshal(value, &enabled) == nil && enabled && !s.AutoMix {
			s.AutoMix = true
			migrated = true
		}
	}
	for _, key := range []string{
		"automix_v2", "automix_wsola", "gapless", "automix_album_gapless", "automix_tempo_match", "automix_auto_transition",
		"vbe_cutoff", "vbe_harm", "vbe_harm_low", "vbe_harm_high", "vbe_attack", "vbe_release", "vbe_min_gain", "vbe_oversample", "vbe_adaptive", "vbe_drive",
	} {
		if _, ok := s.unknown[key]; ok {
			delete(s.unknown, key)
			migrated = true
		}
	}
	if _, ok := raw["vbe_linear_v1"]; !ok || !s.VBELinearV1 {
		s.VBEAmount = 100
		s.VBELinearV1 = true
		migrated = true
	}
	if s.Shortcuts == nil {
		s.Shortcuts = make(map[string]string)
		migrated = true
	}
	if s.ShortcutsGlobal == nil {
		s.ShortcutsGlobal = make(map[string]string)
		migrated = true
	}
	if _, ok := raw["shortcuts_v2"]; !ok || s.ShortcutsV2 == 0 {
		for action, oldDefault := range legacyShortcutDefaults {
			if s.Shortcuts[action] == oldDefault {
				delete(s.Shortcuts, action)
			}
		}
		s.ShortcutsV2 = 1
		migrated = true
	}
	if _, ok := raw["spatial_tuning_v2"]; !ok || s.SpatialTuningV2 == 0 {
		defaults := Defaults()
		s.SpatialIntensity = defaults.SpatialIntensity
		s.SpatialExternalization = defaults.SpatialExternalization
		s.SpatialWidth = defaults.SpatialWidth
		s.SpatialDepth = defaults.SpatialDepth
		s.SpatialRoom = defaults.SpatialRoom
		s.SpatialReflections = defaults.SpatialReflections
		s.SpatialTail = defaults.SpatialTail
		s.SpatialTuningV2 = 1
		migrated = true
	}
	// Normalize legacy newline-delimited credit filters to comma-separated.
	if strings.Contains(s.LyricsCreditFilters, "\n") && !strings.Contains(s.LyricsCreditFilters, ",") {
		parts := strings.Split(s.LyricsCreditFilters, "\n")
		clean := make([]string, 0, len(parts))
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				clean = append(clean, t)
			}
		}
		s.LyricsCreditFilters = strings.Join(clean, ",")
		migrated = true
	}
	// Migrate legacy font defaults to Google Sans Flex / MiSans VF.
	if s.UIFont == "Roboto" || s.UIFont == "Microsoft YaHei" || s.UIFont == "" {
		s.UIFont = DefaultUIFont
		migrated = true
	}
	if s.LyricsJapaneseFont == "" {
		s.LyricsJapaneseFont = DefaultJapaneseFont
		migrated = true
	}
	return migrated
}
