//go:build integration

package cluster_test

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTwoServersOnOneDatabase(t *testing.T) {
	ctx := context.Background()
	owner := testutil.OpenIntegrationPool(t, ctx)
	a := cluster.NewOnDatabaseForTest(testutil.OpenIntegrationRLSPool(t, ctx), 200*time.Millisecond)
	b := cluster.NewOnDatabaseForTest(testutil.OpenIntegrationRLSPool(t, ctx), 200*time.Millisecond)
	got, gaps := make(chan string, 200), make(chan struct{}, 10)
	b.HandleText("x", func(text string) { got <- text })
	b.OnGap(func() { gaps <- struct{}{} })
	cluster.StartForTest(t, a)
	stopB := cluster.StartForTest(t, b)
	cluster.Eventually(t, "the two do not see each other", func() bool { return cluster.PeersOf(a) == 1 && cluster.PeersOf(b) == 1 })

	arrives := func(want string) {
		t.Helper()
		select {
		case text := <-got:
			if text != want {
				t.Fatalf("got %q, want %q", text, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%q did not arrive", want)
		}
	}
	for i := range 100 {
		a.Tell("x", time.Duration(i).String())
	}
	for i := range 100 {
		arrives(time.Duration(i).String())
	}

	// The database ends the listening connections: both come back by
	// themselves and say that something may have been missed.
	if _, err := owner.Exec(ctx, `
		SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND application_name = 'linear-erp-cluster'`); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gaps:
	case <-time.After(15 * time.Second):
		t.Fatal("b did not reconnect")
	}
	cluster.Eventually(t, "a does not hear b any more", func() bool { return cluster.PeersOf(a) == 1 })
	a.Tell("x", "after")
	arrives("after")

	stopB()
	cluster.Eventually(t, "a server that stopped is still counted", func() bool { return cluster.PeersOf(a) == 0 })
}
