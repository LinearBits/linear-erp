package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// webhookTestDeps builds complete deps over the CRUDPort stub and bus.
func webhookTestDeps(repo plugincaps.CRUDPort, bus *events.Bus) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: reg,
		EventBus: bus,
		Config:   config.Config{EncryptionKey: testAppKey},
	})
}

func TestComputeHMACSHA256WithTimestamp(t *testing.T) {
	secret := "my-secret"
	body := []byte(`{"event":"sale.created"}`)
	ts := "167100000000000000000000"
	sig := computeHMACSHA256WithTimestamp(secret, ts, body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(body)))
	if sig != hex.EncodeToString(mac.Sum(nil)) {
		t.Error("signature must be HMAC-SHA256 over \"<timestamp>.<body>\"")
	}
	if sig != computeHMACSHA256WithTimestamp(secret, ts, body) {
		t.Error("timestamped signature must be deterministic")
	}
	if sig == computeHMACSHA256WithTimestamp(secret, "167100000000000000000001", body) {
		t.Error("different timestamp must produce different signature")
	}
}

func TestRegisterWebhook_Validation(t *testing.T) {
	// stub repo not used for validation-only paths
	bus := events.NewBus()
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, bus))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	_, err := svc.RegisterWebhook(ctx, types.RegisterWebhookRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		URL:       "",
		Events:    []string{"sale.created"},
		Secret:    "secret",
	})
	if err == nil || !strings.Contains(err.Error(), "webhook url is required") {
		t.Errorf("expected url required error, got %v", err)
	}

	_, err = svc.RegisterWebhook(ctx, types.RegisterWebhookRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		URL:       "https://example.com/hook",
		Events:    nil,
		Secret:    "secret",
	})
	if err == nil || !strings.Contains(err.Error(), "at least one event type is required") {
		t.Errorf("expected event types required error, got %v", err)
	}
}

func TestListDeadLetterLogs_Empty(t *testing.T) {
	bus := events.NewBus()
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, bus))
	ctx := context.Background()
	res, err := svc.ListDeadLetterLogs(ctx, types.ListDeadLetterLogsRequest{
		TenantID: "t1",
		Size:     10,
	})
	if err != nil {
		t.Fatalf("ListDeadLetterLogs: %v", err)
	}
	if len(res.Items) != 0 {
		t.Errorf("expected empty list; got %d", len(res.Items))
	}
}

func TestListDeadLetterLogs_FiltersByResolvedCompany(t *testing.T) {
	bus := events.NewBus()
	repo := &stubWebhookRepo{
		listByEntity: map[string][]map[string]any{
			webhookLogEntity: {{"id": "log-1", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1", "dead_letter": true}},
		},
		listTotalByEntity: map[string]int64{webhookLogEntity: 7},
	}
	svc := NewService(webhookTestDeps(repo, bus))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.ListDeadLetterLogs(ctx, types.ListDeadLetterLogsRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		Size:      1,
	})
	if err != nil {
		t.Fatalf("ListDeadLetterLogs: %v", err)
	}
	if len(res.Items) != 1 || res.Total != 7 {
		t.Fatalf("dead letters = %d items, total %d; want 1 item of 7", len(res.Items), res.Total)
	}
	if repo.lastListEntity != webhookLogEntity {
		t.Fatalf("List entity = %q, want %q", repo.lastListEntity, webhookLogEntity)
	}
	if got := repo.lastListFilters["tenant_id"]; got != "t1" {
		t.Errorf("tenant_id filter = %v, want t1", got)
	}
	if got := repo.lastListFilters["company_id"]; got != "c1" {
		t.Errorf("company_id filter = %v, want c1", got)
	}
	if got := repo.lastListFilters["dead_letter"]; got != true {
		t.Errorf("dead_letter filter = %v, want true", got)
	}
}

func TestListWebhooks_MasksSecret(t *testing.T) {
	repo := &stubWebhookRepo{
		listItems: []map[string]any{{
			"id":         "wh-1",
			"tenant_id":  "t1",
			"company_id": "c1",
			"url":        "https://8.8.8.8/hook",
			"secret":     "enc:v1:stored-secret",
			"events":     []string{"user.created"},
			"status":     "active",
			"created_at": time.Now().UTC(),
		}},
		listTotal: 1,
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.ListWebhooks(ctx, types.ListWebhooksRequest{TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatalf("ListWebhooks: %v", err)
	}
	if len(res.Items) != 1 || res.Total != 1 {
		t.Fatalf("ListWebhooks result = %#v, want one persisted webhook", res)
	}
	if res.Items[0].Events == nil || len(res.Items[0].Events) != 1 || res.Items[0].Events[0] != "user.created" {
		t.Fatalf("events = %#v, want [\"user.created\"]", res.Items[0].Events)
	}
	if res.Items[0].Secret != "" {
		t.Fatalf("secret was exposed: %q", res.Items[0].Secret)
	}
	if deletedAt, ok := repo.lastListFilters["deleted_at"]; !ok || deletedAt != nil {
		t.Fatalf("deleted_at filter = %#v (present=%v), want explicit nil", deletedAt, ok)
	}
}

func TestListWebhooks_EmptyReturnsExplicitArray(t *testing.T) {
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.ListWebhooks(ctx, types.ListWebhooksRequest{TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatalf("ListWebhooks: %v", err)
	}
	if res.Items == nil || len(res.Items) != 0 || res.Total != 0 {
		t.Fatalf("ListWebhooks result = %#v, want an explicit empty array", res)
	}
}

func TestListWebhooks_MalformedPersistedEventsReturnsValidation(t *testing.T) {
	repo := &stubWebhookRepo{
		listItems: []map[string]any{{
			"id":         "wh-1",
			"tenant_id":  "t1",
			"company_id": "c1",
			"url":        "https://8.8.8.8/hook",
			"secret":     "secret",
			"events":     map[string]any{"unexpected": true},
			"status":     "active",
			"created_at": time.Now().UTC(),
		}},
		listTotal: 1,
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	_, err := svc.ListWebhooks(ctx, types.ListWebhooksRequest{TenantID: "t1", CompanyID: "c1"})
	if err == nil {
		t.Fatal("ListWebhooks succeeded with a malformed persisted events value")
	}
	if code := apperr.ToCode(err); code != apperr.CodeValidation {
		t.Fatalf("error code = %s, want %s: %v", code, apperr.CodeValidation, err)
	}
}

func TestGenericWebhookWriteCannotChangeURLOrSecret(t *testing.T) {
	repo := &stubWebhookRepo{getItem: map[string]any{
		"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "url": "https://8.8.8.8/hook", "secret": "stored",
	}}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Create(ctx, map[string]any{
		"url": "https://8.8.8.8/hook", "secret": "raw-secret-0123456789", "events": []any{"sale.created"},
	}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Update(ctx, "wh-1", map[string]any{"url": "https://evil.example/hook", "secret": "raw-secret-0123456789"}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Delete(ctx, "wh-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if repo.createCalls != 0 || repo.updateCalls != 0 {
		t.Fatalf("writes = create %d update %d, want none", repo.createCalls, repo.updateCalls)
	}
}

func TestCreateWebhook_NormalizesEventsAndEncryptsSecretAtPersistenceBoundary(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := withWebhookDomainWrite(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))

	_, err := svc.Create(ctx, map[string]any{
		"url":    "https://8.8.8.8/hook",
		"secret": "raw-secret-0123456789",
		"events": []any{" sale.created ", "sale.created", "payment.received"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", repo.createCalls)
	}
	storedSecret, _ := repo.lastCreated["secret"].(string)
	if !strings.HasPrefix(storedSecret, secretCipherPrefix) || storedSecret == "raw-secret-0123456789" {
		t.Fatalf("secret was not encrypted before persistence: %q", storedSecret)
	}
	storedEvents, ok := repo.lastCreated["events"].([]string)
	if !ok || len(storedEvents) != 2 || storedEvents[0] != "sale.created" || storedEvents[1] != "payment.received" {
		t.Fatalf("persisted events = %#v, want normalized unique events", repo.lastCreated["events"])
	}
}

func TestCreateWebhook_RejectsObjectEventsBeforePersistence(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := withWebhookDomainWrite(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))

	_, err := svc.Create(ctx, map[string]any{
		"url":    "https://8.8.8.8/hook",
		"secret": "secret",
		"events": map[string]any{},
	})
	if err == nil {
		t.Fatal("Create succeeded with object-shaped events")
	}
	if code := apperr.ToCode(err); code != apperr.CodeValidation {
		t.Fatalf("error code = %s, want %s: %v", code, apperr.CodeValidation, err)
	}
	if repo.createCalls != 0 {
		t.Fatalf("create calls = %d, want 0", repo.createCalls)
	}
}

func TestDeleteWebhook_UsesSoftDeletePersistence(t *testing.T) {
	repo := &stubWebhookRepo{getItem: map[string]any{
		"id":         "wh-1",
		"tenant_id":  "t1",
		"company_id": "c1",
	}}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := withWebhookDomainWrite(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))

	if err := svc.Delete(ctx, "wh-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("update calls = %d, want one soft-delete update", repo.updateCalls)
	}
	if _, ok := repo.lastUpdated["deleted_at"].(time.Time); !ok {
		t.Fatalf("deleted_at = %#v, want persisted timestamp", repo.lastUpdated["deleted_at"])
	}
	if repo.deleteCalls != 0 {
		t.Fatalf("hard delete calls = %d, want 0", repo.deleteCalls)
	}
}

// stubWebhookRepo implements plugincaps.CRUDPort with no-op methods for validation-only tests.
type stubWebhookRepo struct {
	mu sync.Mutex

	lastListEntity    string
	lastListFilters   map[string]any
	lastPageSort      string
	listItems         []map[string]any
	listTotal         int64
	listErr           error
	listByEntity      map[string][]map[string]any
	listTotalByEntity map[string]int64
	lastCreated       map[string]any
	createCalls       int
	createErrByEntity map[string]error
	lastCreateEntity  string
	queueCreateCalls  int
	queued            []map[string]any
	pastBudget        []map[string]any
	lastDeleteEntity  string
	lastDeleteID      string
	getItem           map[string]any
	getByEntity       map[string]map[string]map[string]any
	lastUpdated       map[string]any
	updateCalls       int
	deleteCalls       int
}

// The stub is also the delivery queue store: hooks are the listed Webhook
// rows subscribed to the event, enqueued rows count as queue creates, and
// the claimed rows are the listed queue rows.
func (s *stubWebhookRepo) ListHooksForEvent(_ context.Context, _, _, event string) ([]map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastListEntity = webhookEntity
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []map[string]any
	for _, hook := range s.entityList(webhookEntity) {
		for _, e := range stubEvents(hook["events"]) {
			if e == "*" || e == event {
				out = append(out, hook)
				break
			}
		}
	}
	return out, nil
}

func (s *stubWebhookRepo) EnqueueDeliveries(_ context.Context, items []map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastCreateEntity = webhookQueueEntity
	s.queueCreateCalls += len(items)
	s.queued = append(s.queued, items...)
	return nil
}

func (s *stubWebhookRepo) ReleaseStaleProcessing(context.Context, time.Duration) error { return nil }

func (s *stubWebhookRepo) ClaimPastBudget(context.Context, int) ([]map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pastBudget, nil
}

func (s *stubWebhookRepo) ClaimPendingQueueItems(_ context.Context, limit int, _ []string, _ time.Time) ([]map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.entityList(webhookQueueEntity)
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	claimed := append([]map[string]any(nil), items[:limit]...)
	if s.listByEntity != nil {
		s.listByEntity[webhookQueueEntity] = items[limit:]
	}
	return claimed, nil
}

// newStubbedService builds the service over the stub as both CRUD port and
// delivery store.
func newStubbedService(repo *stubWebhookRepo, deps pluginkit.ServiceDeps) *DefaultWebhookService {
	svc := NewService(deps).(*DefaultWebhookService)
	svc.repo = repo
	return svc
}

func (s *stubWebhookRepo) QueueCreateCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queueCreateCalls
}

func (s *stubWebhookRepo) entityList(entity string) []map[string]any {
	if s.listByEntity != nil {
		if items, ok := s.listByEntity[entity]; ok {
			return items
		}
	}
	if entity == webhookEntity {
		return s.listItems
	}
	return nil
}

func (s *stubWebhookRepo) entityTotal(entity string) int64 {
	if s.listTotalByEntity != nil {
		if total, ok := s.listTotalByEntity[entity]; ok {
			return total
		}
	}
	if entity == webhookEntity {
		return s.listTotal
	}
	return int64(len(s.entityList(entity)))
}

func (s *stubWebhookRepo) entityGet(entity, id string) (map[string]any, error) {
	if s.getByEntity != nil {
		if byID, ok := s.getByEntity[entity]; ok {
			if item, ok := byID[id]; ok {
				return item, nil
			}
		}
	}
	if entity == webhookEntity && s.getItem != nil {
		return s.getItem, nil
	}
	return nil, nil
}

func (s *stubWebhookRepo) List(_ context.Context, entity string, filters map[string]any, _ int32, _ int32) ([]map[string]any, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastListEntity = entity
	s.lastListFilters = make(map[string]any, len(filters))
	for key, value := range filters {
		s.lastListFilters[key] = value
	}
	// As the entity repository: a list counts its rows only on request.
	total := s.entityTotal(entity)
	if filters["include_total"] != true {
		total = 0
	}
	return s.entityList(entity), total, s.listErr
}

func (*stubWebhookRepo) ListForUpdate(
	context.Context,
	string,
	map[string]any,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (*stubWebhookRepo) ListWithCursor(
	context.Context,
	string,
	map[string]any,
	int32,
	string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (s *stubWebhookRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entityGet(entity, id)
}

func (s *stubWebhookRepo) Create(_ context.Context, entity string, data map[string]any) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createCalls++
	s.lastCreateEntity = entity
	if err := s.createErrByEntity[entity]; err != nil {
		return nil, err
	}
	if entity == webhookQueueEntity {
		s.queueCreateCalls++
	}
	s.lastCreated = make(map[string]any, len(data))
	result := make(map[string]any, len(data))
	for key, value := range data {
		s.lastCreated[key] = value
		result[key] = value
	}
	return result, nil
}

func (s *stubWebhookRepo) Update(_ context.Context, entity string, id string, data map[string]any) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updateCalls++
	s.lastUpdated = make(map[string]any, len(data))
	for key, value := range data {
		s.lastUpdated[key] = value
	}
	if s.getByEntity != nil {
		if byID, ok := s.getByEntity[entity]; ok {
			if item, ok := byID[id]; ok {
				merged := make(map[string]any, len(item)+len(data))
				for key, value := range item {
					merged[key] = value
				}
				for key, value := range data {
					merged[key] = value
				}
				byID[id] = merged
			}
		}
	}
	return s.lastUpdated, nil
}

func (s *stubWebhookRepo) Delete(_ context.Context, entity, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteCalls++
	s.lastDeleteEntity, s.lastDeleteID = entity, id
	return true, nil
}

func (*stubWebhookRepo) HardDelete(context.Context, string, string) (bool, error) { return false, nil }

func (*stubWebhookRepo) Archive(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) Restore(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) Void(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) Search(context.Context, string, string, []string, int32) ([]map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) Count(context.Context, string, map[string]any) (int64, error) {
	return 0, nil
}

func (*stubWebhookRepo) SearchPage(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (*stubWebhookRepo) SearchPageData(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) SearchCount(context.Context, string, string, []string) (int64, error) {
	return 0, nil
}

// QueryEntityPage serves the rows List would and records the requested sort.
func (s *stubWebhookRepo) QueryEntityPage(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	filters := params.Filters
	if params.IncludeTotal {
		filters = pagination.IncludeTotal(filters)
	}
	items, total, err := s.List(ctx, entity, filters, params.Limit, params.Offset)
	s.mu.Lock()
	s.lastPageSort = params.Sort
	s.mu.Unlock()
	return plugincaps.QueryPageResult{Items: items, Total: &total}, err
}

func (*stubWebhookRepo) QueryEntityData(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) ([]map[string]any, error) {
	return nil, nil
}

func (*stubWebhookRepo) CountEntity(context.Context, string, plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (*stubWebhookRepo) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (*stubWebhookRepo) Sum(context.Context, string, string, map[string]any) (float64, error) {
	return 0, nil
}

func (*stubWebhookRepo) MaxUpdatedAt(context.Context, string, map[string]any) (*time.Time, error) {
	return nil, nil
}

func (*stubWebhookRepo) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", errors.New("not found")
}

var _ plugincaps.CRUDPort = (*stubWebhookRepo)(nil)

func TestDeliverWebhook_SkipsWhenPluginDisabled(t *testing.T) {
	repo := &stubWebhookRepo{}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	deps.PluginEnabled = func(_ context.Context, _, pluginID string) (bool, error) {
		return pluginID != "webhooks", nil
	}
	svc := newStubbedService(repo, deps)
	if err := svc.DeliverWebhook(context.Background(), "t1", "sale.created", map[string]any{
		"company_id": "c1",
	}); err != nil {
		t.Fatal(err)
	}
	if repo.lastListEntity != "" {
		t.Fatalf("expected no hook lookup when webhooks plugin disabled, got entity %q", repo.lastListEntity)
	}
}

func TestDeliverWebhook_ListsWhenPluginEnabled(t *testing.T) {
	repo := &stubWebhookRepo{}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	deps.PluginEnabled = func(_ context.Context, _, _ string) (bool, error) { return true, nil }
	svc := newStubbedService(repo, deps)
	if err := svc.DeliverWebhook(context.Background(), "t1", "sale.created", map[string]any{
		"company_id": "c1",
	}); err != nil {
		t.Fatal(err)
	}
	if repo.lastListEntity == "" {
		t.Fatal("expected hook lookup when webhooks plugin is enabled")
	}
}

func TestCreateWebhook_RequiresSigningSecret(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := withWebhookDomainWrite(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))
	for _, secret := range []any{nil, "", "too-short"} {
		data := map[string]any{"url": "https://8.8.8.8/hook", "events": []any{"sale.created"}}
		if secret != nil {
			data["secret"] = secret
		}
		if _, err := svc.Create(ctx, data); apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("secret %v: want validation error, got %v", secret, err)
		}
	}
	if repo.createCalls != 0 {
		t.Fatalf("create calls = %d, want none", repo.createCalls)
	}
}

// stubEvents reads a stub hook's events list ([]string or []any of strings).
func stubEvents(v any) []string {
	switch events := v.(type) {
	case []string:
		return events
	case []any:
		out := make([]string, 0, len(events))
		for _, e := range events {
			if str, ok := e.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}
