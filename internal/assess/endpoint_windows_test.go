package assess

import (
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestWindowsResetLeavesRetiredTLSUnknown(t *testing.T) {
	err := &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", syscall.WSAECONNRESET)}
	outcome, message := probe.Classify(err)
	r := legacyRec(result.Probe{Outcome: outcome, Error: message},
		result.Probe{Outcome: rej, Alert: "protocol_version"})
	if got := ForEndpoint(r).Legacy; got != tri.Unknown {
		t.Fatalf("retired TLS = %s after a TCP reset and successful baseline, want unknown", got)
	}
}
