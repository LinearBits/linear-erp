package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// The guard before every function and the list of a company's rules both ask
// the registry which record a call is about.
func TestDescribeSaysWhichRecordACallIsAbout(t *testing.T) {
	r := NewRegistry()
	plain := func(context.Context, json.RawMessage) (any, error) { return nil, nil }
	r.RegisterFunc("collectLayaway", plain, WithPermission("pos", "edit"), WithRecord("SalesOrder", "sales_order_id"))
	r.RegisterFunc("receiveTransfer", plain, WithPermission("stocktransfer", "edit"), WithLifecycle(Lifecycle{Entity: "StockTransfer", IDKey: "transfer_id"}))
	r.RegisterFunc("countStock", plain, WithPermission("stocklevel", "edit"), WithWholeCompany())

	collect, ok := r.Describe("collectLayaway")
	require.True(t, ok)
	require.Equal(t, RecordKey{Entity: "SalesOrder", IDKey: "sales_order_id"}, collect.About)
	require.Nil(t, collect.Record)

	receive, _ := r.Describe("receiveTransfer")
	require.Equal(t, "transfer_id", receive.Record.IDKey)
	require.Equal(t, RecordKey{}, receive.About)

	count, _ := r.Describe("countStock")
	require.Equal(t, RecordKey{}, count.About)
	require.Equal(t, BranchRuleWholeCompany, count.Branches)

	_, ok = r.Describe("noSuchFunction")
	require.False(t, ok)

	var seen Call
	r.SetCallGuard(func(_ context.Context, call Call) (json.RawMessage, error) {
		seen = call
		return json.RawMessage(`{"filled":true}`), nil
	})
	r.RegisterFunc("echo", func(_ context.Context, payload json.RawMessage) (any, error) { return string(payload), nil }, WithRecord("Sale", "sale_id"))
	out, err := r.Dispatch(context.Background(), "echo", json.RawMessage(`{}`))
	require.NoError(t, err)
	require.Equal(t, `{"filled":true}`, out)
	require.Equal(t, RecordKey{Entity: "Sale", IDKey: "sale_id"}, seen.About)
}
