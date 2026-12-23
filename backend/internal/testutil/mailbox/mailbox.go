// Package mailbox is the mail server of a test: it keeps what would have been
// sent and never opens a connection.
package mailbox

import (
	"context"
	"slices"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/email"
)

// Box collects messages. The zero value accepts every message.
type Box struct {
	mu   sync.Mutex
	sent []email.Message
	fail func(email.Message) error
	off  bool
}

// Off makes the box behave like a server without email set up.
func (b *Box) Off(off bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.off = off
}

// Fail makes sends return what fail returns; nil accepts them again.
func (b *Box) Fail(fail func(email.Message) error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fail = fail
}

// Available reports whether email is set up.
func (b *Box) Available() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.off
}

// SendMessage keeps message.
func (b *Box) SendMessage(_ context.Context, message email.Message) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.off {
		return "", email.ErrNotConfigured
	}
	if b.fail != nil {
		if err := b.fail(message); err != nil {
			return "", err
		}
	}
	b.sent = append(b.sent, message)
	return "test-message", nil
}

// Sent returns the messages sent so far.
func (b *Box) Sent() []email.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.sent)
}

// To returns the messages sent to address.
func (b *Box) To(address string) []email.Message {
	var out []email.Message
	for _, m := range b.Sent() {
		if slices.Contains(m.To, address) {
			out = append(out, m)
		}
	}
	return out
}
