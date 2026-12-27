package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/customermerge"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// mergedColumn is the customer a card was joined to.
const mergedColumn = "merged_into_id"

// balanceSlack is what rounding two balances instead of one can differ by.
const balanceSlack = 0.015

// Merger makes two cards of the same customer one.
type Merger struct {
	crud    plugincaps.CRUDPort
	records *entityaccess.Service
	store   *repository.PostgresRepository
	pool    dbpkg.Pool
	tx      dbpkg.TxManager
	authz   plugincaps.AuthorizationPort
	audit   audit.Writer
	publish eventPublisher
	// receivables works out what a customer owes. Without the finance suite
	// there is nothing to owe.
	receivables func(context.Context) (plugincaps.FinanceReceivablesPort, bool, error)
}

// NewMerger returns the service that joins customers.
func NewMerger(deps pluginkit.ServiceDeps, store *repository.PostgresRepository, customers Service) *Merger {
	publish, _ := customers.(eventPublisher)
	return &Merger{
		crud: deps.CRUD, records: entityaccess.FromDeps(deps), store: store, pool: deps.DB, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit, publish: publish,
		receivables: func(ctx context.Context) (plugincaps.FinanceReceivablesPort, bool, error) {
			return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.FinanceReceivablesCapability)
		},
	}
}

type mergeRequest struct {
	// KeepID is the customer that stays, JoinID the one that is joined to it.
	KeepID string `json:"keep_id"`
	JoinID string `json:"join_id"`
}

type mergePreview struct {
	Keep   map[string]any `json:"keep"`
	Joined map[string]any `json:"joined"`
	// Records are what the joined customer has and the kept one gets.
	Records []customermerge.Records `json:"records"`
	// TakesOver are the details the kept customer lacks and takes from the other.
	TakesOver []string `json:"takes_over"`
	// Blocked is why they cannot be joined yet.
	Blocked string `json:"blocked,omitempty"`
}

type mergeResult struct {
	CustomerID string                  `json:"customer_id"`
	Records    []customermerge.Records `json:"records"`
}

type twinGroup struct {
	// By are the details these customers share.
	By        []string         `json:"by"`
	Customers []map[string]any `json:"customers"`
}

type twinsResponse struct {
	Groups []twinGroup `json:"groups"`
}

type twinsRequest struct{}

// RegisterMergeFunctions registers finding and joining double customers.
func RegisterMergeFunctions(registry *functions.Registry, m *Merger) {
	functions.RegisterTyped(registry, "findDoubleCustomers", m.Doubles,
		functions.WithPermission("customer", plugincaps.ActionArchive), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "previewCustomerMerge", m.Preview,
		functions.WithPermission("customer", plugincaps.ActionArchive), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "mergeCustomers", m.Merge,
		functions.WithPermission("customer", plugincaps.ActionArchive), functions.WithWholeCompany())
}

var cardFields = []string{
	"id", "full_name", "customer_number", "phone", "email", "tax_id", "archived", mergedColumn,
	"account_balance", "store_credit_balance", "loyalty_points", "last_purchase_date", "created_at",
}

func card(row map[string]any) map[string]any {
	out := map[string]any{}
	for _, field := range cardFields {
		if v, shown := row[field]; shown {
			out[field] = v
		}
	}
	return out
}

// open returns the two customers as the caller may see them.
func (m *Merger) open(ctx context.Context, req mergeRequest) (keep, joined map[string]any, err error) {
	keepID, joinID := strings.TrimSpace(req.KeepID), strings.TrimSpace(req.JoinID)
	switch {
	case keepID == "" || joinID == "":
		return nil, nil, apperr.Validation("choose the customer to keep and the one to merge into it")
	case keepID == joinID:
		return nil, nil, apperr.Validation("choose two different customers")
	case plugincaps.SeesPartOfCompany(ctx, m.authz, "customer"):
		return nil, nil, apperr.Forbidden("Merging customers changes the records of the whole company, and your role covers part of it.")
	}
	if keep, err = m.records.Open(ctx, customerEntity, keepID); err != nil {
		return nil, nil, err
	}
	if joined, err = m.records.Open(ctx, customerEntity, joinID); err != nil {
		return nil, nil, err
	}
	return keep, joined, nil
}

// Preview says what joining the two customers would do.
func (m *Merger) Preview(ctx context.Context, req mergeRequest) (mergePreview, error) {
	keep, joined, err := m.open(ctx, req)
	if err != nil {
		return mergePreview{}, err
	}
	pair := m.pair(ctx, conv.AsString(keep["id"]), conv.AsString(joined["id"]))
	keep, joined = m.records.Readable(ctx, customerEntity, keep), m.records.Readable(ctx, customerEntity, joined)
	out := mergePreview{Keep: card(keep), Joined: card(joined), TakesOver: []string{}}
	cards, err := m.store.MergeCards(ctx, pair.Keep, pair.Joined)
	if err != nil {
		return mergePreview{}, err
	}
	q := dbpkg.Querier(ctx, m.pool)
	if out.Blocked = cannotJoin(cards[pair.Keep], cards[pair.Joined]); out.Blocked == "" {
		if out.Blocked, err = customermerge.Blocked(ctx, q, pair); err != nil {
			return mergePreview{}, err
		}
	}
	if out.Records, err = customermerge.Count(ctx, q, pair); err != nil {
		return mergePreview{}, err
	}
	for _, field := range repository.TakenOver {
		if _, shown := joined[field]; !shown {
			continue
		}
		if strings.TrimSpace(conv.AsString(keep[field])) == "" && strings.TrimSpace(conv.AsString(joined[field])) != "" && field != "user_id" {
			out.TakesOver = append(out.TakesOver, field)
		}
	}
	return out, nil
}

// cannotJoin says why the two cards cannot become one, or "".
func cannotJoin(keep, joined repository.MergeCard) string {
	switch {
	case keep.ID == "" || joined.ID == "":
		return "One of these customers is no longer there."
	case keep.System || joined.System:
		return "The walk-in customer cannot be merged with another."
	case keep.Erased || joined.Erased:
		return "The details of one of these customers were erased at their request, so they stay apart."
	case keep.MergedInto != "":
		return "The customer you want to keep was itself merged into another one. Keep that one instead."
	case keep.Archived:
		return "The customer you want to keep is archived. Restore them first, or keep the other one."
	case joined.MergedInto != "" && joined.MergedInto != keep.ID:
		return "The second customer was already merged into another one."
	case joined.AsksCredit:
		return "A new credit limit for the second customer waits for approval. Decide on it first."
	}
	return ""
}

func (m *Merger) pair(ctx context.Context, keep, joined string) customermerge.Pair {
	return customermerge.Pair{TenantID: tenant.FromContext(ctx).TenantID, Keep: keep, Joined: joined}
}

// Merge gives the kept customer everything the other has and closes the
// other's card. Asking again for the same two changes nothing.
func (m *Merger) Merge(ctx context.Context, req mergeRequest) (mergeResult, error) {
	keep, joined, err := m.open(ctx, req)
	if err != nil {
		return mergeResult{}, err
	}
	for _, row := range []map[string]any{keep, joined} {
		if !m.records.InScopeFor(ctx, customerEntity, row, plugincaps.ActionEdit) {
			return mergeResult{}, apperr.Forbidden("record outside data scope")
		}
	}
	if err := mayGiveCustomerPage(ctx, m.authz, m.store); err != nil {
		return mergeResult{}, err
	}
	return m.join(ctx, m.pair(ctx, conv.AsString(keep["id"]), conv.AsString(joined["id"])), false)
}

// join runs at read committed: with both cards held nobody can add a record to
// them, and every statement sees what was committed before the hold.
func (m *Merger) join(ctx context.Context, pair customermerge.Pair, late bool) (mergeResult, error) {
	result := mergeResult{CustomerID: pair.Keep, Records: []customermerge.Records{}}
	var before, after [2]repository.MergeCard
	done := false
	err := dbpkg.WithReadCommittedTx(ctx, m.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		done = false
		q := dbpkg.Querier(ctx, m.pool)
		cards, err := m.store.HoldForMerge(ctx, pair.Keep, pair.Joined)
		if err != nil {
			return err
		}
		if reason := cannotJoin(cards[pair.Keep], cards[pair.Joined]); reason != "" {
			return apperr.Conflict(reason)
		}
		if cards[pair.Joined].MergedInto != "" && !late {
			done = true
			return nil
		}
		blocked, err := customermerge.Blocked(ctx, q, pair)
		if err != nil {
			return err
		}
		if blocked != "" {
			return apperr.Conflict(blocked)
		}
		if before, err = m.figures(ctx, pair); err != nil {
			return err
		}
		if result.Records, err = customermerge.Count(ctx, q, pair); err != nil {
			return err
		}
		if err := customermerge.Move(ctx, q, pair); err != nil {
			return err
		}
		if _, err := m.store.JoinCards(ctx, pair.Keep, pair.Joined); err != nil {
			return fmt.Errorf("join the customer cards: %w", err)
		}
		if after, err = m.figures(ctx, pair); err != nil {
			return err
		}
		if err := addsUp(before, after); err != nil {
			return err
		}
		return m.announce(ctx, pair, !before[1].Archived)
	})
	if err != nil || done {
		return result, err
	}
	for i, id := range []string{pair.Keep, pair.Joined} {
		m.audit.Write(ctx, customerEntity, id, []string{"joined_with", "joined_to"}[i], map[string]any{
			"other_customer_id": []string{pair.Joined, pair.Keep}[i], "records": result.Records, "late": late,
			"account_balance": after[i].Balance, "store_credit_balance": after[i].StoreCredit, "loyalty_points": after[i].LoyaltyPoints,
			"before": map[string]any{
				"account_balance": before[i].Balance, "store_credit_balance": before[i].StoreCredit, "loyalty_points": before[i].LoyaltyPoints,
			},
		})
	}
	return result, nil
}

// figures are what each of the two owes and holds, with what they owe worked
// out from their invoices and payments as they stand now.
func (m *Merger) figures(ctx context.Context, pair customermerge.Pair) ([2]repository.MergeCard, error) {
	var out [2]repository.MergeCard
	receivables, on, err := m.receivables(ctx)
	if err != nil {
		return out, err
	}
	if on {
		for _, id := range []string{pair.Keep, pair.Joined} {
			if _, err := receivables.RefreshCustomerBalance(ctx, id, false); err != nil {
				return out, err
			}
		}
	}
	cards, err := m.store.HoldForMerge(ctx, pair.Keep, pair.Joined)
	return [2]repository.MergeCard{cards[pair.Keep], cards[pair.Joined]}, err
}

// addsUp refuses a join that made or lost money or points.
func addsUp(before, after [2]repository.MergeCard) error {
	for what, of := range map[string]func(repository.MergeCard) float64{
		"account balance": func(c repository.MergeCard) float64 { return c.Balance },
		"store credit":    func(c repository.MergeCard) float64 { return c.StoreCredit },
		"loyalty points":  func(c repository.MergeCard) float64 { return c.LoyaltyPoints },
	} {
		if math.Abs(of(before[0])+of(before[1])-of(after[0])) > balanceSlack || math.Abs(of(after[1])) > balanceSlack {
			return fmt.Errorf("merging the customers would change their %s: %v and %v became %v and %v",
				what, of(before[0]), of(before[1]), of(after[0]), of(after[1]))
		}
	}
	return nil
}

// announce tells what became of the two cards. The joined one names the kept one
// in merged_into_id.
func (m *Merger) announce(ctx context.Context, pair customermerge.Pair, archived bool) error {
	if _, err := announceCustomer(ctx, m.crud, pair.Keep); err != nil {
		return err
	}
	joined, err := announceCustomer(ctx, m.crud, pair.Joined)
	if err != nil || !archived || m.publish == nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	return m.publish.PublishEventTx(ctx, events.EntityArchived, scope.TenantID, scope.CompanyID, pair.Joined, joined)
}

// Doubles finds customers that look like the same one. A detail the caller's
// role hides is not compared, since a match would give it away.
func (m *Merger) Doubles(ctx context.Context, _ twinsRequest) (twinsResponse, error) {
	if plugincaps.SeesPartOfCompany(ctx, m.authz, "customer") {
		return twinsResponse{}, apperr.Forbidden("Merging customers changes the records of the whole company, and your role covers part of it.")
	}
	all := map[string]any{"phone": "", "mobile": "", "whatsapp": "", "email": "", "tax_id": "", "full_name": ""}
	shown := m.authz.StripReadRestrictedFields(ctx, customerEntity, all)
	var by []string
	for _, field := range []string{"tax_id", "email", "phone", "full_name"} {
		if _, ok := shown[field]; ok {
			by = append(by, field)
		}
	}
	if len(shown) < len(all) {
		if _, mobile := shown["mobile"]; !mobile {
			by = slices.DeleteFunc(by, func(f string) bool { return f == "phone" })
		}
	}
	twins, err := m.store.FindTwins(ctx, by)
	if err != nil {
		return twinsResponse{}, err
	}
	out := twinsResponse{Groups: []twinGroup{}}
	place := map[string]int{}
	for _, t := range twins {
		key := strings.Join(t.IDs, " ")
		if i, seen := place[key]; seen {
			out.Groups[i].By = append(out.Groups[i].By, t.By)
			continue
		}
		group := twinGroup{By: []string{t.By}}
		for _, id := range t.IDs {
			row, err := m.records.Open(ctx, customerEntity, id)
			if apperr.IsNotFound(err) {
				continue
			}
			if err != nil {
				return twinsResponse{}, err
			}
			group.Customers = append(group.Customers, card(m.records.Readable(ctx, customerEntity, row)))
		}
		if len(group.Customers) < 2 {
			continue
		}
		place[key] = len(out.Groups)
		out.Groups = append(out.Groups, group)
	}
	return out, nil
}

// CollectLate gives the kept customer what still came in for a card after it
// was joined: a sale's points, a message that was on its way.
func (m *Merger) CollectLate(ctx context.Context) error {
	recent, err := repository.RecentlyJoined(tenant.BypassContext(ctx), m.pool)
	if err != nil {
		return err
	}
	for _, r := range recent {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: r.TenantID, CompanyID: r.CompanyID, UserID: "system", Role: "system"})
		pair := customermerge.Pair{TenantID: r.TenantID, Keep: r.Keep, Joined: r.Joined}
		found, err := customermerge.Any(scoped, dbpkg.Querier(scoped, m.pool), pair)
		if err == nil && found {
			_, err = m.join(scoped, pair, true)
		}
		if err != nil {
			logging.InfraEvent(scoped, slog.LevelWarn, "customers.collect_late.failed", logging.ErrorAttr(err))
		}
	}
	return nil
}

// refuseJoined keeps a card that was joined to another closed.
func refuseJoined(ctx context.Context, reader companyday.CompanyReader, id string) error {
	if reader == nil || id == "" {
		return nil
	}
	row, err := reader.Get(ctx, customerEntity, id)
	if err != nil || conv.AsString(row[mergedColumn]) == "" {
		return err
	}
	return apperr.Conflict("this customer was merged into another one; open that customer instead").
		WithDetails(map[string]any{mergedColumn: row[mergedColumn]})
}
