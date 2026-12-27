package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// ruleObjectionsField is where raw_payload keeps what rules of the company
	// say against a sale or a return that had taken place when they were asked.
	ruleObjectionsField = "rule_objections"
	// RuleObjectionNotification is the type of the notice about one.
	RuleObjectionNotification = "rule_objection"
	// maxObjectionReaders bounds how many people one notice goes to.
	maxObjectionReaders = 25
)

// keepObjection takes down what a rule of the company refuses instead of
// passing it on, for a change that has taken place outside already. kept is nil
// for one that can still be refused. An error that names no rule is returned as
// it is.
func keepObjection(kept *[]types.RuleObjection, err error) error {
	var refusal *apperr.AppError
	if err == nil || kept == nil || !errors.As(err, &refusal) {
		return err
	}
	said := objectionOf(refusal)
	if said.Rule == "" {
		return err
	}
	*kept = append(*kept, said)
	return nil
}

func objectionOf(refusal *apperr.AppError) types.RuleObjection {
	details, _ := refusal.Details.(map[string]any)
	return types.RuleObjection{
		Rule: conv.AsString(details[rulehooks.RefusedBy]), RuleTitle: conv.AsString(details[rulehooks.RefusedByTitle]),
		Message: apperr.ClientMessage(refusal),
	}
}

// objectedRecord is a sale or a return that was booked against a rule.
type objectedRecord struct {
	entity, id, saleID string
	// name is what people call it, and why says what made it a fact.
	name, why, link string
}

func objectedSale(id, number string) objectedRecord {
	return objectedRecord{
		entity: "Sale", id: id, saleID: id, name: "Sale " + number,
		why:  "The till made this sale without a connection, so it is booked.",
		link: "/pos/sales?record=" + url.QueryEscape(id),
	}
}

func objectedReturn(row map[string]any) objectedRecord {
	id := crud.Stringify(row["id"])
	return objectedRecord{
		entity: "Return", id: id, saleID: crud.Stringify(row["sale_id"]), name: "Return " + crud.Stringify(row["return_number"]),
		why:  "The customer had the money back when the rule was asked, so it is booked.",
		link: "/returns/refunds?record=" + url.QueryEscape(id),
	}
}

// recordObjections keeps the objections with the record, in the audit trail,
// and in the inbox of the people who approve at the till.
func (s *DefaultService) recordObjections(ctx context.Context, repo plugincaps.CRUDPort, about objectedRecord, said []types.RuleObjection) error {
	row, err := repo.Get(ctx, about.entity, about.id)
	if err != nil {
		return err
	}
	stored, err := conv.JSONObject(row["raw_payload"])
	if err != nil {
		return fmt.Errorf("read the payload of %s %s: %w", about.entity, about.id, err)
	}
	payload := map[string]any{}
	maps.Copy(payload, stored)
	payload[ruleObjectionsField] = said
	if _, err := repo.Update(ctx, about.entity, about.id, map[string]any{"raw_payload": payload}); err != nil {
		return err
	}
	s.WriteAudit(ctx, "rule_objection", about.saleID, map[string]any{
		"record_type": about.entity, "record_id": about.id, "objections": said,
	})
	return s.tellObjections(ctx, about, row, said)
}

func (s *DefaultService) tellObjections(ctx context.Context, about objectedRecord, row map[string]any, said []types.RuleObjection) error {
	notes := crud.Get("Notification")
	if notes == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	holders, err := plugincaps.PermissionHolders(ctx, s.auth, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "pos", Action: plugincaps.ActionApprove,
	})
	if err != nil {
		// The record and the audit trail say it all the same.
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.rule_objection.readers_failed",
			logging.ErrorAttr(err), slog.String("record_id", about.id))
		return nil
	}
	holders = slices.DeleteFunc(holders, func(h plugincaps.PermissionHolder) bool {
		return !s.auth.PassesDataScope(h.Ctx, about.entity, row)
	})
	words := make([]string, 0, len(said)+1)
	for _, objection := range said {
		words = append(words, sentence(objection.Message))
	}
	message := strings.Join(append(words, about.why), " ")
	for _, h := range holders[:min(len(holders), maxObjectionReaders)] {
		if _, err := notes.Create(ctx, map[string]any{
			"auth_user_id": h.UserID, "type": RuleObjectionNotification, "priority": "high",
			"title": about.name + " was booked against a rule of your company", "message": message,
			"entity_type": about.entity, "entity_id": about.id, "action_url": about.link,
		}); err != nil {
			return fmt.Errorf("tell %s about %s %s: %w", h.UserID, about.entity, about.id, err)
		}
	}
	return nil
}
