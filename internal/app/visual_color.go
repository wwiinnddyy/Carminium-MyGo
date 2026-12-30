package app

import (
	"image/color"
	"math"

	"github.com/egoist/mygo/style"
)

// HCT is the hue, chroma and tone of a colour. The conversion used by this
// package is deliberately self contained: it is an HCT-like perceptual space
// based on OKLCH, which gives repeatable perceptual tonal ramps without
// external dependencies.
type HCT struct {
	Hue    float64
	Chroma float64
	Tone   float64
}

// ColorSpec selects the Material colour generation revision.
type ColorSpec string

const (
	ColorSpec2021 ColorSpec = "2021"
	ColorSpec2025 ColorSpec = "2025"
)

// MonetSource describes where a dynamic seed came from.
type MonetSource string

const (
	MonetSourceAlbumCover      MonetSource = "album_cover"
	MonetSourceSystemWallpaper MonetSource = "system_wallpaper"
	MonetSourceFixed           MonetSource = "fixed"
)

const (
	defaultSeedR = 0x00
	defaultSeedG = 0x61
	defaultSeedB = 0xA4
)

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func hueWrap(v float64) float64 {
	v = math.Mod(v, 360)
	if v < 0 {
		v += 360
	}
	return v
}

func srgbLinear(v uint8) float64 {
	n := float64(v) / 255
	if n <= 0.04045 {
		return n / 12.92
	}
	return math.Pow((n+0.055)/1.055, 2.4)
}

func linearSRGB(v float64) uint8 {
	v = clamp01(v)
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(clamp(math.Round(v*255), 0, 255))
}

func oklabFromRGB(c style.Color) (l, a, b float64) {
	r, g, bl := srgbLinear(c.R), srgbLinear(c.G), srgbLinear(c.B)
	lr := 0.4122214708*r + 0.5363325363*g + 0.0514459929*bl
	lg := 0.2119034982*r + 0.6806995451*g + 0.1073969566*bl
	lb := 0.0883024619*r + 0.2817188376*g + 0.6299787005*bl
	lr, lg, lb = math.Cbrt(lr), math.Cbrt(lg), math.Cbrt(lb)
	return 0.2104542553*lr + 0.7936177850*lg - 0.0040720468*lb,
		1.9779984951*lr - 2.4285922050*lg + 0.4505937099*lb,
		0.0259040371*lr + 0.7827717662*lg - 0.8086757660*lb
}

func rgbFromOKLab(l, a, b float64) style.Color {
	l1 := l + 0.3963377774*a + 0.2158037573*b
	m1 := l - 0.1055613458*a - 0.0638541728*b
	s1 := l - 0.0894841775*a - 1.2914855480*b
	lr, lg, lb := l1*l1*l1, m1*m1*m1, s1*s1*s1
	r := 4.0767416621*lr - 3.3077115913*lg + 0.2309699292*lb
	g := -1.2684380046*lr + 2.6097574011*lg - 0.3413193965*lb
	bl := -0.0041960863*lr - 0.7034186147*lg + 1.7076147010*lb
	return style.RGB(linearSRGB(r), linearSRGB(g), linearSRGB(bl))
}

func hctFromColor(c style.Color) HCT {
	l, a, b := oklabFromRGB(c)
	chroma := math.Hypot(a, b)
	hue := 0.0
	if chroma > 1e-12 {
		hue = hueWrap(math.Atan2(b, a) * 180 / math.Pi)
	}
	return HCT{Hue: hue, Chroma: chroma * 100, Tone: clamp(l*100, 0, 100)}
}

// colorAtTone returns the in-gamut colour closest to an OKLCH tone/chroma.
func colorAtTone(h HCT, tone float64) style.Color {
	tone = clamp(tone, 0, 100) / 100
	chroma := math.Max(0, h.Chroma) / 100
	radians := hueWrap(h.Hue) * math.Pi / 180
	a, b := chroma*math.Cos(radians), chroma*math.Sin(radians)
	candidate := rgbFromOKLab(tone, a, b)
	l1 := tone + 0.3963377774*a + 0.2158037573*b
	m1 := tone - 0.1055613458*a - 0.0638541728*b
	s1 := tone - 0.0894841775*a - 1.2914855480*b
	lr, lg, lb := l1*l1*l1, m1*m1*m1, s1*s1*s1
	r := 4.0767416621*lr - 3.3077115913*lg + 0.2309699292*lb
	g := -1.2684380046*lr + 2.6097574011*lg - 0.3413193965*lb
	bl := -0.0041960863*lr - 0.7034186147*lg + 1.7076147010*lb
	if r >= 0 && r <= 1 && g >= 0 && g <= 1 && bl >= 0 && bl <= 1 {
		return candidate
	}
	lo, hi := 0.0, chroma
	for range 24 {
		mid := (lo + hi) / 2
		x, y := mid*math.Cos(radians), mid*math.Sin(radians)
		p, q, s := tone+0.3963377774*x+0.2158037573*y,
			tone-0.1055613458*x-0.0638541728*y,
			tone-0.0894841775*x-1.2914855480*y
		p, q, s = p*p*p, q*q*q, s*s*s
		rr := 4.0767416621*p - 3.3077115913*q + 0.2309699292*s
		gg := -1.2684380046*p + 2.6097574011*q - 0.3413193965*s
		bb := -0.0041960863*p - 0.7034186147*q + 1.7076147010*s
		if rr >= 0 && rr <= 1 && gg >= 0 && gg <= 1 && bb >= 0 && bb <= 1 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return rgbFromOKLab(tone, lo*math.Cos(radians), lo*math.Sin(radians))
}

func normalizedSpec(spec ColorSpec) ColorSpec {
	if spec != ColorSpec2025 {
		return ColorSpec2021
	}
	return spec
}

func normalizedScheme(scheme string) string {
	switch scheme {
	case "tonal_spot", "expressive", "fidelity", "content", "monochrome", "neutral", "vibrant", "rainbow", "fruit_salad":
		return scheme
	default:
		return "tonal_spot"
	}
}

func textOn(c style.Color) style.Color {
	r, g, b := srgbLinear(c.R), srgbLinear(c.G), srgbLinear(c.B)
	if 0.2126*r+0.7152*g+0.0722*b > 0.48 {
		return style.RGB(0x19, 0x1C, 0x20)
	}
	return style.RGB(0xFF, 0xFF, 0xFF)
}

func paletteColor(hex string) style.Color { return style.Hex(hex) }

// hslTintedSurface replicates Project-Carminium's signature outer shell tint:
// hsl(from var(--md-primary) h calc(s * 1.45) 90%) in light mode, and a soft
// primary-tinted deep slate in dark mode.
func shellSurfaceTint(primary style.Color, dark bool) style.Color {
	h := hctFromColor(primary)
	if dark {
		return colorAtTone(HCT{Hue: h.Hue, Chroma: clamp(h.Chroma*0.16, 0.5, 2.6)}, 14.5)
	}
	return colorAtTone(HCT{Hue: h.Hue, Chroma: clamp(h.Chroma*0.30, 1.2, 5.2)}, 93.5)
}

// MaterialScheme creates all Material 3 Expressive colours consumed by the
// native UI tokens. Identical inputs always produce identical output.
func MaterialScheme(seed style.Color, dark bool, spec ColorSpec, scheme string) visualPalette {
	spec = normalizedSpec(spec)
	scheme = normalizedScheme(scheme)

	if !seed.IsSet() {
		seed = style.RGB(defaultSeedR, defaultSeedG, defaultSeedB)
	}
	canonical := seed.R == defaultSeedR && seed.G == defaultSeedG && seed.B == defaultSeedB
	if canonical && scheme == "tonal_spot" {
		if dark {
			return canonicalDarkPalette()
		}
		return canonicalLightPalette()
	}

	h := hctFromColor(seed)
	primaryH := h
	secondaryH := h
	tertiaryH := h
	neutralChroma := clamp(h.Chroma*0.16, 0.6, 2.4)
	neutralVarChroma := clamp(h.Chroma*0.24, 1.0, 3.6)

	chromaScale := 1.0
	if spec == ColorSpec2025 {
		chromaScale = 1.08
		neutralChroma *= 1.15
	}

	switch scheme {
	case "expressive":
		primaryH.Hue = hueWrap(h.Hue + 20)
		secondaryH.Hue = hueWrap(h.Hue + 120)
		tertiaryH.Hue = hueWrap(h.Hue - 60)
		chromaScale *= 1.18
	case "vibrant":
		secondaryH.Hue = hueWrap(h.Hue + 18)
		tertiaryH.Hue = hueWrap(h.Hue + 36)
		chromaScale *= 1.35
		neutralChroma *= 1.3
	case "fidelity", "content":
		secondaryH.Hue = h.Hue
		tertiaryH.Hue = hueWrap(h.Hue + 45)
		chromaScale *= 1.2
	case "monochrome":
		chromaScale = 0
		neutralChroma = 0
		neutralVarChroma = 0
	case "neutral":
		chromaScale *= 0.55
		neutralChroma *= 0.5
	case "rainbow":
		secondaryH.Hue = hueWrap(h.Hue + 60)
		tertiaryH.Hue = hueWrap(h.Hue + 120)
		chromaScale *= 1.15
	case "fruit_salad":
		primaryH.Hue = hueWrap(h.Hue - 50)
		secondaryH.Hue = hueWrap(h.Hue - 25)
		tertiaryH.Hue = h.Hue
		chromaScale *= 1.2
	default: // tonal_spot
		secondaryH.Hue = h.Hue
		tertiaryH.Hue = hueWrap(h.Hue + 60)
	}

	primaryH.Chroma = clamp(primaryH.Chroma*chromaScale, 0, 18)
	if scheme != "monochrome" && primaryH.Chroma < 5.5 {
		primaryH.Chroma = 7.5
	}
	secondaryH.Chroma = clamp(primaryH.Chroma*0.42, 0, 9.5)
	tertiaryH.Chroma = clamp(primaryH.Chroma*0.58, 0, 11.5)

	primaryTone, primaryContainerTone := 46.0, 90.0
	secondaryTone, secondaryContainerTone := 46.0, 91.0
	tertiaryTone, tertiaryContainerTone := 48.0, 91.0
	if dark {
		primaryTone, primaryContainerTone = 80.0, 32.0
		secondaryTone, secondaryContainerTone = 78.0, 30.0
		tertiaryTone, tertiaryContainerTone = 80.0, 34.0
	}

	primary := colorAtTone(primaryH, primaryTone)
	primaryContainer := colorAtTone(primaryH, primaryContainerTone)
	secondary := colorAtTone(secondaryH, secondaryTone)
	secondaryContainer := colorAtTone(secondaryH, secondaryContainerTone)
	tertiary := colorAtTone(tertiaryH, tertiaryTone)
	tertiaryContainer := colorAtTone(tertiaryH, tertiaryContainerTone)

	neutralH := HCT{Hue: primaryH.Hue, Chroma: neutralChroma}
	neutralVarH := HCT{Hue: primaryH.Hue, Chroma: neutralVarChroma}

	p := visualPalette{
		Primary:             primary,
		OnPrimary:           textOn(primary),
		PrimaryContainer:    primaryContainer,
		OnPrimaryContainer:  textOn(primaryContainer),
		Secondary:           secondary,
		OnSecondary:         textOn(secondary),
		SecondaryContainer:  secondaryContainer,
		OnSecondaryContainer: textOn(secondaryContainer),
		Tertiary:            tertiary,
		OnTertiary:          textOn(tertiary),
		TertiaryContainer:   tertiaryContainer,
		OnTertiaryContainer: textOn(tertiaryContainer),
		ShellSurface:        shellSurfaceTint(primary, dark),
	}

	if dark {
		p.Background = colorAtTone(neutralH, 10)
		p.SurfaceContainerLowest = colorAtTone(neutralH, 10)
		p.SurfaceContainerLow = colorAtTone(neutralH, 16)
		p.SurfaceContainer = colorAtTone(neutralH, 19)
		p.SurfaceContainerHigh = colorAtTone(neutralH, 24)
		p.SurfaceContainerHighest = colorAtTone(neutralH, 29)
		p.OnSurface = colorAtTone(neutralH, 91)
		p.OnSurfaceVariant = colorAtTone(neutralVarH, 79)
		p.Outline = colorAtTone(neutralVarH, 60)
		p.OutlineVariant = colorAtTone(neutralVarH, 32)
		p.Error = paletteColor("#FFB4AB")
		p.OnError = paletteColor("#690005")
		p.ErrorContainer = paletteColor("#93000A")
		p.OnErrorContainer = paletteColor("#FFDAD6")
		p.Warning = paletteColor("#FFB95D")
		p.Success = paletteColor("#76DD8A")
		p.Shadow = style.RGBA(0, 0, 0, 0.40)
	} else {
		p.Background = colorAtTone(neutralH, 99.5)
		p.SurfaceContainerLowest = colorAtTone(neutralH, 99.5)
		p.SurfaceContainerLow = colorAtTone(neutralH, 96.5)
		p.SurfaceContainer = colorAtTone(neutralH, 93.5)
		p.SurfaceContainerHigh = colorAtTone(neutralH, 90.5)
		p.SurfaceContainerHighest = colorAtTone(neutralH, 87.5)
		p.OnSurface = colorAtTone(neutralH, 18)
		p.OnSurfaceVariant = colorAtTone(neutralVarH, 36)
		p.Outline = colorAtTone(neutralVarH, 54)
		p.OutlineVariant = colorAtTone(neutralVarH, 80)
		p.Error = paletteColor("#BA1A1A")
		p.OnError = paletteColor("#FFFFFF")
		p.ErrorContainer = paletteColor("#FFDAD6")
		p.OnErrorContainer = paletteColor("#410002")
		p.Warning = paletteColor("#805600")
		p.Success = paletteColor("#146C2E")
		p.Shadow = style.RGBA(0, 0, 0, 0.16)
	}
	p.Surface = p.SurfaceContainer
	p.Hover = style.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.08)
	p.Pressed = style.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.10)
	return p
}

func generatedPalette(primary, primaryContainer, secondaryContainer style.Color, dark bool) visualPalette {
	p := visualPalette{}
	p.Primary, p.PrimaryContainer, p.SecondaryContainer = primary, primaryContainer, secondaryContainer
	p.OnPrimary, p.OnPrimaryContainer, p.OnSecondaryContainer = textOn(primary), textOn(primaryContainer), textOn(secondaryContainer)
	p.ShellSurface = shellSurfaceTint(primary, dark)
	if dark {
		p.Secondary = paletteColor("#BBC7DB")
		p.OnSecondary = paletteColor("#253140")
		p.Tertiary = paletteColor("#D6BEE4")
		p.OnTertiary = paletteColor("#3B2948")
		p.TertiaryContainer = paletteColor("#523F60")
		p.OnTertiaryContainer = paletteColor("#F2DAFF")
		p.Background = paletteColor("#0C0E11")
		p.SurfaceContainerLowest = paletteColor("#0C0E11")
		p.SurfaceContainerLow = paletteColor("#191C20")
		p.SurfaceContainer = paletteColor("#1D2024")
		p.SurfaceContainerHigh = paletteColor("#272A2E")
		p.SurfaceContainerHighest = paletteColor("#323539")
		p.OnSurface = paletteColor("#E2E2E9")
		p.OnSurfaceVariant = paletteColor("#C0C8CF")
		p.Outline, p.OutlineVariant = paletteColor("#8A9299"), paletteColor("#40484F")
		p.Error, p.OnError, p.ErrorContainer, p.OnErrorContainer = paletteColor("#FFB4AB"), paletteColor("#690005"), paletteColor("#93000A"), paletteColor("#FFDAD6")
		p.Warning, p.Success = paletteColor("#FFB95D"), paletteColor("#76DD8A")
		p.Shadow = style.RGBA(0, 0, 0, 0.40)
	} else {
		p.Secondary = paletteColor("#535F70")
		p.OnSecondary = paletteColor("#FFFFFF")
		p.Tertiary = paletteColor("#6B5778")
		p.OnTertiary = paletteColor("#FFFFFF")
		p.TertiaryContainer = paletteColor("#F2DAFF")
		p.OnTertiaryContainer = paletteColor("#251431")
		p.Background = paletteColor("#FFFFFF")
		p.SurfaceContainerLowest = paletteColor("#FFFFFF")
		p.SurfaceContainerLow = paletteColor("#F0F4F9")
		p.SurfaceContainer = paletteColor("#E4E8EE")
		p.SurfaceContainerHigh = paletteColor("#DEE3E8")
		p.SurfaceContainerHighest = paletteColor("#D8DCE2")
		p.OnSurface = paletteColor("#191C20")
		p.OnSurfaceVariant = paletteColor("#40484F")
		p.Outline, p.OutlineVariant = paletteColor("#70787F"), paletteColor("#C0C8CF")
		p.Error, p.OnError, p.ErrorContainer, p.OnErrorContainer = paletteColor("#BA1A1A"), paletteColor("#FFFFFF"), paletteColor("#FFDAD6"), paletteColor("#410002")
		p.Warning, p.Success = paletteColor("#805600"), paletteColor("#146C2E")
		p.Shadow = style.RGBA(0, 0, 0, 0.18)
	}
	p.Surface = p.SurfaceContainer
	p.Hover = style.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.08)
	p.Pressed = style.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.10)
	return p
}

func canonicalLightPalette() visualPalette {
	p := generatedPalette(paletteColor("#0061A4"), paletteColor("#D1E4FF"), paletteColor("#D7E3F7"), false)
	p.OnPrimary, p.OnPrimaryContainer, p.OnSecondaryContainer = paletteColor("#FFFFFF"), paletteColor("#001D36"), paletteColor("#101C2B")
	p.ShellSurface = paletteColor("#CCE9FF")
	return p
}

func canonicalDarkPalette() visualPalette {
	p := generatedPalette(paletteColor("#9ECAFF"), paletteColor("#00497D"), paletteColor("#3B4858"), true)
	p.OnPrimary, p.OnPrimaryContainer, p.OnSecondaryContainer = paletteColor("#003258"), paletteColor("#D1E4FF"), paletteColor("#D7E3F7")
	p.ShellSurface = paletteColor("#111318")
	return p
}

// SeedFromArtwork computes a deterministic saturation-prioritised average seed
// from album artwork pixels so vivid album covers drive rich Monet palettes
// while preserving exact RGB averaging for solid colours and fallback handling.
func SeedFromArtwork(pixels []color.Color, fallback style.Color) style.Color {
	if len(pixels) == 0 {
		return fallback
	}
	var r, g, b, weight float64
	for _, px := range pixels {
		pr, pg, pb, a := px.RGBA()
		if a == 0 {
			continue
		}
		alpha := float64(a) / 65535
		rawR, rawG, rawB := float64(pr)/float64(a), float64(pg)/float64(a), float64(pb)/float64(a)
		sr := uint8(clamp(math.Round(rawR*255), 0, 255))
		sg := uint8(clamp(math.Round(rawG*255), 0, 255))
		sb := uint8(clamp(math.Round(rawB*255), 0, 255))
		maxC := math.Max(rawR, math.Max(rawG, rawB))
		minC := math.Min(rawR, math.Min(rawG, rawB))
		sat := maxC - minC
		// Slight preference for chromatic pixels (while never discarding greys).
		w := alpha * (0.35 + sat*2.2)
		r += srgbLinear(sr) * w
		g += srgbLinear(sg) * w
		b += srgbLinear(sb) * w
		weight += w
	}
	if weight == 0 {
		return fallback
	}
	return style.RGB(linearSRGB(r/weight), linearSRGB(g/weight), linearSRGB(b/weight))
}
