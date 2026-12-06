package diagnostic

import (
	"errors"
	"syscall"
)

// WSAECONNRESET is distinct from Go's portable syscall.ECONNRESET on Windows.
func isWindowsReset(err error) bool { return errors.Is(err, syscall.WSAECONNRESET) }

// Winsock's WSAECONNREFUSED has no named constant in syscall.
func isWindowsRefused(err error) bool { return errors.Is(err, syscall.Errno(10061)) }
