package quality

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Cross-tenant database work runs on the RLS bypass pool, whose role has
// BYPASSRLS; tenant_isolation honours no session setting. A scope reaches that
// pool through tenant.BypassContext, tenant.ContextForOwnRoleRowsLookup, or a
// tenant-less platform_admin / setup_admin scope, so each of those is a door
// out of tenant isolation. These lists are the doors: adding one is a security
// review, not a refactor.

// bypassContextPackages may call tenant.BypassContext.
var bypassContextPackages = map[string]string{
	// Pad bridge: account bookkeeping, invitations, learning and
	// certification sync across workspaces, runtime status.
	"erp": "Pad-to-ERP bridge",
	// Platform background work.
	"internal/adapters/outbox":        "outbox poller and dead letters",
	"internal/platform/app":           "setup-admin tenant claim check",
	"internal/platform/authcore":      "status of tenantless accounts",
	"internal/platform/jobs":          "retention, archival and cleanup sweeps",
	"internal/platform/mailqueue":     "outbound email worker's claim; each mail is then handled in its own tenant",
	"internal/platform/textqueue":     "outbound text worker's claim; each text is then handled in its own tenant",
	"internal/modules/export/service": "imports to run or undo, and rows whose time to be undone is over, across workspaces",
	"internal/platform/personaldata":  "erasures with something left to do, across workspaces",
	"internal/platform/workspacedata": "deleted workspaces, copies made in the background, download links",
	// Lookups keyed by a credential before any tenant is known.
	"internal/modules/reports/schedules":           "finds the report schedules due in every tenant; each one then runs in its own",
	"internal/platform/publicpage":                 "a company's public page, document or customer page by its link or token",
	"internal/modules/apikeys/repository":          "API key verify by hash",
	"internal/modules/auth/credentials":            "token store expiry sweep",
	"internal/modules/auth/mfa":                    "MFA step ledger expiry sweep",
	"internal/modules/auth/rbac":                   "custom role name check",
	"internal/modules/auth/repository":             "login lookup and last-login stamp",
	"internal/modules/invitations/repository":      "invitation by token",
	"internal/modules/recruitment/interviewcanvas": "interview canvas by guest token",
	"internal/modules/workflow/repository":         "public workflow share token, workflow company",
	"internal/modules/billing/service":             "billing lookups across tenants",
	"internal/modules/platformadmin":               "platform operator console",
	// Scheduled scans that span tenants; each write runs in its own tenant.
	"internal/modules/assets/service":                   "depreciation scan",
	"internal/modules/attachments/repository":           "scan of removed files to delete",
	"internal/modules/finance":                          "journal request retry scan",
	"internal/modules/customers/service":                "customer cards joined in the last two days, segments that are due, campaigns that are going out and the reader behind an unsubscribe link (ids only); each is then handled in its own company",
	"internal/modules/finance/repository":               "recurring journal and revenue recognition scans",
	"internal/modules/pos/online":                       "online orders that wait for their guest's payment or owe a refund (ids only); each is then handled in its own company",
	"internal/modules/giftcards/service":                "gift card breakage scan",
	"internal/modules/hr/service":                       "planned employee changes, last working days and staff date reminder scans",
	"internal/modules/inventory/repository":             "reservation expiry and closing stock value scans",
	"internal/modules/purchasing/repository":            "companies that draft reorders daily (ids only)",
	"internal/modules/sales/service":                    "quotation expiry scan",
	"internal/modules/subscriptions/service":            "subscription renewal scan",
	"internal/modules/workflow/orchestration":           "logic process run recovery",
	"internal/modules/workflow/orchestration/execution": "cron trigger scheduler",
	"internal/modules/workflow/service/workflow":        "run reaper, wait resume, trigger sync",
}

// ownRoleRowsLookupPackages may call tenant.ContextForOwnRoleRowsLookup.
var ownRoleRowsLookupPackages = map[string]string{
	"internal/modules/auth/session": "login tenant resolution",
	"internal/platform/app":         "bootstrap",
}

// privilegedScopeFiles may build a tenant-less platform_admin or setup_admin
// scope by hand instead of through tenant.BypassContext.
var privilegedScopeFiles = map[string]string{
	"erp/bridge_provision.go":                           "workspace provisioning before the tenant exists",
	"internal/modules/system/service/service_signup.go": "self-signup before the tenant exists",
	"internal/modules/webhooks/service/service.go":      "webhook queue without a request",
}

const tenantImportPath = "github.com/LinearBits/linear-erp/internal/platform/tenant"

type bypassFinding struct {
	file, rule, detail string
	line               int
}

func (f bypassFinding) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", f.file, f.line, f.rule, f.detail)
}

// scanBypassFile reports the bypass doors in one production Go file; rel is
// its slash path from the backend root.
func scanBypassFile(fset *token.FileSet, rel string, src []byte) ([]bypassFinding, error) {
	file, err := parser.ParseFile(fset, rel, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	tenantName := ""
	for _, imp := range file.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == tenantImportPath {
			tenantName = "tenant"
			if imp.Name != nil {
				tenantName = imp.Name.Name
			}
		}
	}
	var out []bypassFinding
	add := func(n ast.Node, rule, detail string) {
		out = append(out, bypassFinding{file: rel, line: fset.Position(n.Pos()).Line, rule: rule, detail: detail})
	}
	isPrivileged := func(e ast.Expr) bool {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		v, _ := strconv.Unquote(lit.Value)
		return v == "platform_admin" || v == "setup_admin"
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING && strings.Contains(x.Value, "bypass_rls") {
				add(x, "bypass-setting", "app.bypass_rls is gone; cross-tenant work runs on the RLS bypass pool")
			}
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || tenantName == "" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == tenantName {
				switch sel.Sel.Name {
				case "BypassContext", "ContextForOwnRoleRowsLookup":
					add(x, "call:"+sel.Sel.Name, "tenant."+sel.Sel.Name)
				}
			}
		case *ast.CompositeLit:
			sel, ok := x.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Scope" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != tenantName {
				return true
			}
			privileged, hasTenant := false, false
			for _, elt := range x.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, _ := kv.Key.(*ast.Ident)
				switch {
				case key == nil:
				case key.Name == "TenantID":
					hasTenant = true
				case key.Name == "Role" && isPrivileged(kv.Value):
					privileged = true
				}
			}
			if privileged && !hasTenant {
				add(x, "privileged-scope", "tenant-less platform_admin/setup_admin tenant.Scope literal")
			}
		case *ast.AssignStmt:
			for i, lhs := range x.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "Role" && i < len(x.Rhs) && isPrivileged(x.Rhs[i]) {
					add(x, "privileged-scope", "assigns platform_admin/setup_admin to a Role field")
				}
			}
		}
		return true
	})
	return out, nil
}

func bypassViolations(findings []bypassFinding) []bypassFinding {
	var bad []bypassFinding
	for _, f := range findings {
		dir := filepath.ToSlash(filepath.Dir(f.file))
		allowed := false
		switch f.rule {
		case "call:BypassContext":
			_, allowed = bypassContextPackages[dir]
		case "call:ContextForOwnRoleRowsLookup":
			_, allowed = ownRoleRowsLookupPackages[dir]
		case "privileged-scope":
			_, allowed = privilegedScopeFiles[f.file]
		}
		if !allowed {
			bad = append(bad, f)
		}
	}
	return bad
}

func scanBypassTree(t *testing.T) []bypassFinding {
	t.Helper()
	root := erpBackendRoot(t)
	fset := token.NewFileSet()
	var all []bypassFinding
	for _, top := range []string{"cmd", "erp", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				switch d.Name() {
				case "testdata", "testutil", "vendor", "node_modules":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			found, err := scanBypassFile(fset, filepath.ToSlash(rel), src)
			if err != nil {
				return fmt.Errorf("parse %s: %w", rel, err)
			}
			all = append(all, found...)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", top, err)
		}
	}
	return all
}

func TestRLSBypassDoorsAreAllowlisted(t *testing.T) {
	findings := scanBypassTree(t)
	bad := bypassViolations(findings)
	sort.Slice(bad, func(i, j int) bool { return bad[i].String() < bad[j].String() })
	if len(bad) > 0 {
		lines := make([]string, len(bad))
		for i, f := range bad {
			lines[i] = "  " + f.String()
		}
		t.Fatalf("cross-tenant database access outside the allowlist (%d); use a tenant scope, or add the package to "+
			"internal/quality/rls_bypass_test.go with a reason after a security review:\n%s", len(bad), strings.Join(lines, "\n"))
	}

	// Keep the lists tight: an entry nothing uses any more is a stale door.
	used := map[string]bool{}
	for _, f := range findings {
		dir := filepath.ToSlash(filepath.Dir(f.file))
		switch f.rule {
		case "call:BypassContext":
			used["bypass:"+dir] = true
		case "call:ContextForOwnRoleRowsLookup":
			used["ownrole:"+dir] = true
		case "privileged-scope":
			used["scope:"+f.file] = true
		}
	}
	var stale []string
	for dir := range bypassContextPackages {
		if !used["bypass:"+dir] {
			stale = append(stale, "bypassContextPackages "+dir)
		}
	}
	for dir := range ownRoleRowsLookupPackages {
		if !used["ownrole:"+dir] {
			stale = append(stale, "ownRoleRowsLookupPackages "+dir)
		}
	}
	for file := range privilegedScopeFiles {
		if !used["scope:"+file] {
			stale = append(stale, "privilegedScopeFiles "+file)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("remove stale allowlist entries:\n  %s", strings.Join(stale, "\n  "))
	}
}

func TestRLSBypassGateRejectsEachDoor(t *testing.T) {
	cases := map[string]string{
		"call:BypassContext":               `ctx = tenant.BypassContext(ctx)`,
		"call:ContextForOwnRoleRowsLookup": `ctx = tenant.ContextForOwnRoleRowsLookup(ctx, tenant.Scope{})`,
		"privileged-scope":                 `ctx = tenant.WithScope(ctx, tenant.Scope{Role: "platform_admin"})`,
		"bypass-setting":                   `_ = "SELECT set_config('app.bypass_rls', 'true', true)"`,
	}
	for rule, body := range cases {
		src := "package sample\n\nimport (\n\t\"context\"\n\n\t\"" + tenantImportPath + "\"\n)\n\n" +
			"func f(ctx context.Context) context.Context {\n\t" + body + "\n\treturn ctx\n}\n"
		found, err := scanBypassFile(token.NewFileSet(), "internal/modules/sample/sample.go", []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", rule, err)
		}
		bad := bypassViolations(found)
		if len(bad) != 1 || bad[0].rule != rule {
			t.Fatalf("%s: got %v", rule, bad)
		}
	}

	tenantScoped := "package sample\n\nimport \"" + tenantImportPath + "\"\n\n" +
		"var s = tenant.Scope{TenantID: \"t\", Role: \"platform_admin\"}\n"
	found, err := scanBypassFile(token.NewFileSet(), "internal/modules/sample/sample.go", []byte(tenantScoped))
	if err != nil {
		t.Fatal(err)
	}
	if bad := bypassViolations(found); len(bad) != 0 {
		t.Fatalf("a platform_admin scope with a tenant stays on the tenant pool, got %v", bad)
	}
}
