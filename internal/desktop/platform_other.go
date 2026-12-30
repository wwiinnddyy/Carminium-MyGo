//go:build !windows

package desktop

func TaskbarIsLightTheme() bool { return false }
func SupportsAcrylic() bool     { return true }
