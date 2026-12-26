package online

import (
	"context"
	"slices"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// MessagesRequest asks for the emails and texts sent about one online order.
type MessagesRequest struct {
	RegisterID string `json:"register_id"`
	OrderID    string `json:"order_id"`
}

// OrderMessages lists every email and text written about an online order,
// newest first, with recipient addresses redacted according to caller rights.
type OrderMessages struct {
	On       bool                 `json:"on"`
	To       string               `json:"to"`
	Messages []mailqueue.Delivery `json:"messages"`
	TextsOn  bool                 `json:"texts_on"`
	TextTo   string               `json:"text_to"`
	Texts    []textqueue.Delivery `json:"texts"`
}

// Messages returns the emails and texts written for an order visible to the
// caller's till or branches.
func (s *Service) Messages(ctx context.Context, req MessagesRequest) (*OrderMessages, error) {
	if strings.TrimSpace(req.OrderID) == "" {
		return nil, apperr.Validation("order_id is required")
	}
	var allowedBranches []string
	branchLimited := false
	if strings.TrimSpace(req.RegisterID) != "" {
		branch, err := s.branchOf(ctx, req.RegisterID)
		if err != nil {
			return nil, err
		}
		allowedBranches = []string{branch}
		branchLimited = true
	} else if ids, limited := plugincaps.StrictBranchLimit(ctx, s.auth, pluginID, plugincaps.ActionView); limited {
		allowedBranches = ids
		branchLimited = true
	}
	o, err := s.load(ctx, req.OrderID, false)
	if err != nil {
		return nil, err
	}
	if branchLimited && o.warehouseID != "" && !slices.Contains(allowedBranches, o.warehouseID) {
		return nil, errOrderGone
	}
	emailsOn, textsOn, err := s.channels(ctx)
	if err != nil {
		return nil, err
	}
	c, err := s.contactOf(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	var toEmail, toPhone string
	if c != nil {
		toEmail, toPhone = c.email, c.phone
	}
	sent, err := s.deps.Mail.ForRecord(ctx, orderEntity, o.ID)
	if err != nil {
		return nil, err
	}
	texts, err := s.deps.Texts.ForRecord(ctx, orderEntity, o.ID)
	if err != nil {
		return nil, err
	}
	if sent == nil {
		sent = []mailqueue.Delivery{}
	}
	if texts == nil {
		texts = []textqueue.Delivery{}
	}
	out := &OrderMessages{
		On:       emailsOn,
		To:       plugincaps.ShownCustomerEmail(ctx, s.auth, toEmail),
		Messages: sent,
		TextsOn:  textsOn,
		TextTo:   plugincaps.ShownCustomerPhone(ctx, s.auth, toPhone),
		Texts:    texts,
	}
	for i := range out.Messages {
		out.Messages[i].To = plugincaps.ShownCustomerEmail(ctx, s.auth, out.Messages[i].To)
	}
	for i := range out.Texts {
		out.Texts[i].To = plugincaps.ShownCustomerPhone(ctx, s.auth, out.Texts[i].To)
	}
	return out, nil
}
