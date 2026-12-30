package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Material 3 Expressive motion language — 1:1 parity with Project-Carminium/web/style.css:
//   --md-sys-motion-spring-fast-spatial:    350ms cubic-bezier(0.42, 1.67, 0.21, 0.90)
//   --md-sys-motion-spring-default-spatial: 500ms cubic-bezier(0.38, 1.21, 0.22, 1.00)
//   --md-sys-motion-spring-slow-spatial:    650ms cubic-bezier(0.39, 1.29, 0.35, 0.98)
//   --md-sys-motion-spring-fast-effects:    150ms cubic-bezier(0.31, 0.94, 0.34, 1.00)
//   --md-sys-motion-spring-default-effects: 200ms cubic-bezier(0.34, 0.80, 0.34, 1.00)
//   --md-sys-motion-spring-slow-effects:    300ms cubic-bezier(0.34, 0.88, 0.34, 1.00)
//   --ease-standard / emphasized:           cubic-bezier(0.20, 0.00, 0.00, 1.00)
//   --ease-decel:                           cubic-bezier(0.05, 0.70, 0.10, 1.00)
//   --ease-accel:                           cubic-bezier(0.30, 0.00, 0.80, 0.15)
var (
	easeEmphasized      = ui.CubicBezier(0.20, 0.00, 0.00, 1.00)
	easeEmphasizedDecel = ui.CubicBezier(0.05, 0.70, 0.10, 1.00)
	easeEmphasizedAccel = ui.CubicBezier(0.30, 0.00, 0.80, 0.15)
	easeEffectsFast     = ui.CubicBezier(0.31, 0.94, 0.34, 1.00)
	easeEffectsDefault  = ui.CubicBezier(0.34, 0.80, 0.34, 1.00)
	easeEffectsSlow     = ui.CubicBezier(0.34, 0.88, 0.34, 1.00)
	easePivot           = ui.CubicBezier(0.25, 0.10, 0.25, 1.00)

	// Exact M3E spring & effects animation presets matching Project-Carminium/web/style.css
	animSpatialFast = ui.Animation{
		Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: 0.22},
	}
	animSpatialDefault = ui.Animation{
		Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.14},
	}
	animSpatialSlow = ui.Animation{
		Spring: ui.SpringOptions{Duration: 650 * time.Millisecond, Bounce: 0.12},
	}
	animSpatialGentle = ui.Animation{
		Duration: 250 * time.Millisecond,
		Ease:     easeEmphasized,
	}
	animEffectsFast = ui.Animation{
		Duration: 150 * time.Millisecond,
		Ease:     easeEffectsFast,
	}
	animEffectsDefault = ui.Animation{
		Duration: 200 * time.Millisecond,
		Ease:     easeEffectsDefault,
	}
	animEffectsSlow = ui.Animation{
		Duration: 300 * time.Millisecond,
		Ease:     easeEffectsSlow,
	}
	animThemeColor = ui.Animation{
		Duration: 250 * time.Millisecond,
		Ease:     easeEmphasized,
	}
	animSwitchSpring = ui.Animation{
		Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: 0.22},
	}

	// Reusable *ui.Transition definitions (allocated once at package level)
	trButtonMorph = &ui.Transition{
		Animation: animSpatialFast,
		Colors:    true,
		Radius:    true,
		Pose:      true,
		Shadow:    true,
	}
	trControlFast = &ui.Transition{
		Animation: animEffectsFast,
		Colors:    true,
		Opacity:   true,
		Radius:    true,
		Pose:      true,
	}
	trSegRowMorph = &ui.Transition{
		Animation: animSpatialFast,
		Colors:    true,
		Radius:    true,
		Pose:      true,
	}
	trTitlebarBtn = &ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: easeEmphasized},
		Colors:    true,
		Opacity:   true,
	}
	trPivotTab = &ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: easePivot},
		Colors:    true,
		Radius:    true,
	}
	trCardHover = &ui.Transition{
		Animation: animSpatialDefault,
		Colors:    true,
		Radius:    true,
		Pose:      true,
		Shadow:    true,
	}
	trThemeSurface = &ui.Transition{
		Animation: animThemeColor,
		Colors:    true,
		Opacity:   true,
	}
	trNavIndicator = &ui.Transition{
		Animation: animSpatialFast,
		Colors:    true,
		Radius:    true,
		Pose:      true,
		Opacity:   true,
	}
	trPlayPill = &ui.Transition{
		Animation: animSpatialFast,
		Colors:    true,
		Radius:    true,
		Pose:      true,
	}
	trLyricLine = &ui.Transition{
		Animation: animThemeColor,
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	}

	// Page route transition (.page-enter 500ms spatial-default / .page-exit 150ms accel)
	trPageRoute = &ui.Transition{
		Animation:    animSpatialDefault,
		Opacity:      true,
		Pose:         true,
		AfterExits:   true,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}
	// Settings sub-section transition (crisp 250ms decel / 150ms accel matching .settings-view-enter-right)
	trSettingsSection = &ui.Transition{
		Animation:    ui.Animation{Duration: 250 * time.Millisecond, Ease: easeEmphasizedDecel},
		Opacity:      true,
		Pose:         true,
		AfterExits:   true,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}
	// Fullscreen Now Playing content mode switch (200ms decel / 120ms accel)
	trNPContentSwitch = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: easeEmphasizedDecel},
		Opacity:      true,
		Pose:         true,
		AfterExits:   true,
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}
	// Bottom mini-player (.mini-slide-up 220ms decel / .mini-slide-down 120ms accel + blur 5/4)
	trMiniPlayer = &ui.Transition{
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: easeEmphasizedDecel},
		Opacity:      true,
		Pose:         true,
		Colors:       true,
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}
	// Right-side Now Playing pane (.np-slide-in 200ms decel / .np-slide-out 120ms accel + blur 10/8)
	trNowPlayingPane = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: easeEmphasizedDecel},
		Opacity:      true,
		Pose:         true,
		Colors:       true,
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}
	// Fullscreen Now Playing (.fs-expand 300ms decel / .fs-shrink 300ms decel + blur 6/5)
	trFullscreenOverlay = &ui.Transition{
		Animation:    ui.Animation{Duration: 300 * time.Millisecond, Ease: easeEmphasizedDecel},
		Opacity:      true,
		Pose:         true,
		Colors:       true,
		ExitDuration: 300 * time.Millisecond,
		ExitEase:     easeEmphasizedDecel,
	}
	// Popover & Dropdown menus (350ms spatial-fast in, 140ms accel out, flip aware)
	trPopoverMenu = &ui.Transition{
		Animation:    animSpatialFast,
		Opacity:      true,
		Pose:         true,
		Flip:         true,
		ExitDuration: 140 * time.Millisecond,
		ExitEase:     easeEmphasizedAccel,
	}

	// Precomposed style attrs matching Project-Carminium/web/style.css keyframes 1:1
	motionPageStyle = s.Of(
		ui.Animate(trPageRoute),
		s.Enter(s.Y(24), s.Scale(0.98), s.Opacity(0)),
		s.Exit(s.Y(-16), s.Scale(0.99), s.Opacity(0)),
	)
	motionSettingsSectionStyle = s.Of(
		ui.Animate(trSettingsSection),
		s.Enter(s.X(36), s.Opacity(0), s.Blur(5)),
		s.Exit(s.X(-24), s.Opacity(0), s.Blur(4)),
	)
	motionNPContentStyle = s.Of(
		ui.Animate(trNPContentSwitch),
		s.Enter(s.Y(14), s.Opacity(0)),
		s.Exit(s.Y(-10), s.Opacity(0)),
	)
	motionMiniPlayerStyle = s.Of(
		ui.Animate(trMiniPlayer),
		s.Enter(s.Y(100), s.Opacity(0), s.Blur(5)),
		s.Exit(s.Y(100), s.Opacity(0), s.Blur(4)),
	)
	motionNowPlayingPaneStyle = s.Of(
		ui.Animate(trNowPlayingPane),
		s.Enter(s.X(340), s.Opacity(0), s.Blur(10)),
		s.Exit(s.X(340), s.Opacity(0), s.Blur(8)),
	)
	motionFullscreenStyle = s.Of(
		ui.Animate(trFullscreenOverlay),
		s.Enter(s.Scale(0.92), s.Opacity(0.4), s.Blur(6)),
		s.Exit(s.Scale(0.95), s.Opacity(0), s.Blur(5)),
	)
	motionPopoverStyle = s.Of(
		ui.Animate(trPopoverMenu),
		s.Enter(s.Y(-8), s.Scale(0.96), s.Opacity(0)),
		s.Exit(s.Y(-4), s.Scale(0.97), s.Opacity(0)),
	)
	// Matches .album-card: hover translateY(-4px), active translateY(-1px) scale(0.98)
	motionCardInteractive = s.Of(
		ui.Animate(trCardHover),
		s.Hover(s.Y(-4), s.Shadow(m3CardShadow)),
		s.Pressed(s.Y(-1), s.Scale(0.98)),
	)
)
