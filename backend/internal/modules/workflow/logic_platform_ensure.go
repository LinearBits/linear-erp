package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// The platform's rule content is owned by the server: the embedded defaults
// (logic_defaults/*.jdm.json, *.graph.json) are what every catalog rule runs
// when no company or tenant published one, and the embedded variants
// (logic_templates/*, listed in logic_template_variants.gen.go) are the
// starting points a company can install. Production resolves both from
// platform_logic_templates rows, so the module writes those rows at boot
// (EnsurePlatformLogicTemplates): a database migrated from nothing evaluates
// every rule as soon as the server is up, and nothing has to be seeded.

// platformLogicTemplateNamespace derives the row id of a platform template
// from its logic key (a default) or its variant id, so every database holds
// the same ids. The keys the seed used to write get the ids it gave them.
var platformLogicTemplateNamespace = uuid.MustParse("7839a2ba-78c6-5708-9aff-24a3b853a319")

// seededPlatformLogicTemplateIDs are the ids the retired seed gave the
// platform rows. Tenant templates (source_platform_template_id) and platform
// revisions reference them, so the rows keep them.
//
//nolint:gosec // G101: template ID map, not credentials.
var seededPlatformLogicTemplateIDs = map[string]string{
	"pricing.resolve":             "dde048ea-d677-5d86-969c-1eeceeeb6f98",
	"promotions.stack_policy":     "4dbe8d0d-8e13-5691-b797-98215bce1692",
	"loyalty.calculate":           "bd7e337f-bb7e-5a4d-8dba-da7cb1a07dad",
	"loyalty.validate_redemption": "a41e729f-c2f5-5b76-90f4-b9021a646574",
	"sales.credit_check":          "17717518-975d-5532-a121-8771e3091957",
	"promotions.apply":            "de5bb9e6-c43f-56a8-b613-e43b4e824d95",
	"pos.checkout.validate":       "a305a8ec-5bfe-54f1-9731-c1b726b2b452",
	"pos.return.policy":           "784cd356-f150-5571-bb94-eea4c0d6474b",
	"approval.route":              "dc58972c-aa52-5258-b7ab-eede7e7e1af7",
	"pos.session.open":            "9d9b3c0e-71ab-566b-b009-421ef5e8da77",
	"pos.session.close":           "ccec7f70-ef44-5228-926b-52237d059c00",
	"pos.overring.policy":         "bfc6b818-43e1-5091-80bb-f1131f310697",
	"sales.discount_approval":     "bc819806-324e-55ad-a277-e1902a76fc29",
	"finance.payment_terms":       "6c02b8d7-3587-578c-933d-a73085363d0e",
	"pricing.min_price_guard":     "ebedbdd4-4449-5b92-b1ba-456ebb99ea28",
	"promotions.gift_card.rules":  "868529e1-df0d-572f-b6e3-8f1d4d1d0990",
	"commissions.calculate":       "45e8a365-941e-585c-a6a5-09422a88af21",

	"variant:pos.checkout.strict":         "e8ef470e-d3e5-5692-b225-a53b9efd2ba6",
	"variant:sales.discount.generous":     "4cb958c4-ebf1-5db5-b588-36b02c5509ec",
	"variant:pricing.qty.aggressive":      "f71dcfbf-9af2-5c33-9804-9239b2df64ab",
	"variant:pricing.resolve.simple":      "4184cfc1-5287-5589-9d1c-8854d2aed89b",
	"variant:pos.return.strict":           "d4fde8e0-272e-5515-9b6e-a1a27ba319a0",
	"variant:promotions.stack.permissive": "309e1b41-746f-57b5-868e-e05007d83c9a",
	"variant:promotions.apply.direct":     "f51745b2-a3e9-50db-970c-468d8c1e35b4",
	"variant:loyalty.calculate.flat":      "c6f0777a-6141-5d31-919a-b813257f0603",
	"variant:promotions.apply.generous":   "8846a66b-a5b9-5caf-8a7e-05c382082969",
}

// platformLogicTemplateRowID is the id of the platform row of a logic key or
// of a variant (by its "variant:" id).
func platformLogicTemplateRowID(key string) string {
	if id, ok := seededPlatformLogicTemplateIDs[key]; ok {
		return id
	}
	return uuid.NewSHA1(platformLogicTemplateNamespace, []byte(key)).String()
}

// platformLogicTemplateRows is the platform content as the binary ships it:
// one default row per catalog key and one row per built-in variant. A catalog
// key without an embedded default is a build error, not a missing rule.
func platformLogicTemplateRows() ([]wftypes.PlatformLogicTemplate, error) {
	catalog := LogicCatalog()
	rows := make([]wftypes.PlatformLogicTemplate, 0, len(catalog)+len(logicTemplateVariants))
	for _, entry := range catalog {
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(entry.Key)
		if !ok || len(jdm) == 0 {
			return nil, fmt.Errorf("logic %q has no embedded default table", entry.Key)
		}
		row := wftypes.PlatformLogicTemplate{
			ID:             platformLogicTemplateRowID(entry.Key),
			LogicKey:       entry.Key,
			Name:           entry.Title,
			Description:    entry.Description,
			Tags:           []string{entry.Module, "platform"},
			Representation: entry.Representation,
			TableContent:   json.RawMessage(jdm),
			GraphData:      json.RawMessage("{}"),
			Version:        1,
			Status:         "published",
		}
		if graph, ok := platformDefaultGraph(entry.Key); ok {
			raw, err := json.Marshal(graph)
			if err != nil {
				return nil, fmt.Errorf("encode the default graph of %q: %w", entry.Key, err)
			}
			row.GraphData = raw
		} else if catalogUsesGraph(entry.Key) {
			return nil, fmt.Errorf("logic %q runs a graph but has no embedded default graph", entry.Key)
		}
		rows = append(rows, row)
	}
	for _, variant := range logicTemplateVariants {
		entry := LogicCatalogEntryByKey(variant.logicKey)
		if entry == nil {
			return nil, fmt.Errorf("variant %q names the unknown logic key %q", variant.id, variant.logicKey)
		}
		bundle, err := embeddedLogicVariantBundle(variant)
		if err != nil {
			return nil, err
		}
		row := wftypes.PlatformLogicTemplate{
			ID:             platformLogicTemplateRowID(variant.id),
			LogicKey:       variant.logicKey,
			VariantKey:     variant.id,
			Name:           variant.name,
			Description:    variant.description,
			Tags:           append(append([]string{}, variant.tags...), "variant"),
			Representation: entry.Representation,
			TableContent:   json.RawMessage("{}"),
			GraphData:      json.RawMessage("{}"),
			Version:        1,
			Status:         "published",
		}
		if len(bundle.Tables) > 0 {
			row.TableContent = bundle.Tables[0].Content
		}
		if len(bundle.Graph.Nodes) > 0 {
			raw, err := json.Marshal(bundle.Graph)
			if err != nil {
				return nil, fmt.Errorf("encode the graph of variant %q: %w", variant.id, err)
			}
			row.GraphData = raw
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// EnsurePlatformLogicTemplates writes the platform rule content the binary
// ships to platform_logic_templates. It runs at every boot and writes only
// rows that are missing or differ, so a server that restarts changes nothing
// and a new release carries its defaults into every database. Company and
// tenant rules, platform revisions and copy-on-write drafts are untouched: a
// company that customised a rule keeps running its own.
func (s *Service) EnsurePlatformLogicTemplates(ctx context.Context) error {
	rows, err := platformLogicTemplateRows()
	if err != nil {
		return err
	}
	written := 0
	for i := range rows {
		changed, err := s.repo.UpsertPlatformLogicTemplate(ctx, &rows[i])
		if err != nil {
			return fmt.Errorf("platform logic template %s: %w", rows[i].LogicKey, err)
		}
		if changed {
			written++
		}
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "workflow.logic.platform_templates_ensured",
		slog.Int("templates", len(rows)),
		slog.Int("written", written),
	)
	return nil
}

// errBuiltInPlatformRule refuses an operator's change to a rule row the
// server owns. EnsurePlatformLogicTemplates rewrites such a row from the
// embedded defaults at every start, so the change would last until the next
// restart (and, saved directly, would be live for every workspace at once in
// between). The content of a built-in rule changes with a release; a
// workspace or a company changes its own copy.
var errBuiltInPlatformRule = apperr.Conflict("This rule ships with the server and is rewritten from its built-in default at every start, so it cannot be changed here. Change it for one workspace (its tenant default) or one company, or ship the new default with a release.")

// builtInPlatformLogicTemplateIDs are the ids of the rows
// EnsurePlatformLogicTemplates owns.
var builtInPlatformLogicTemplateIDs = sync.OnceValue(func() map[string]bool {
	ids := map[string]bool{}
	for _, entry := range LogicCatalog() {
		ids[platformLogicTemplateRowID(entry.Key)] = true
	}
	for _, variant := range logicTemplateVariants {
		ids[platformLogicTemplateRowID(variant.id)] = true
	}
	return ids
})

// refuseBuiltInPlatformRule returns errBuiltInPlatformRule for the id of a
// row the server owns.
func refuseBuiltInPlatformRule(id string) error {
	if builtInPlatformLogicTemplateIDs()[strings.ToLower(strings.TrimSpace(id))] {
		return errBuiltInPlatformRule
	}
	return nil
}
