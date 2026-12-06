//go:build !windows

package probe

func isWindowsReset(error) bool { return false }
