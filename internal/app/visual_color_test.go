package app

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestMaterialSchemeCanonicalBlue(t *testing.T) {
	light := MaterialScheme(style.Hex("#0061A4"), false, ColorSpec2021, "tonal_spot")
	if got := light.Primary; got.R != 0x00 || got.G != 0x61 || got.B != 0xA4 {
		t.Fatalf("light primary = %#v, want #0061A4", got)
	}
	if got := light.PrimaryContainer; got != style.Hex("#D1E4FF") {
		t.Fatalf("light primary container = %#v, want #D1E4FF", got)
	}
	if light.Background != light.SurfaceContainerLowest || light.Surface != light.SurfaceContainer {
		t.Fatal("light surface aliases are not populated")
	}

	dark := MaterialScheme(style.Hex("#0061A4"), true, ColorSpec2021, "tonal_spot")
	if dark.Primary != style.Hex("#9ECAFF") || dark.PrimaryContainer != style.Hex("#00497D") {
		t.Fatalf("dark primary tokens = %#v/%#v", dark.Primary, dark.PrimaryContainer)
	}
	if dark.OnPrimary != style.Hex("#003258") {
		t.Fatalf("dark on-primary = %#v, want #003258", dark.OnPrimary)
	}
}

func TestMaterialSchemeInvalidInputsAreDeterministic(t *testing.T) {
	seed := style.Hex("#8A4FFF")
	got := MaterialScheme(seed, false, ColorSpec("invalid"), "invalid")
	want := MaterialScheme(seed, false, ColorSpec2021, "tonal_spot")
	if got.Primary != want.Primary || got.PrimaryContainer != want.PrimaryContainer || got.SecondaryContainer != want.SecondaryContainer {
		t.Fatal("invalid color spec/scheme did not normalize to deterministic defaults")
	}
}

func TestSeedFromArtworkFallbackAndOpaquePixel(t *testing.T) {
	fallback := style.RGBA(12, 34, 56, 0.4)
	if got := SeedFromArtwork(nil, fallback); got.R != fallback.R || got.G != fallback.G || got.B != fallback.B || got.A != fallback.A || got.IsSet() != fallback.IsSet() {
		t.Fatal("empty artwork did not preserve fallback")
	}
	transparent := []color.Color{color.RGBA{R: 255, G: 0, B: 0, A: 0}}
	if got := SeedFromArtwork(transparent, fallback); got.R != fallback.R || got.G != fallback.G || got.B != fallback.B || got.A != fallback.A {
		t.Fatal("fully transparent artwork did not preserve fallback")
	}
	red := SeedFromArtwork([]color.Color{color.RGBA{R: 255, G: 0, B: 0, A: 255}}, fallback)
	if red.R < 254 || red.G != 0 || red.B != 0 || red.A != 255 {
		t.Fatalf("opaque artwork seed = %#v, want red", red)
	}
}
