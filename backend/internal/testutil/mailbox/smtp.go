package mailbox

import (
	"bufio"
	"encoding/base64"
	"net"
	"strings"
	"sync"
	"testing"
)

// Server is a mail server on this machine that keeps what it is sent. It takes
// one user name and password.
type Server struct {
	Port int

	mu       sync.Mutex
	password string
	refuse   string
	messages []Received
}

// Received is one mail as it came over the wire.
type Received struct {
	From, To, Data string
}

// Serve starts a server for the length of the test.
func Serve(t *testing.T, password string) *Server {
	t.Helper()
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for mail: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	s := &Server{Port: listener.Addr().(*net.TCPAddr).Port, password: password}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.talk(conn)
		}
	}()
	return s
}

// SetPassword changes the password the server takes.
func (s *Server) SetPassword(password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.password = password
}

// Refuse makes the server turn away mail to address for good; "" stops it.
func (s *Server) Refuse(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = address
}

// Received returns the mails taken so far.
func (s *Server) Received() []Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Received(nil), s.messages...)
}

func (s *Server) talk(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	reply("220 test ESMTP")
	var mail Received
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		command := strings.TrimSpace(line)
		upper := strings.ToUpper(command)
		s.mu.Lock()
		password, refuse := s.password, s.refuse
		s.mu.Unlock()
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			reply("250-test")
			reply("250 AUTH PLAIN")
		case strings.HasPrefix(upper, "AUTH PLAIN "):
			raw, _ := base64.StdEncoding.DecodeString(command[len("AUTH PLAIN "):])
			if parts := strings.Split(string(raw), "\x00"); len(parts) == 3 && parts[2] == password {
				reply("235 ok")
			} else {
				reply("535 5.7.8 user name and password not accepted")
			}
		case strings.HasPrefix(upper, "MAIL FROM:"):
			mail = Received{From: address(command[len("MAIL FROM:"):])}
			reply("250 ok")
		case strings.HasPrefix(upper, "RCPT TO:"):
			mail.To = address(command[len("RCPT TO:"):])
			if refuse != "" && mail.To == refuse {
				reply("550 no such mailbox")
				continue
			}
			reply("250 ok")
		case upper == "DATA":
			reply("354 go ahead")
			var data strings.Builder
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimSpace(line) == "." {
					break
				}
				data.WriteString(line)
			}
			mail.Data = data.String()
			s.mu.Lock()
			s.messages = append(s.messages, mail)
			s.mu.Unlock()
			reply("250 kept")
		case upper == "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func address(raw string) string {
	start, end := strings.Index(raw, "<"), strings.Index(raw, ">")
	if start < 0 || end < start {
		return strings.TrimSpace(raw)
	}
	return raw[start+1 : end]
}
