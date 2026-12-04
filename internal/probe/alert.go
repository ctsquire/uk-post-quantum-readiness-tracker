package probe

import (
	"errors"
	"net"
	"reflect"
	"strconv"
)

// A TLS alert is a short message one side sends to say why it is ending the
// handshake. It carries a single number. The names below are the ones in the
// IANA "TLS Alerts" registry
// (https://www.iana.org/assignments/tls-parameters/tls-parameters.xhtml#tls-parameters-6),
// so a reader of the raw data can look any of them up.
var alertNames = map[uint8]string{
	0:   "close_notify",
	10:  "unexpected_message",
	20:  "bad_record_mac",
	21:  "decryption_failed",
	22:  "record_overflow",
	30:  "decompression_failure",
	40:  "handshake_failure",
	41:  "no_certificate",
	42:  "bad_certificate",
	43:  "unsupported_certificate",
	44:  "certificate_revoked",
	45:  "certificate_expired",
	46:  "certificate_unknown",
	47:  "illegal_parameter",
	48:  "unknown_ca",
	49:  "access_denied",
	50:  "decode_error",
	51:  "decrypt_error",
	60:  "export_restriction",
	70:  "protocol_version",
	71:  "insufficient_security",
	80:  "internal_error",
	86:  "inappropriate_fallback",
	90:  "user_canceled",
	100: "no_renegotiation",
	109: "missing_extension",
	110: "unsupported_extension",
	111: "certificate_unobtainable",
	112: "unrecognized_name", //nolint:misspell // official IANA alert name, US spelling
	113: "bad_certificate_status_response",
	114: "bad_certificate_hash_value",
	115: "unknown_psk_identity",
	116: "certificate_required",
	120: "no_application_protocol",
	121: "ech_required",
}

// AlertName returns the IANA name for alert number code, or
// "unassigned_<code>" for a number the registry does not list.
func AlertName(code uint8) string {
	if n, ok := alertNames[code]; ok {
		return n
	}
	return "unassigned_" + strconv.Itoa(int(code))
}

// RemoteAlert returns the name of the TLS alert the server sent, if err
// records one, or "" if it does not.
//
// Go's crypto/tls reports an alert received from the server as a
// *net.OpError with Op "remote error", whose Err is an unexported one-byte
// type holding the alert number. We read that number by its kind rather than
// by parsing the error text, which Go words differently for different
// alerts. If a future Go release changes this, RemoteAlert returns "" and
// assess treats the refusal as unknown, which is the safe direction. The
// tests in alert_test.go check it against real handshakes.
func RemoteAlert(err error) string {
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "remote error" || op.Err == nil {
		return ""
	}
	v := reflect.ValueOf(op.Err)
	if v.Kind() != reflect.Uint8 {
		return ""
	}
	return AlertName(uint8(v.Uint())) //nolint:gosec // the kind check above guarantees the value fits in a byte
}
