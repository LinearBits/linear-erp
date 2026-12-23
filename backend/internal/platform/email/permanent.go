package email

import (
	"errors"
	"net/textproto"
)

// permanentError marks a send that fails the same way however often it is
// repeated.
type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

func permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err: err}
}

// Permanent marks err as a send that will never succeed; see IsPermanent.
func Permanent(err error) error { return permanent(err) }

// IsPermanent reports whether a SendMessage error is final: the address or the
// message was refused, not the connection to the mail service. A caller that
// retries stops on it.
func IsPermanent(err error) bool {
	var (
		target  permanentError
		refusal *Refusal
	)
	return errors.As(err, &target) || (errors.As(err, &refusal) && refusal.Again.IsZero())
}

// isSMTPRejection reports whether the mail server refused this mail for good:
// a 550-554 answer, as opposed to a login or connection problem.
func isSMTPRejection(err error) bool {
	var answer *textproto.Error
	return errors.As(err, &answer) && answer.Code >= 550 && answer.Code <= 554
}
