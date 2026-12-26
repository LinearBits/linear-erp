package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailmarkup"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	campaignEntity   = "CustomerCampaign"
	campaignResource = "customercampaign"

	campaignDraft   = "draft"
	campaignSending = "sending"

	maxCampaignMessage = 10000
)

// campaignServerFields are written by starting and sending a campaign only.
var campaignServerFields = []string{"status", "waiting_for", "people_count", "sent_count", "opened_count", "clicked_count", "started_at", "started_by_id", "finished_at"}

func newCampaignService(deps pluginkit.ServiceDeps) crud.Service {
	cfg := crud.EntityConfigFor(campaignEntity, "customers")
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := prepareCampaign(ctx, deps, data); err != nil {
			return err
		}
		if conv.AsString(data["name"]) == "" {
			return campaignField("name", "give the campaign a name")
		}
		return nil
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, patch map[string]any) error {
		stored, err := deps.CRUD.Get(ctx, campaignEntity, id)
		if err != nil {
			return err
		}
		if conv.AsString(stored["status"]) != campaignDraft {
			return apperr.Conflict("this campaign has started and cannot be changed; make a new one from it")
		}
		return prepareCampaign(ctx, deps, patch)
	}
	cfg.BeforeDelete = func(ctx context.Context, id string) error {
		stored, err := deps.CRUD.Get(ctx, campaignEntity, id)
		if err != nil {
			return err
		}
		if conv.AsString(stored["status"]) != campaignDraft {
			return apperr.Conflict("this campaign has started and stays, since the links in its mails must keep working")
		}
		return nil
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func campaignField(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

func prepareCampaign(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any) error {
	for _, field := range campaignServerFields {
		delete(data, field)
	}
	for field, limit := range map[string]int{"name": 200, "subject": 200, "button_label": 60} {
		value, sent := data[field]
		if !sent {
			continue
		}
		line := mailqueue.SingleLine(conv.AsString(value))
		if len([]rune(line)) > limit {
			return campaignField(field, strings.ReplaceAll(field, "_", " ")+" is too long")
		}
		if field == "name" && line == "" {
			return campaignField(field, "give the campaign a name")
		}
		data[field] = line
	}
	if value, sent := data["message"]; sent {
		message := strings.TrimSpace(conv.AsString(value))
		if len([]rune(message)) > maxCampaignMessage {
			return campaignField("message", "the message is too long")
		}
		if len(mailmarkup.Parse(message).Links()) >= maxCampaignLinks {
			return campaignField("message", "the message links to too many web addresses; keep it under "+strconv.Itoa(maxCampaignLinks))
		}
		data["message"] = message
	}
	if value, sent := data["button_url"]; sent {
		address := strings.TrimSpace(conv.AsString(value))
		if address != "" && !webAddress(address) {
			return campaignField("button_url", "enter a web address that starts with https://")
		}
		data["button_url"] = address
	}
	value, sent := data["segment_id"]
	if !sent {
		return nil
	}
	id := strings.TrimSpace(conv.AsString(value))
	if id == "" {
		data["segment_id"] = nil
		return nil
	}
	row, err := deps.CRUD.Get(ctx, segmentEntity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if row == nil || conv.AsString(row["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return campaignField("segment_id", "choose a segment of this company")
	}
	data["segment_id"] = id
	return nil
}

func webAddress(address string) bool { return mailmarkup.Address(address) }
