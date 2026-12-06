package probe

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// ErrNoSTARTTLS means the mail server does not offer encryption at all.
// Unlike other preamble errors this is a definite answer, not a glitch.
var ErrNoSTARTTLS = errors.New(diagnostic.NoSTARTTLS)

// Both limits count bytes on the wire, including reply codes and CRLF.
const (
	maxSMTPLineBytes  = 512 // RFC 5321 reply line limit
	maxSMTPReplyBytes = 16 << 10
)

// SMTPPreamble returns a Preamble that greets a mail server and asks it to
// switch to TLS (the STARTTLS command), the same way every sending mail
// server does. heloName is the name we introduce ourselves with. The first
// conversation's banner and STARTTLS offer are written to info.
func SMTPPreamble(heloName string, info *result.SMTP) Preamble {
	first := true
	return func(_ context.Context, conn net.Conn) error {
		r := bufio.NewReaderSize(conn, maxSMTPLineBytes)
		banner, err := readReply(r, 220)
		record := first
		first = false
		if err != nil {
			if record {
				info.Error = diagnostic.FromError(err, diagnostic.SMTP)
			}
			return err
		}
		if record {
			info.Banner = truncate(firstLine(banner), 200)
		}
		if _, err := fmt.Fprintf(conn, "EHLO %s\r\n", heloName); err != nil {
			if record {
				info.Error = diagnostic.FromError(err, diagnostic.SMTP)
			}
			return err
		}
		ehlo, err := readReply(r, 250)
		if err != nil {
			if record {
				info.Error = diagnostic.FromError(err, diagnostic.SMTP)
			}
			return err
		}
		offered := false
		for _, line := range strings.Split(ehlo, "\n") {
			if strings.EqualFold(strings.TrimSpace(line), "STARTTLS") {
				offered = true
			}
		}
		if record {
			info.STARTTLSOffered = offered
		}
		if !offered {
			_, _ = fmt.Fprint(conn, "QUIT\r\n")
			return ErrNoSTARTTLS
		}
		if _, err := fmt.Fprint(conn, "STARTTLS\r\n"); err != nil {
			return err
		}
		if _, err := readReply(r, 220); err != nil {
			return err
		}
		if r.Buffered() > 0 {
			return errors.New("server sent data before TLS started")
		}
		return nil
	}
}

// readReply reads one (possibly multi-line) SMTP reply and checks its code.
// It returns the reply text with codes stripped, one line per entry.
func readReply(r *bufio.Reader, want int) (string, error) {
	var lines []string
	total := 0
	for {
		raw, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) || len(raw) > maxSMTPLineBytes {
			return "", diagnostic.ErrSMTPLineLimit
		}
		total += len(raw)
		if total > maxSMTPReplyBytes {
			return "", diagnostic.ErrSMTPReplyLimit
		}
		if err != nil {
			return "", err
		}
		line := strings.TrimRight(string(raw), "\r\n")
		if len(line) < 3 {
			return "", fmt.Errorf("short reply %q", line)
		}
		var code int
		if _, err := fmt.Sscanf(line[:3], "%d", &code); err != nil {
			return "", fmt.Errorf("bad reply code %q", line[:3])
		}
		if code != want {
			return "", fmt.Errorf("unexpected reply %q", truncate(line, 120))
		}
		text := ""
		if len(line) > 4 {
			text = line[4:]
		}
		lines = append(lines, text)
		if len(line) == 3 || line[3] == ' ' {
			return strings.Join(lines, "\n"), nil
		}
		if len(lines) > 100 {
			return "", errors.New("reply too long")
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Port25Open reports whether this machine can reach a known mail server on
// port 25. Many cloud platforms block outbound port 25; when they do, every
// mail result from that machine must be "unknown", not "not ready".
// target is host:port.
func Port25Open(ctx context.Context, d Dialer, target string, timeout time.Duration) result.Port25 {
	out := result.Port25{Checked: true, Target: target}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		out.Error = diagnostic.FromError(err, diagnostic.Connect)
		return out
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if _, err := readReply(bufio.NewReaderSize(conn, maxSMTPLineBytes), 220); err != nil {
		out.Error = diagnostic.FromError(err, diagnostic.SMTP)
		return out
	}
	_, _ = fmt.Fprint(conn, "QUIT\r\n")
	out.Open = true
	return out
}
