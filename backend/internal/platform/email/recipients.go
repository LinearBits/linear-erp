package email

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
)

// MaxRecipients is how many people one document goes to at once.
const MaxRecipients = 10

var (
	errNoAddress        = errors.New("enter an email address")
	errAddressInvalid   = errors.New("enter valid email addresses, with a comma between them")
	errTooManyAddresses = errors.New("enter at most 10 email addresses")
)

// Addresses reads the email addresses a person typed, a comma or a semicolon
// between them, each once.
func Addresses(raw string) ([]string, error) {
	if strings.ContainsAny(raw, "\r\n") {
		return nil, errAddressInvalid
	}
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' }) {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		parsed, err := mail.ParseAddress(part)
		if err != nil {
			return nil, errAddressInvalid
		}
		if !slices.ContainsFunc(out, func(seen string) bool { return strings.EqualFold(seen, parsed.Address) }) {
			out = append(out, parsed.Address)
		}
	}
	switch {
	case len(out) == 0:
		return nil, errNoAddress
	case len(out) > MaxRecipients:
		return nil, errTooManyAddresses
	}
	return out, nil
}

// SendEach sends message to each address on its own: nobody sees who else got
// it, and one address the mail server refuses does not stop the others. It
// returns the addresses the mail went to and what failed: a failure that may
// pass, when there is one, so a caller that retries does.
func SendEach(ctx context.Context, send func(context.Context, Message) error, message Message, to []string) (reached []string, err error) {
	key := message.IdempotencyKey
	for _, address := range to {
		message.To = []string{address}
		if key != "" && len(to) > 1 {
			message.IdempotencyKey = key + "/" + address
		}
		if sendErr := send(ctx, message); sendErr != nil {
			if err == nil || !IsPermanent(sendErr) {
				err = sendErr
			}
			continue
		}
		reached = append(reached, address)
	}
	return reached, err
}
