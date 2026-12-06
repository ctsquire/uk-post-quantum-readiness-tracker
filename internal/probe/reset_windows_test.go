package probe

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestWindowsConnectionResetDuringHandshake(t *testing.T) {
	err := fmt.Errorf("read: %w", syscall.Errno(10054)) // WSAECONNRESET
	if got, _ := Classify(err); got != result.OutcomeClosed {
		t.Fatalf("reset: got %s, want closed", got)
	}
	if got, _ := Classify(errDial{err}); got != result.OutcomeError {
		t.Fatalf("dial reset: got %s, want error", got)
	}
	if got, _ := Classify(errPreamble{err}); got != result.OutcomeError {
		t.Fatalf("preamble reset: got %s, want error", got)
	}
}
