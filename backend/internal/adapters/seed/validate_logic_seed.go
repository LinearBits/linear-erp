package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// knownLogicCatalogKeys is populated at init from the workflow logic catalog via code generation
// manifest sync. For validate we load keys from seed manifest JSON when present.
func validateDecisionTableLogicKeys(seedDataDir, profile string) error {
	keys, err := loadManifestLogicKeys(seedDataDir)
	if err != nil || len(keys) == 0 {
		//nolint:nilerr // skip optional manifest validation when absent
		return nil
	}
	keySet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		keySet[k] = struct{}{}
	}
	data, err := readMergedFile(seedDataDir, profile, "ops/decision_tables.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var tables []struct {
		ID       string `json:"id"`
		LogicKey string `json:"logic_key"`
	}
	if err := json.Unmarshal(data, &tables); err != nil {
		return fmt.Errorf("ops/decision_tables.json: invalid JSON: %w", err)
	}
	for _, t := range tables {
		if t.LogicKey == "" {
			continue
		}
		if _, ok := keySet[t.LogicKey]; !ok {
			return fmt.Errorf(
				"ops/decision_tables.json: logic_key %q (id %q) is not in logic catalog manifest",
				t.LogicKey,
				t.ID,
			)
		}
	}
	return nil
}

func validateWorkflowLogicKeys(seedDataDir, profile string) error {
	keys, err := loadManifestLogicKeys(seedDataDir)
	if err != nil || len(keys) == 0 {
		//nolint:nilerr // skip optional manifest validation when absent
		return nil
	}
	keySet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		keySet[k] = struct{}{}
	}
	data, err := readMergedFile(seedDataDir, profile, "ops/workflows.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var workflows []struct {
		ID       string  `json:"id"`
		Kind     string  `json:"kind"`
		LogicKey *string `json:"logic_key"`
	}
	if err := json.Unmarshal(data, &workflows); err != nil {
		return fmt.Errorf("ops/workflows.json: invalid JSON: %w", err)
	}
	for _, w := range workflows {
		if w.Kind != "logic" || w.LogicKey == nil || *w.LogicKey == "" {
			continue
		}
		if _, ok := keySet[*w.LogicKey]; !ok {
			return fmt.Errorf(
				"ops/workflows.json: logic_key %q (id %q) is not in logic catalog manifest",
				*w.LogicKey,
				w.ID,
			)
		}
	}
	return nil
}

func validateTenantLogicTemplates(seedDataDir, profile string) error {
	keys, err := loadManifestLogicKeys(seedDataDir)
	if err != nil || len(keys) == 0 {
		//nolint:nilerr // skip optional manifest validation when absent
		return nil
	}
	keySet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		keySet[k] = struct{}{}
	}
	data, err := readMergedFile(seedDataDir, profile, "tenant/tenant_logic_templates.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var templates []struct {
		ID       string `json:"id"`
		TenantID string `json:"tenant_id"`
		LogicKey string `json:"logic_key"`
	}
	if err := json.Unmarshal(data, &templates); err != nil {
		return fmt.Errorf("tenant/tenant_logic_templates.json: invalid JSON: %w", err)
	}
	for _, t := range templates {
		if t.LogicKey == "" {
			continue
		}
		if _, ok := keySet[t.LogicKey]; !ok {
			return fmt.Errorf(
				"tenant/tenant_logic_templates.json: logic_key %q (id %q) is not in logic catalog manifest",
				t.LogicKey,
				t.ID,
			)
		}
		if t.TenantID == "" {
			return fmt.Errorf("tenant/tenant_logic_templates.json: missing tenant_id for %q", t.ID)
		}
	}
	return nil
}

func validatePlatformWorkflowTemplates(seedDataDir, profile string) error {
	path := filepath.Join(seedDataDir, profile, "platform", "platform_workflow_templates.json")
	//nolint:gosec // G703: local seed validation file read.
	raw, err := os.ReadFile(path) // #nosec G304 -- dev seed path
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var rows []struct {
		TemplateKey string          `json:"template_key"`
		Category    string          `json:"category"`
		Data        json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("platform_workflow_templates.json: invalid JSON: %w", err)
	}
	for _, row := range rows {
		if row.Category == "approval" || len(row.Data) == 0 {
			continue
		}
		var data struct {
			Nodes []struct {
				Type string `json:"type"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal(row.Data, &data); err != nil {
			return fmt.Errorf("platform_workflow_templates.json: template %q data: %w", row.TemplateKey, err)
		}
		for _, node := range data.Nodes {
			switch node.Type {
			case "trigger", "action":
				return fmt.Errorf(
					"platform_workflow_templates.json: template %q uses legacy React-flow node type %q; run scripts/backend/generate_logic_seed_pack.py",
					row.TemplateKey,
					node.Type,
				)
			}
		}
	}
	return nil
}

func validateTenantWorkflowTemplates(seedDataDir, profile string) error {
	platformPath := filepath.Join(seedDataDir, profile, "platform", "platform_workflow_templates.json")
	//nolint:gosec // G703: local seed validation platform file read.
	platformRaw, err := os.ReadFile(platformPath) // #nosec G304 -- dev seed path
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var platformRows []struct {
		ID          string `json:"id"`
		TemplateKey string `json:"template_key"`
	}
	if err := json.Unmarshal(platformRaw, &platformRows); err != nil {
		return fmt.Errorf("platform_workflow_templates.json: invalid JSON: %w", err)
	}
	platformIDs := make(map[string]struct{}, len(platformRows))
	for _, row := range platformRows {
		if row.ID != "" {
			platformIDs[row.ID] = struct{}{}
		}
	}

	data, err := readMergedFile(seedDataDir, profile, "tenant/tenant_workflow_templates.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var templates []struct {
		ID                       string `json:"id"`
		TenantID                 string `json:"tenant_id"`
		TemplateKey              string `json:"template_key"`
		SourcePlatformTemplateID string `json:"source_platform_template_id"`
	}
	if err := json.Unmarshal(data, &templates); err != nil {
		return fmt.Errorf("tenant/tenant_workflow_templates.json: invalid JSON: %w", err)
	}
	for _, t := range templates {
		if t.TenantID == "" {
			return fmt.Errorf("tenant/tenant_workflow_templates.json: missing tenant_id for %q", t.ID)
		}
		if t.SourcePlatformTemplateID != "" {
			if _, ok := platformIDs[t.SourcePlatformTemplateID]; !ok {
				return fmt.Errorf(
					"tenant/tenant_workflow_templates.json: source_platform_template_id %q (id %q) not in platform catalog",
					t.SourcePlatformTemplateID,
					t.ID,
				)
			}
		}
	}
	return nil
}

func loadManifestLogicKeys(seedDataDir string) ([]string, error) {
	path := findManifestJSON(seedDataDir)
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- dev seed manifest path
	if err != nil {
		return nil, err
	}
	var manifest struct {
		ExistingCatalogKeys []string `json:"existing_catalog_keys"`
		Tier1Keys           []struct {
			Key string `json:"key"`
		} `json:"tier1_keys"`
		Tier2Keys []struct {
			Key string `json:"key"`
		} `json:"tier2_keys"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	out := append([]string{}, manifest.ExistingCatalogKeys...)
	for _, item := range manifest.Tier1Keys {
		out = append(out, item.Key)
	}
	for _, item := range manifest.Tier2Keys {
		out = append(out, item.Key)
	}
	return out, nil
}

func findManifestJSON(seedDataDir string) string {
	candidates := []string{
		filepath.Join(seedDataDir, "..", "manifests", "logic-workflow-stub-manifest.json"),
		filepath.Join(seedDataDir, "manifests", "logic-workflow-stub-manifest.json"),
	}
	for _, p := range candidates {
		//nolint:gosec // G703: local seed validation path check.
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
