package probe

import (
	"errors"
	"syscall"
)

// WSAECONNRESET is distinct from Go's portable syscall.ECONNRESET on Windows.
func isWindowsReset(err error) bool { return errors.Is(err, syscall.WSAECONNRESET) }
