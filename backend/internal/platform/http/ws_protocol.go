package http

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// LooksLikeJWT reports whether s has three long dot-separated segments.
// Short segments are rejected so dotted protocol names are not treated as tokens.
func LooksLikeJWT(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if len(p) < 8 {
			return false
		}
	}
	return true
}

// LooksLikeWSTicket reports a 32-byte hex ticket from IssueWSTicket.
func LooksLikeWSTicket(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// CredentialFromProtocols returns the first protocol value that is a JWT or a
// one-time WebSocket ticket. Quoted values are unquoted.
func CredentialFromProtocols(header string) string {
	for _, p := range strings.Split(header, ",") {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if LooksLikeJWT(p) || LooksLikeWSTicket(p) {
			return p
		}
	}
	return ""
}

// JWTFromProtocols returns the first WebSocket protocol value that looks like a
// JWT. Values are trimmed only; quoted tokens stay quoted so callers that strip
// quotes keep that rule themselves.
func JWTFromProtocols(header string) string {
	for _, p := range strings.Split(header, ",") {
		p = strings.TrimSpace(p)
		if LooksLikeJWT(p) {
			return p
		}
	}
	return ""
}

type hijackableWriter struct{ http.ResponseWriter }

func (w hijackableWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("%w (response writers: %s)", err, writerChain(w.ResponseWriter))
	}
	return conn, rw, nil
}

func writerChain(w http.ResponseWriter) string {
	names := make([]string, 0, 4)
	for range 16 {
		names = append(names, fmt.Sprintf("%T", w))
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	return strings.Join(names, " > ")
}

// UpgradeWriter returns w as an http.Hijacker for a WebSocket upgrade. Response
// wrappers in the host's middleware chain expose the connection only through
// Unwrap, which the upgrader's type assertion does not follow.
func UpgradeWriter(w http.ResponseWriter) http.ResponseWriter {
	if _, ok := w.(http.Hijacker); ok {
		return w
	}
	return hijackableWriter{w}
}
