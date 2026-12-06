//go:build !windows

package diagnostic

func isWindowsReset(error) bool { return false }

func isWindowsRefused(error) bool { return false }
