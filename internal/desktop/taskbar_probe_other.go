//go:build !windows

package desktop

type TaskbarRegion struct {
	X, Y, Width, Height int
}

func ProbeTaskbarRegion(position string, maxW, leftMargin, rightMargin int) (TaskbarRegion, bool) {
	return TaskbarRegion{}, false
}
