package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// matchOpeningAccounts gives a line that only names an account the account of
// that code, else the one of that name when only one has it.
func (s *DefaultService) matchOpeningAccounts(ctx context.Context, resolved tenant.ResolvedScope, lines []types.OpeningLine) error {
	unmatched := false
	for _, l := range lines {
		unmatched = unmatched || (l.AccountID == "" && l.Label != "")
	}
	if !unmatched {
		return nil
	}
	accounts, err := s.openingAccounts(ctx, resolved, nil)
	if err != nil {
		return err
	}
	byCode, byName := map[string]string{}, map[string]string{}
	for id, a := range accounts {
		if !a.active {
			continue
		}
		byCode[matchKey(a.code)] = id
		if _, twice := byName[matchKey(a.name)]; twice {
			id = ""
		}
		byName[matchKey(a.name)] = id
	}
	for i := range lines {
		if lines[i].AccountID != "" || lines[i].Label == "" {
			continue
		}
		label := matchKey(lines[i].Label)
		if lines[i].AccountID = byCode[label]; lines[i].AccountID == "" {
			lines[i].AccountID = byName[label]
		}
	}
	return nil
}

func matchKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

type openingAccount struct {
	code, name string
	active     bool
}

// openingAccounts are the company's accounts by id: all of them, or the ones
// asked for.
func (s *DefaultService) openingAccounts(ctx context.Context, resolved tenant.ResolvedScope, ids []string) (map[string]openingAccount, error) {
	out := map[string]openingAccount{}
	read := func(filters map[string]any) error {
		return s.eachRow(ctx, resolved, "Account", filters, []string{"id", "account_code", "account_name", "is_active"}, func(row map[string]any) {
			out[crud.Stringify(row["id"])] = openingAccount{
				code: crud.Stringify(row["account_code"]), name: crud.Stringify(row["account_name"]),
				active: row["is_active"] == nil || conv.ToBool(row["is_active"]),
			}
		})
	}
	if ids == nil {
		return out, read(nil)
	}
	for _, batch := range batches(ids) {
		if err := read(map[string]any{"id": map[string]any{"$in": batch}}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// openingParty says where the customers and suppliers are and which of their
// fields can name one, the most certain first.
type openingParty struct {
	entity, name string
	fields       []string
}

var openingParties = map[string]openingParty{
	types.SideReceivable: {"Customer", "full_name", []string{"customer_code", "customer_number", "full_name", "company", "email"}},
	types.SidePayable:    {"Vendor", "name", []string{"vendor_code", "name", "email"}},
}

// openingLooseMatches is how many names a save looks up ignoring their case.
const openingLooseMatches = 200

// matchOpeningParties gives a document that only names its customer or
// supplier the one with that code, name or email. A name two of them share
// matches neither: the user picks.
func (s *DefaultService) matchOpeningParties(ctx context.Context, resolved tenant.ResolvedScope, documents []types.OpeningDocument) error {
	for side, party := range openingParties {
		open := map[string]string{}
		for _, d := range documents {
			if d.Side == side && d.PartyID == "" && d.Label != "" {
				open[matchKey(d.Label)] = d.Label
			}
		}
		matched := map[string]string{}
		for _, field := range party.fields {
			labels := make([]string, 0, len(open))
			for _, label := range open {
				labels = append(labels, label)
			}
			found := map[string][]string{}
			for _, batch := range batches(labels) {
				if err := s.eachRow(ctx, resolved, party.entity, map[string]any{field: map[string]any{"$in": batch}, "deleted_at": nil},
					[]string{"id", field}, func(row map[string]any) {
						key := matchKey(crud.Stringify(row[field]))
						found[key] = append(found[key], crud.Stringify(row["id"]))
					}); err != nil {
					return err
				}
			}
			// What is typed in another case is looked up one by one, for a
			// file small enough to have been typed by hand.
			for key, label := range open {
				if found[key] != nil || len(open)-len(found) > openingLooseMatches {
					continue
				}
				if err := s.eachRow(ctx, resolved, party.entity, map[string]any{field: map[string]any{"$ieq": label}, "deleted_at": nil},
					[]string{"id"}, func(row map[string]any) { found[key] = append(found[key], crud.Stringify(row["id"])) }); err != nil {
					return err
				}
			}
			for key, ids := range found {
				if len(ids) == 1 {
					matched[key] = ids[0]
				}
				delete(open, key)
			}
		}
		for i := range documents {
			if d := &documents[i]; d.Side == side && d.PartyID == "" {
				d.PartyID = matched[matchKey(d.Label)]
			}
		}
	}
	return nil
}

// openingPartyNames are the names of the documents' customers or suppliers
// that exist in the company, by id.
func (s *DefaultService) openingPartyNames(ctx context.Context, resolved tenant.ResolvedScope, side string, documents []types.OpeningDocument) (map[string]string, error) {
	party := openingParties[side]
	seen := map[string]bool{}
	var ids []string
	for _, d := range documents {
		if d.Side == side && d.PartyID != "" && !seen[d.PartyID] {
			seen[d.PartyID] = true
			ids = append(ids, d.PartyID)
		}
	}
	names := make(map[string]string, len(ids))
	for _, batch := range batches(ids) {
		if err := s.eachRow(ctx, resolved, party.entity, map[string]any{"id": map[string]any{"$in": batch}},
			[]string{"id", party.name}, func(row map[string]any) {
				names[crud.Stringify(row["id"])] = crud.Stringify(row[party.name])
			}); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// eachRow reads every row of the company that matches the filters.
func (s *DefaultService) eachRow(ctx context.Context, resolved tenant.ResolvedScope, entity string, filters map[string]any, fields []string, use func(map[string]any)) error {
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		page := map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__fields": fields, "__skip_total": true}
		for k, v := range filters {
			page[k] = v
		}
		rows, _, err := s.Repo().List(ctx, entity, page, pageSize, offset)
		if err != nil {
			return fmt.Errorf("list %s: %w", entity, err)
		}
		for _, row := range rows {
			use(row)
		}
		if int32(len(rows)) < pageSize {
			return nil
		}
	}
}

func batches(ids []string) [][]string {
	var out [][]string
	for start := 0; start < len(ids); start += pagination.InternalScanBatch {
		out = append(out, ids[start:min(start+pagination.InternalScanBatch, len(ids))])
	}
	return out
}
