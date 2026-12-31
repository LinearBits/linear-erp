package email

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Allowance counts what a workspace sends from the installation's own address.
type Allowance interface {
	// Take counts mails that are about to leave and returns a *Refusal when
	// the workspace may not send that many more now.
	Take(ctx context.Context, mails int) error
	// GiveBack takes back what Take counted for a mail that did not leave.
	GiveBack(ctx context.Context, mails int)
}

// Refusal is why the installation does not send a workspace's mail from its
// own address, in words for the sender.
type Refusal struct {
	Reason string
	// Again is when the same mail may go, zero when never.
	Again time.Time
}

func (r *Refusal) Error() string { return r.Reason }

// WithSharedRules holds what workspaces send from the installation's address to
// allowance, and keeps sender names that contain one of reserved out of it. It
// is called once, before anything is sent. A company's own mail server is not
// held to either.
func (s *Service) WithSharedRules(allowance Allowance, reserved []string) *Service {
	s.allowance = allowance
	s.reserved = nil
	for _, name := range reserved {
		if plain := plainName(name); plain != "" {
			s.reserved = append(s.reserved, reservedName{plain: plain, shown: strings.TrimSpace(name)})
		}
	}
	return s
}

type reservedName struct{ plain, shown string }

// checkName refuses a sender name that passes for the installation's.
func (s *Service) checkName(sender string) error {
	plain := plainName(sender)
	for _, name := range s.reserved {
		if strings.Contains(plain, name.plain) {
			return &Refusal{Reason: fmt.Sprintf(
				"Mail from the shared address cannot be sent under a name with %q in it. Change the company's name, or set up its own mail server in Settings, Company email.", name.shown)}
		}
	}
	return nil
}

// throughShared runs send, which sends message from the installation's address,
// as the rules of WithSharedRules allow.
func (s *Service) throughShared(ctx context.Context, message Message, send func() error) error {
	if err := s.checkName(message.FromName); err != nil {
		return err
	}
	if s.allowance == nil {
		return send()
	}
	type dayAllowance interface {
		TakeDay(ctx context.Context, mails int) (time.Time, error)
		GiveBackDay(ctx context.Context, day time.Time, mails int)
	}
	mails := len(message.recipients())
	var chargedDay time.Time
	var takeErr error
	if da, ok := s.allowance.(dayAllowance); ok {
		chargedDay, takeErr = da.TakeDay(ctx, mails)
	} else {
		takeErr = s.allowance.Take(ctx, mails)
	}
	if takeErr != nil {
		return takeErr
	}
	err := send()
	if err != nil {
		if da, ok := s.allowance.(dayAllowance); ok && !chargedDay.IsZero() {
			da.GiveBackDay(context.WithoutCancel(ctx), chargedDay, mails)
		} else {
			s.allowance.GiveBack(context.WithoutCancel(ctx), mails)
		}
	}
	return err
}

// DeliveryFailed is the answer to a person whose mail did not leave: the
// reason when it is one they can do something about.
func DeliveryFailed(err error) error {
	var refusal *Refusal
	if errors.As(err, &refusal) {
		refused := apperr.Conflict(refusal.Reason)
		refused.Err = err
		return refused
	}
	return apperr.Internal("email delivery failed", err)
}

// lookAlikes are letters and digits that read as a Latin letter in a name.
var lookAlikes = map[rune]rune{
	'0': 'o', '1': 'l', '3': 'e', '5': 's', '|': 'l', '!': 'i',
	'а': 'a', 'в': 'b', 'с': 'c', 'е': 'e', 'н': 'h', 'і': 'i', 'к': 'k', 'м': 'm', 'о': 'o', 'р': 'p', 'ѕ': 's', 'т': 't', 'у': 'y', 'х': 'x',
	'α': 'a', 'β': 'b', 'ε': 'e', 'ι': 'i', 'ν': 'n', 'ο': 'o', 'ρ': 'p', 'τ': 't', 'ı': 'i', 'ɩ': 'i',
}

// plainName is a name as a hurried reader takes it in: without case, accents,
// spaces and signs, and with look-alike letters as the ones they pass for. An
// l and an i are one letter here.
func plainName(name string) string {
	var out strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(norm.NFKC.String(name))) {
		if letter, known := lookAlikes[r]; known {
			r = letter
		}
		if r == 'l' {
			r = 'i'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}
