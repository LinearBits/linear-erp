package mailqueue

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Company is how a company signs its mail.
type Company struct {
	Name     string
	Email    string
	Phone    string
	Address  string
	Location *time.Location
}

// LoadCompany reads the company a mail is from.
func LoadCompany(ctx context.Context, reader companyday.CompanyReader, companyID string) (Company, error) {
	row, err := reader.Get(ctx, "Company", companyID)
	if err != nil {
		return Company{}, fmt.Errorf("mailqueue: read company: %w", err)
	}
	text := func(key string) string { return SingleLine(conv.AsString(row[key])) }
	address := make([]string, 0, 2)
	for _, part := range []string{text("address"), text("city")} {
		if part != "" {
			address = append(address, part)
		}
	}
	return Company{
		Name: text("name"), Email: ValidAddress(conv.AsString(row["email"])), Phone: text("phone"),
		Address: strings.Join(address, ", "), Location: companyday.LocationNamed(conv.AsString(row["timezone"])),
	}, nil
}

// Signature is the footer of the company's mail: its name, address and phone.
func (c Company) Signature() []string {
	line := make([]string, 0, 3)
	for _, part := range []string{c.Name, c.Address, c.Phone} {
		if part != "" {
			line = append(line, part)
		}
	}
	return []string{strings.Join(line, " · ")}
}

// AnswerLine says how the reader answers this mail: by replying to it when the
// company has an email address, by phone when it only has that.
func (c Company) AnswerLine() string {
	switch {
	case c.Email != "":
		return "To answer, reply to this email. It goes to " + c.Email + "."
	case c.Phone != "":
		return "This address is not read. To answer, call " + c.Name + " on " + c.Phone + "."
	default:
		return "This address is not read. To answer, contact " + c.Name + " directly."
	}
}
