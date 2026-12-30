//go:build !windows

package sources

func wnetConnect(_, _, _ string) error { return ErrSMBUnsupported }
func wnetDisconnect(_ string) error    { return ErrSMBUnsupported }
