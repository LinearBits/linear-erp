package postgres

import (
	"context"
	"fmt"
	"strings"
)

type PayloadScope struct {
	TenantID  string
	CompanyID string
}

type PayloadScopeInjectOptions struct {
	PreserveTenantID  bool
	PreserveCompanyID bool
	Skip              bool
}

type EntityWritePayloadOptions struct {
	DropColumns []string
	ScopeInject PayloadScopeInjectOptions
}

type EntityWritePayload struct {
	Payload   map[string]any
	TenantID  string
	CompanyID string
}

func (s *EntityStore) PrepareWritePayload(
	ctx context.Context,
	payload map[string]any,
	opts EntityWritePayloadOptions,
) (EntityWritePayload, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	DropPayloadColumns(payload, opts.DropColumns...)
	if opts.ScopeInject.Skip {
		return EntityWritePayload{Payload: payload}, nil
	}

	scope := ExtractPayloadScope(payload)
	if err := s.ResolveScope(ctx, &scope.TenantID, &scope.CompanyID); err != nil {
		return EntityWritePayload{}, err
	}
	InjectScopeFields(payload, scope, s.policy, opts.ScopeInject)
	return EntityWritePayload{Payload: payload, TenantID: scope.TenantID, CompanyID: scope.CompanyID}, nil
}

func DropPayloadColumns(payload map[string]any, columns ...string) {
	if payload == nil {
		return
	}
	for _, column := range columns {
		delete(payload, column)
	}
}

func ExtractPayloadScope(payload map[string]any) PayloadScope {
	if payload == nil {
		return PayloadScope{}
	}
	return PayloadScope{
		TenantID:  strings.TrimSpace(payloadString(payload["tenant_id"])),
		CompanyID: strings.TrimSpace(payloadString(payload["company_id"])),
	}
}

func InjectScopeFields(
	payload map[string]any,
	scope PayloadScope,
	policy EntityScopePolicy,
	opts PayloadScopeInjectOptions,
) {
	if payload == nil {
		return
	}
	if policy.TenantScoped && strings.TrimSpace(scope.TenantID) != "" {
		if !opts.PreserveTenantID || strings.TrimSpace(payloadString(payload["tenant_id"])) == "" {
			payload["tenant_id"] = scope.TenantID
		}
	}
	if policy.CompanyScoped && strings.TrimSpace(scope.CompanyID) != "" {
		if !opts.PreserveCompanyID || strings.TrimSpace(payloadString(payload["company_id"])) == "" {
			payload["company_id"] = scope.CompanyID
		}
	}
}

func payloadString(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}
