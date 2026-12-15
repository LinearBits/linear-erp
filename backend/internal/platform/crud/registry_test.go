package crud

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type registryStubService struct {
	tag    string
	module string
}

func (s *registryStubService) List(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}
func (s *registryStubService) Get(context.Context, string) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Create(context.Context, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Update(context.Context, string, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Rollback(context.Context, string) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) ListRevisions(context.Context, map[string]any, int32, int32) ([]EntityRevision, int64, error) {
	return nil, 0, nil
}
func (s *registryStubService) Delete(context.Context, string) error { return nil }
func (s *registryStubService) Search(context.Context, string, int) ([]map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) SearchPage(context.Context, string, int, int) ([]map[string]any, int64, error) {
	return nil, 0, nil
}
func (s *registryStubService) Count(context.Context, map[string]any) (int64, error) { return 0, nil }
func (s *registryStubService) ListData(context.Context, map[string]any, int32, int32) ([]map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Validate(context.Context, map[string]any) error { return nil }
func (s *registryStubService) Repo() plugincaps.CRUDPort                      { return nil }
func (s *registryStubService) ListWithCursor(context.Context, map[string]any, int32, string) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}
func (s *registryStubService) QueryPage(context.Context, plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}
func (s *registryStubService) CountAdvanced(context.Context, plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}
func (s *registryStubService) BatchCreate(context.Context, []map[string]any) ([]map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) BatchDelete(context.Context, []string) error { return nil }
func (s *registryStubService) Archive(context.Context, string) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Restore(context.Context, string) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Void(context.Context, string) (map[string]any, error) {
	return nil, nil
}
func (s *registryStubService) Module() string { return s.module }

func TestServiceRegistry_RegisterRejectsNilService(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	reg := NewServiceRegistry()
	reg.Register("StorageBucket", nil)

	if got := reg.Get("StorageBucket"); got != nil {
		t.Fatalf("Get() = %v, want nil after nil registration rejected", got)
	}
	if !strings.Contains(buf.String(), "crud.registry.nil_service_rejected") {
		t.Fatalf("expected nil service log, got: %s", buf.String())
	}
}

func TestServiceRegistry_RegisterIgnoresDuplicate(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	reg := NewServiceRegistry()
	first := &registryStubService{tag: "first"}
	second := &registryStubService{tag: "second"}

	reg.Register("Product", first)
	reg.Register("Product", second)

	if got := reg.Get("Product"); got != first {
		t.Fatalf("Get() retained wrong service after duplicate registration")
	}
	if strings.Contains(buf.String(), "duplicate entity name rejected") {
		t.Fatalf("Register should ignore duplicate entity names silently, got: %s", buf.String())
	}
}

func TestServiceRegistry_RegisterLogsConflictingDuplicateModules(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	reg := NewServiceRegistry()
	first := &registryStubService{tag: "first", module: "sales"}
	second := &registryStubService{tag: "second", module: "promotions"}

	reg.Register("Promotion", first)
	reg.Register("Promotion", second)

	if got := reg.Get("Promotion"); got != first {
		t.Fatalf("Get() retained wrong service after conflicting duplicate registration")
	}
	logs := buf.String()
	if !strings.Contains(logs, "crud.registry.duplicate_entity_ignored") {
		t.Fatalf("expected duplicate conflict log, got: %s", logs)
	}
	if !strings.Contains(logs, "\"existing_module\":\"sales\"") || !strings.Contains(logs, "\"new_module\":\"promotions\"") {
		t.Fatalf("expected duplicate conflict log to include modules, got: %s", logs)
	}
}

func TestServiceRegistry_registerRejectsNilAndDuplicate(t *testing.T) {
	reg := NewServiceRegistry()
	svc := &registryStubService{tag: "ok"}

	if err := reg.register("Sale", svc); err != nil {
		t.Fatalf("register() error = %v", err)
	}
	if err := reg.register("Sale", svc); !errors.Is(err, ErrDuplicateEntity) {
		t.Fatalf("register() duplicate error = %v, want ErrDuplicateEntity", err)
	}
	if err := reg.register("Customer", nil); !errors.Is(err, ErrNilService) {
		t.Fatalf("register() nil error = %v, want ErrNilService", err)
	}
}
