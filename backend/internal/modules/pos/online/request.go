package online

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// LineRequest is what a guest puts in the basket. It carries no price.
type LineRequest struct {
	ProductID string   `json:"product_id"`
	VariantID string   `json:"variant_id"`
	Quantity  int      `json:"quantity"`
	OptionIDs []string `json:"option_ids"`
	Note      string   `json:"note"`
}

// QuoteRequest asks what a basket costs.
type QuoteRequest struct {
	OrderType string        `json:"order_type"`
	Lines     []LineRequest `json:"lines"`
}

// Request is what a guest sends to order.
type Request struct {
	QuoteRequest
	// Total is what the page showed. The order is refused when it costs
	// something else by now.
	Total float64 `json:"total"`
	// WantedAt is one of the page's times; empty for as soon as possible.
	WantedAt string `json:"wanted_at"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	// Email is optional: where the guest hears what becomes of the order.
	Email   string `json:"email"`
	Address string `json:"address"`
	Note    string `json:"note"`
	// RequestID is made by the page once per order, so sending the form again
	// returns the order it made.
	RequestID string `json:"request_id"`
	// Website is hidden on the page: a program fills it in, a person does not.
	Website string `json:"website"`
	// TurnstileToken is checked before taking the page lock when Turnstile is configured.
	TurnstileToken string `json:"turnstile_token"`
	// PayOnline: the guest pays by card on the page, where the page lets them
	// choose. A page that takes online payments only does not ask.
	PayOnline bool `json:"pay_online"`
}

func (r *Request) check() (*time.Time, error) {
	r.Name, r.Phone, r.RequestID = oneLine(r.Name), plainDigits(oneLine(r.Phone)), strings.TrimSpace(r.RequestID)
	r.Address, r.Note = plainText(r.Address), plainText(r.Note)
	n := len(digits(r.Phone))
	switch {
	case r.Website != "" || len(r.RequestID) < 32 || len(r.RequestID) > 64:
		return nil, errReload
	case r.Name == "" || len([]rune(r.Name)) > 100:
		return nil, apperr.Validation("Enter your name.")
	case n < 6 || n > 20 || len([]rune(r.Phone)) > 40:
		return nil, apperr.Validation("Enter your phone number.")
	case r.OrderType == possettings.OrderDelivery && (len([]rune(r.Address)) < 5 || len([]rune(r.Address)) > maxAddress):
		return nil, apperr.Validation("Enter the address to deliver to.")
	case len([]rune(r.Note)) > maxNote:
		return nil, apperr.Validation(fmt.Sprintf("Keep the note under %d characters.", maxNote))
	}
	if r.OrderType != possettings.OrderDelivery {
		r.Address = ""
	}
	if err := r.checkEmail(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(r.WantedAt) == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(r.WantedAt))
	if err != nil {
		return nil, apperr.Validation("Choose a time.")
	}
	return &at, nil
}

// digits are the plain digits of s, which is what makes two phone numbers the same.
func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// plainDigits writes the digits of any script, such as the Arabic ones, as 0 to
// 9: a phone can dial them, and one number is always counted as one.
func plainDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, set := range unicode.Digit.R16 {
			if r >= rune(set.Lo) && r <= rune(set.Hi) {
				return '0' + (r-rune(set.Lo))%10
			}
		}
		return r
	}, s)
}

// plainText is what a stranger typed without the characters that are no text:
// control characters, which the database, a printer or a log would trip over,
// and those that turn the reading direction of what follows.
func plainText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r), r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069', r == '\ufeff':
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n")))
}

func oneLine(s string) string { return strings.Join(strings.Fields(plainText(s)), " ") }
