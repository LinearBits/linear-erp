package workflow

import (
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestBundleToExport_SkipsPlatformPseudoTables(t *testing.T) {
	bundle := &workflowbundle.Bundle{
		Key: "pos.checkout.validate",
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}},
		},
		Tables: []decisiontable.DecisionTable{
			{ID: "platform-default", Name: "Platform", Content: []byte(`{"nodes":[]}`)},
			{ID: "tbl-1", Name: "Custom", Content: []byte(`{"nodes":[{"id":"a"}]}`)},
		},
	}
	export := bundleToExport(bundle)
	if len(export.Tables) != 1 || export.Tables[0].ID != "tbl-1" {
		t.Fatalf("unexpected export tables: %+v", export.Tables)
	}
}

func TestExportToBundle_RoundTrip(t *testing.T) {
	original := workflowbundle.Export{
		Version:  1,
		LogicKey: "sales.discount_approval",
		Graph:    wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "in", Type: "logic-input"}}},
		Tables: []workflowbundle.RevisionTable{
			{ID: "t1", Name: "Rules", Content: []byte(`{"nodes":[]}`)},
		},
	}
	bundle, err := exportToBundle("sales.discount_approval", original)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Tables) != 1 || bundle.Tables[0].Name != "Rules" {
		t.Fatalf("unexpected bundle: %+v", bundle.Tables)
	}
}
