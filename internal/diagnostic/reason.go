// Package diagnostic describes connection failures without publishing the
// addresses, URLs or server replies embedded in library errors.
package diagnostic

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
)

// These phrases are both the wire values and the labels shown to readers.
const (
	Timeout         = "connection timed out"
	Cancelled       = "operation cancelled"
	Refused         = "connection refused"
	Reset           = "connection reset"
	Closed          = "connection closed"
	DNS             = "DNS lookup failed"
	NoAddress       = "no address available"
	NoPublicAddress = "no eligible public IP address"
	NoMX            = "no MX records"
	Port25          = "port 25 is blocked where this scan ran"
	Connect         = "could not connect"
	HTTP            = "HTTP request failed"
	SMTP            = "SMTP greeting or negotiation failed"
	NoSTARTTLS      = "server does not offer STARTTLS"
	Alert           = "TLS alert"
	// Older readers recognise this wording as an explicit version refusal.
	Version       = "server selected unsupported protocol version"
	Negotiation   = "TLS negotiation refused"
	Handshake     = "TLS handshake failed"
	NonTLS        = "invalid TLS record"
	NetworkRecord = "network ownership record unavailable"
)

// These errors identify which SMTP reply budget ended the conversation.
var (
	ErrSMTPLineLimit  = errors.New("SMTP reply line exceeds 512 bytes")
	ErrSMTPReplyLimit = errors.New("SMTP reply exceeds 16 KiB")
)

// FromError uses the underlying error before falling back to the operation
// that failed. Callers provide one of the fixed phrases above.
func FromError(err error, fallback string) string {
	var ne net.Error
	switch {
	case errors.Is(err, ErrSMTPLineLimit):
		return ErrSMTPLineLimit.Error()
	case errors.Is(err, ErrSMTPReplyLimit):
		return ErrSMTPReplyLimit.Error()
	case errors.Is(err, context.Canceled):
		return Cancelled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return Timeout
	case errors.Is(err, syscall.ECONNREFUSED), isWindowsRefused(err):
		return Refused
	case errors.Is(err, syscall.ECONNRESET), isWindowsReset(err):
		return Reset
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.EPIPE):
		return Closed
	}
	return fallback
}

// ForDisplay also accepts free-form errors from older runs. Only recognised
// phrases leave this function, even when a historic message includes a URL.
func ForDisplay(message, fallback string) string {
	switch message {
	case Timeout, Cancelled, Refused, Reset, Closed, DNS, NoAddress, NoPublicAddress, NoMX, Port25,
		Connect, HTTP, SMTP, NoSTARTTLS, Alert, Version, Negotiation, Handshake, NonTLS, NetworkRecord,
		ErrSMTPLineLimit.Error(), ErrSMTPReplyLimit.Error():
		return message
	}
	switch {
	case strings.HasSuffix(message, "i/o timeout"), strings.HasSuffix(message, "deadline exceeded"):
		return Timeout
	case strings.HasSuffix(message, "context canceled"):
		return Cancelled
	case strings.HasSuffix(message, "connection refused"):
		return Refused
	case strings.HasSuffix(message, "connection reset by peer"):
		return Reset
	case message == "before TLS: "+NoSTARTTLS:
		return NoSTARTTLS
	case strings.HasPrefix(message, "before TLS: "), strings.HasPrefix(message, "banner: "), strings.HasPrefix(message, "ehlo: "):
		return SMTP
	case strings.HasPrefix(message, "connect: "):
		return Connect
	case strings.HasPrefix(message, "no address:"):
		return NoAddress
	case strings.HasPrefix(message, "MX lookup:"):
		return DNS
	}
	return fallback
}
