package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// visualPalette is the full Material 3 Expressive semantic colour set used by
// the native UI, matching Project Carminium's --md-* token hierarchy.
type visualPalette struct {
	Background              style.Color
	Surface                 style.Color
	ShellSurface            style.Color
	SurfaceContainerLowest  style.Color
	SurfaceContainerLow     style.Color
	SurfaceContainer        style.Color
	SurfaceContainerHigh    style.Color
	SurfaceContainerHighest style.Color
	OnSurface               style.Color
	OnSurfaceVariant        style.Color
	Primary                 style.Color
	OnPrimary               style.Color
	PrimaryContainer        style.Color
	OnPrimaryContainer      style.Color
	Secondary               style.Color
	OnSecondary             style.Color
	SecondaryContainer      style.Color
	OnSecondaryContainer    style.Color
	Tertiary                style.Color
	OnTertiary              style.Color
	TertiaryContainer       style.Color
	OnTertiaryContainer     style.Color
	Outline                 style.Color
	OutlineVariant          style.Color
	Error                   style.Color
	OnError                 style.Color
	ErrorContainer          style.Color
	OnErrorContainer        style.Color
	Shadow                  style.Color
	Hover                   style.Color
	Pressed                 style.Color
	Warning                 style.Color
	Success                 style.Color
}

// visualTheme binds a palette to the native toolkit's color and metric contract.
type visualTheme struct {
	palette visualPalette
	dark    bool
}

const (
	shapeExtraSmall     float32 = 4
	shapeSmall          float32 = 8
	shapeField          float32 = 10
	shapeMedium         float32 = 12
	shapeLarge          float32 = 16
	shapeLargeIncreased float32 = 20
	shapeExtraLarge     float32 = 28
	shapeHero           float32 = 28
	shapeArtwork        float32 = 16
	shapeFull           float32 = 9999

	pageInset          float32 = 28
	titleBarHeight     float32 = 36
	miniPlayerHeight   float32 = 92
	trackRowHeight     float32 = 60
	listRowCompact     float32 = 44
	listRowStandard    float32 = 60
	navRailWidth       float32 = 80
	navDrawerWidth     float32 = 232
	navIndicatorWidth  float32 = 56
	navIndicatorHeight float32 = 32
	navIconSize        float32 = 24
	searchFieldHeight  float32 = 48
	fieldHeight        float32 = 38
)

const (
	motionShort1  = 50 * time.Millisecond
	motionShort2  = 100 * time.Millisecond
	motionShort3  = 150 * time.Millisecond
	motionShort4  = 200 * time.Millisecond
	motionMedium1 = 250 * time.Millisecond
	motionMedium2 = 300 * time.Millisecond
	motionMedium3 = 350 * time.Millisecond
	motionMedium4 = 400 * time.Millisecond
	motionLong1   = 450 * time.Millisecond
	motionLong2   = 500 * time.Millisecond
	motionLong3   = 550 * time.Millisecond
	motionLong4   = 600 * time.Millisecond
)

func lightVisualPalette() visualPalette { return canonicalLightPalette() }
func darkVisualPalette() visualPalette  { return canonicalDarkPalette() }

func (p visualPalette) withAliases() visualPalette {
	if !p.Background.IsSet() {
		p.Background = p.SurfaceContainerLowest
	}
	if !p.Surface.IsSet() {
		p.Surface = p.SurfaceContainer
	}
	if !p.ShellSurface.IsSet() {
		p.ShellSurface = p.Surface
	}
	return p
}

// acrylicShellBg returns Project Carminium's exact Tinted Acrylic backdrop:
// color-mix(in srgb, primary 16%, surface) at 45% opacity over DWM acrylic.
func (p visualPalette) acrylicShellBg() style.Color {
	tint := p.ShellSurface.Mix(p.Primary, 0.16)
	return tint.Alpha(0.45)
}

// navSurfaceBg returns the translucent navigation rail island surface.
func (p visualPalette) navSurfaceBg(acrylic bool) style.Color {
	if acrylic {
		return p.SurfaceContainerLow.Alpha(0.52)
	}
	return p.SurfaceContainerLow.Alpha(0.84)
}

// contentIslandBg returns the main content island surface.
func (p visualPalette) contentIslandBg(acrylic bool) style.Color {
	if acrylic {
		return p.SurfaceContainerLowest.Alpha(0.25)
	}
	return p.SurfaceContainerLowest
}

// miniPlayerBg returns the floating bottom mini-player surface.
func (p visualPalette) miniPlayerBg(acrylic bool) style.Color {
	if acrylic {
		return p.SurfaceContainerLow.Alpha(0.88)
	}
	return p.SurfaceContainerLow.Alpha(0.88)
}

// npFullscreenBg returns the full-window Now Playing surface.
func (p visualPalette) npFullscreenBg(acrylic bool) style.Color {
	if acrylic {
		return p.SurfaceContainerLowest.Alpha(0.22)
	}
	return p.SurfaceContainerLow
}

func (t visualTheme) native() *ui.Theme {
	p := t.palette.withAliases()
	base := ui.LightTheme()
	if t.dark {
		base = ui.DarkTheme()
	}
	base.Dark = t.dark
	base.DisabledOpacity = 0.38
	base.Background = p.Background
	base.Surface = p.Surface
	base.SurfaceHover = p.Hover.Over(p.Surface)
	base.SurfacePressed = p.Pressed.Over(p.Surface)
	base.Border = p.OutlineVariant
	base.BorderStrong = p.Outline
	base.Text = p.OnSurface
	base.TextMuted = p.OnSurfaceVariant
	base.Accent = p.Primary
	base.AccentHover = p.Primary.Mix(p.OnPrimary, 0.08)
	base.AccentPressed = p.Primary.Mix(p.OnPrimary, 0.16)
	base.AccentText = p.OnPrimary
	base.Danger = p.Error
	base.Warning = p.Warning
	base.Success = p.Success
	base.Selection = p.Primary.Alpha(0.25)
	base.Focus = p.Primary
	base.FocusRingWidth = 2
	base.FocusRingOffset = 1
	base.Radius = shapeMedium
	base.Font = "Google Sans Flex"
	base.Spacing = 4
	return base
}

func adaptiveVisualPalette() visualPalette {
	light, dark := lightVisualPalette(), darkVisualPalette()
	return visualPalette{
		Background:              style.LightDark(light.Background, dark.Background),
		Surface:                 style.LightDark(light.Surface, dark.Surface),
		ShellSurface:            style.LightDark(light.ShellSurface, dark.ShellSurface),
		SurfaceContainerLowest:  style.LightDark(light.SurfaceContainerLowest, dark.SurfaceContainerLowest),
		SurfaceContainerLow:     style.LightDark(light.SurfaceContainerLow, dark.SurfaceContainerLow),
		SurfaceContainer:        style.LightDark(light.SurfaceContainer, dark.SurfaceContainer),
		SurfaceContainerHigh:    style.LightDark(light.SurfaceContainerHigh, dark.SurfaceContainerHigh),
		SurfaceContainerHighest: style.LightDark(light.SurfaceContainerHighest, dark.SurfaceContainerHighest),
		OnSurface:               style.LightDark(light.OnSurface, dark.OnSurface),
		OnSurfaceVariant:        style.LightDark(light.OnSurfaceVariant, dark.OnSurfaceVariant),
		Primary:                 style.LightDark(light.Primary, dark.Primary),
		OnPrimary:               style.LightDark(light.OnPrimary, dark.OnPrimary),
		PrimaryContainer:        style.LightDark(light.PrimaryContainer, dark.PrimaryContainer),
		OnPrimaryContainer:      style.LightDark(light.OnPrimaryContainer, dark.OnPrimaryContainer),
		Secondary:               style.LightDark(light.Secondary, dark.Secondary),
		OnSecondary:             style.LightDark(light.OnSecondary, dark.OnSecondary),
		SecondaryContainer:      style.LightDark(light.SecondaryContainer, dark.SecondaryContainer),
		OnSecondaryContainer:    style.LightDark(light.OnSecondaryContainer, dark.OnSecondaryContainer),
		Tertiary:                style.LightDark(light.Tertiary, dark.Tertiary),
		OnTertiary:              style.LightDark(light.OnTertiary, dark.OnTertiary),
		TertiaryContainer:       style.LightDark(light.TertiaryContainer, dark.TertiaryContainer),
		OnTertiaryContainer:     style.LightDark(light.OnTertiaryContainer, dark.OnTertiaryContainer),
		Outline:                 style.LightDark(light.Outline, dark.Outline),
		OutlineVariant:          style.LightDark(light.OutlineVariant, dark.OutlineVariant),
		Error:                   style.LightDark(light.Error, dark.Error),
		OnError:                 style.LightDark(light.OnError, dark.OnError),
		ErrorContainer:          style.LightDark(light.ErrorContainer, dark.ErrorContainer),
		OnErrorContainer:        style.LightDark(light.OnErrorContainer, dark.OnErrorContainer),
		Shadow:                  style.LightDark(light.Shadow, dark.Shadow),
		Hover:                   style.LightDark(light.Hover, dark.Hover),
		Pressed:                 style.LightDark(light.Pressed, dark.Pressed),
		Warning:                 style.LightDark(light.Warning, dark.Warning),
		Success:                 style.LightDark(light.Success, dark.Success),
	}
}

var adaptivePalette = adaptiveVisualPalette()

func appThemes() (light, dark *ui.Theme) {
	return visualTheme{palette: lightVisualPalette()}.native(), visualTheme{palette: darkVisualPalette(), dark: true}.native()
}
