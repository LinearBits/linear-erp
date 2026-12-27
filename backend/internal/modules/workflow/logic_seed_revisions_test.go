package workflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// updateSeedRevisionsEnv, when set to 1, makes
// TestDevelopmentSeedPublishesItsLogicRules rewrite the seeded revision rows
// instead of comparing with them:
//
//	UPDATE_LOGIC_SEED_REVISIONS=1 go test . -run TestDevelopmentSeedPublishesItsLogicRules
const updateSeedRevisionsEnv = "UPDATE_LOGIC_SEED_REVISIONS"

// The shared tenant bundle the development seed loads, relative to the ERP
// module root, and the files of one company in it. Revisions are seeded through the stub loader, which
// picks up any stub/<domain>/<table>.json without a seed step of its own.
const (
	devSeedCompaniesDir = "db/seed/data/tenants/LINEARBITS/companies"
	seedTablesFile      = "ops/decision_tables.json"
	seedWorkflowsFile   = "ops/workflows.json"
	seedUserRolesFile   = "auth/user_roles.json"
	seedRevisionsFile   = "stub/workflow/code_revisions.json"
)

// seedDecisionTable, seedWorkflow and seedRevision are the columns of the
// seed rows this test reads and writes.
type seedDecisionTable struct {
	ID                  string          `json:"id"`
	TenantID            string          `json:"tenant_id"`
	CompanyID           string          `json:"company_id"`
	LogicKey            string          `json:"logic_key"`
	Name                string          `json:"name"`
	Description         string          `json:"description"`
	Content             json.RawMessage `json:"content"`
	PublishedRevisionID string          `json:"published_revision_id"`
	DraftStatus         string          `json:"draft_status"`
	UpdatedAt           string          `json:"updated_at"`
}

type seedWorkflow struct {
	ID          string                `json:"id"`
	TenantID    string                `json:"tenant_id"`
	CompanyID   string                `json:"company_id"`
	Kind        string                `json:"kind"`
	LogicKey    string                `json:"logic_key"`
	LogicStatus string                `json:"logic_status"`
	Data        wftypes.WorkflowGraph `json:"data"`
	UpdatedAt   string                `json:"updated_at"`
}

type seedRevision struct {
	ID             string                         `json:"id"`
	TenantID       string                         `json:"tenant_id"`
	CompanyID      string                         `json:"company_id"`
	ResourceType   string                         `json:"resource_type"`
	ResourceID     string                         `json:"resource_id"`
	RevisionNumber int                            `json:"revision_number"`
	ScopeLevel     string                         `json:"scope_level"`
	Status         string                         `json:"status"`
	Content        workflowbundle.RevisionContent `json:"content"`
	ContentHash    string                         `json:"content_hash"`
	ChangeSummary  string                         `json:"change_summary"`
	CreatedByID    string                         `json:"created_by_id"`
	CreatedAt      string                         `json:"created_at"`
	SubmittedByID  string                         `json:"submitted_by_id"`
	SubmittedAt    string                         `json:"submitted_at"`
	ApprovedByID   string                         `json:"approved_by_id"`
	ApprovedAt     string                         `json:"approved_at"`
}

// seededRule is one logic rule a demo company is seeded with as published.
type seededRule struct {
	logicKey string
	graph    wftypes.WorkflowGraph
	tables   []seedDecisionTable
	// revisionID is the id of the rule's seeded revision. Seed ids are
	// readable and stable: the rule's table (or workflow) id with a rev- prefix.
	revisionID string
	seededAt   string
}

// repoPath resolves a path that is relative to the repository root;
// backend/internal/modules/workflow is four directories below it.
func repoPath(t *testing.T, relative string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	// The ERP module root (backend/erp): relative names its own db/ tree.
	return filepath.Join(filepath.Dir(file), "..", "..", "..", filepath.FromSlash(relative))
}

func readSeedFile(t *testing.T, path string, rows any) bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, rows); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return true
}

// publishedSeedRules collects the rules a company's seed marks as published:
// its decision tables with draft_status "published" and its logic workflows
// with logic_status "published", grouped by logic key.
func publishedSeedRules(t *testing.T, companyDir string) (rules []*seededRule, tables []seedDecisionTable, owner string) {
	t.Helper()
	var workflows []seedWorkflow
	readSeedFile(t, filepath.Join(companyDir, seedTablesFile), &tables)
	readSeedFile(t, filepath.Join(companyDir, seedWorkflowsFile), &workflows)

	byKey := map[string]*seededRule{}
	rule := func(logicKey string) *seededRule {
		if byKey[logicKey] == nil {
			byKey[logicKey] = &seededRule{logicKey: logicKey}
			rules = append(rules, byKey[logicKey])
		}
		return byKey[logicKey]
	}
	for _, table := range tables {
		if table.DraftStatus != "published" {
			continue
		}
		r := rule(table.LogicKey)
		r.tables = append(r.tables, table)
		if r.revisionID == "" {
			r.revisionID, r.seededAt = "rev-"+strings.TrimPrefix(table.ID, "dt-"), table.UpdatedAt
		}
	}
	// The company administrator publishes the company's rules (the seed has
	// no starter workflows to take an author from); a company without one in
	// the bundle has its rules published by the tenant administrator.
	owner = firstSeedRoleHolder(t, filepath.Join(companyDir, seedUserRolesFile), "company_admin")
	if owner == "" {
		tenantDir := filepath.Dir(filepath.Dir(companyDir))
		owner = firstSeedRoleHolder(t, filepath.Join(tenantDir, seedUserRolesFile), "tenant_admin")
	}
	for _, wf := range workflows {
		if wf.Kind != "logic" || wf.LogicStatus != "published" {
			continue
		}
		r := rule(wf.LogicKey)
		r.graph = wf.Data
		if r.revisionID == "" {
			r.revisionID, r.seededAt = "rev-"+strings.TrimPrefix(wf.ID, "wf-logic-"), wf.UpdatedAt
		}
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].revisionID < rules[j].revisionID })
	return rules, tables, owner
}

// firstSeedRoleHolder is the first account holding roleType in a seed user_roles file.
func firstSeedRoleHolder(t *testing.T, path, roleType string) string {
	t.Helper()
	var userRoles []struct {
		MemberID   string `json:"member_id"`
		AuthUserID string `json:"auth_user_id"`
		RoleType   string `json:"role_type"`
	}
	readSeedFile(t, path, &userRoles)
	for _, ur := range userRoles {
		uid := ur.MemberID
		if uid == "" {
			uid = ur.AuthUserID
		}
		if ur.RoleType == roleType && uid != "" {
			return uid
		}
	}
	return ""
}

// revisionContent is what publishing the seeded rule would snapshot: the
// editor bundle of the rule (its graph and its tables) reduced by the snapshot
// the publish itself takes. tags are those its revision has already: they are
// no part of what is compared. Without any it gets the links of the catalog.
func (r *seededRule) revisionContent(tags []string) workflowbundle.RevisionContent {
	bundle := &workflowbundle.Bundle{Key: r.logicKey, Graph: r.graph}
	for _, table := range r.tables {
		bundle.Tables = append(bundle.Tables, decisiontable.DecisionTable{
			ID: table.ID, LogicKey: table.LogicKey, Name: table.Name, Description: table.Description, Content: table.Content,
		})
	}
	enrichLogicBundleTags(bundle, r.logicKey)
	if tags != nil {
		bundle.Graph.Tags = tags
	}
	return workflowbundle.Snapshot(bundle)
}

// seedRevisionRow is the published revision row of a seeded rule.
func seedRevisionRow(t *testing.T, r *seededRule, tenantID, companyID, owner string, tags []string) seedRevision {
	t.Helper()
	content := r.revisionContent(tags)
	encoded, err := json.Marshal(content)
	if err != nil {
		t.Fatalf("encode the revision of %s: %v", r.logicKey, err)
	}
	// Stored as the encoding the hash covers, so the row reads back equal.
	if err := json.Unmarshal(encoded, &content); err != nil {
		t.Fatalf("decode the revision of %s: %v", r.logicKey, err)
	}
	hash := sha256.Sum256(encoded)
	return seedRevision{
		ID: r.revisionID, TenantID: tenantID, CompanyID: companyID,
		ResourceType: coderevision.ResourceLogic, ResourceID: r.logicKey, RevisionNumber: 1,
		ScopeLevel: "company", Status: string(coderevision.StatusPublished),
		Content: content, ContentHash: hex.EncodeToString(hash[:]),
		ChangeSummary: "Seeded as the published version of the demo rule",
		CreatedByID:   owner, CreatedAt: r.seededAt,
		SubmittedByID: owner, SubmittedAt: r.seededAt,
		ApprovedByID: owner, ApprovedAt: r.seededAt,
	}
}

func encodeSeedRows(t *testing.T, rows any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rows); err != nil {
		t.Fatalf("encode seed rows: %v", err)
	}
	return buf.Bytes()
}

// TestDevelopmentSeedPublishesItsLogicRules keeps the demo companies' logic
// rules live. Production executes a company rule only through a published
// revision (code_revisions); the row flags "published" on a decision table or
// a logic workflow are what the editor shows and nothing more. A seed that
// sets the flags without the revision gives a demo company rules that look
// published and never run.
func TestDevelopmentSeedPublishesItsLogicRules(t *testing.T) {
	companiesDir := repoPath(t, devSeedCompaniesDir)
	privateDir, configured := os.LookupEnv("SEED_PRIVATE_DATA_DIR")
	if _, err := os.Stat(companiesDir); os.IsNotExist(err) {
		if !configured {
			privateDir = repoPath(t, "../../linear-private/linear-erp/backend/db/seed/data")
		}
		if strings.TrimSpace(privateDir) == "" {
			t.Skip("the private development seed is disabled")
		}
		companiesDir = filepath.Join(privateDir, "tenants", "LINEARBITS", "companies")
	}
	companies, err := os.ReadDir(companiesDir)
	if os.IsNotExist(err) && !configured {
		t.Skipf("the development seed is not part of this checkout: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	update := os.Getenv(updateSeedRevisionsEnv) == "1"

	seeded := 0
	for _, company := range companies {
		if !company.IsDir() {
			continue
		}
		companyDir := filepath.Join(companiesDir, company.Name())
		rules, tables, owner := publishedSeedRules(t, companyDir)
		if len(rules) == 0 {
			continue
		}
		seeded += len(rules)

		path := filepath.Join(companyDir, filepath.FromSlash(seedRevisionsFile))
		var stored []seedRevision
		readSeedFile(t, path, &stored)
		tagsOf := map[string][]string{}
		for _, revision := range stored {
			tagsOf[revision.ID] = revision.Content.Graph.Tags
		}

		want := make([]seedRevision, 0, len(rules))
		revisionOf := map[string]string{}
		for _, rule := range rules {
			tenantID, companyID := "", ""
			if len(rule.tables) > 0 {
				tenantID, companyID = rule.tables[0].TenantID, rule.tables[0].CompanyID
			}
			if tenantID == "" || companyID == "" || owner == "" {
				t.Fatalf("%s: rule %s has no tenant, company or owner to seed its revision for", company.Name(), rule.logicKey)
			}
			if LogicCatalogEntryByKey(rule.logicKey) == nil {
				t.Errorf("%s: seeded rule %s is not a catalog key", company.Name(), rule.logicKey)
			}
			want = append(want, seedRevisionRow(t, rule, tenantID, companyID, owner, tagsOf[rule.revisionID]))
			revisionOf[rule.logicKey] = rule.revisionID
		}
		encoded := encodeSeedRows(t, want)

		if update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("create %s: %v", filepath.Dir(path), err)
			}
			if err := os.WriteFile(path, encoded, 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			t.Logf("wrote %d revisions to %s", len(want), path)
		} else {
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%s: %d rules are seeded as published but have no revision rows (%v); write them with %s=1 go test . -run %s",
					company.Name(), len(rules), err, updateSeedRevisionsEnv, t.Name())
			}
			if !bytes.Equal(got, encoded) {
				t.Errorf("%s: %s does not publish what the seeded rules hold; rewrite it with %s=1 go test . -run %s",
					company.Name(), seedRevisionsFile, updateSeedRevisionsEnv, t.Name())
			}
		}

		// A published table names the revision that holds its published copy.
		for _, table := range tables {
			if table.DraftStatus == "published" && table.PublishedRevisionID != revisionOf[table.LogicKey] {
				t.Errorf("%s: decision table %s has published_revision_id %q, want %q (set it in %s)",
					company.Name(), table.ID, table.PublishedRevisionID, revisionOf[table.LogicKey], seedTablesFile)
			}
		}
	}
	if seeded == 0 {
		t.Fatal("the development seed publishes no logic rule: the demo companies would only ever run the platform templates")
	}
}
