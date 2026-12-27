//go:build integration

package app

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Some rules have a switch in the settings that is off in a new company. A rule
// the company publishes counts from then on, on every server, until it is
// withdrawn or an administrator switches it off.
func TestFlowsSwitches(t *testing.T) {
	c := newFlowCompany(t, 2)
	c.must("a loyalty program", c.create(c.first, "LoyaltyProgram", map[string]any{
		"name": "Regulars", "status": "active", "points_per_unit": 1, "redemption_rate": 0.05,
	}), http.StatusCreated)
	customer := c.must("a customer", c.create(c.first, "Customer", map[string]any{"full_name": "Regular " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	points := func(server string) string {
		t.Helper()
		got := c.must("the points of a sale", c.do(server, "calculateLoyaltyPoints", map[string]any{
			"customer_id": customer, "amount": 100, "channel": "pos",
		}), http.StatusOK)
		return fmt.Sprint(got.data["points_earned"])
	}
	// The other server is told. What it keeps of a switch would last 15 seconds.
	follows := func(what, want string) {
		t.Helper()
		got, until := "", time.Now().Add(10*time.Second)
		for ; got != want; time.Sleep(50 * time.Millisecond) {
			if got = points(c.second); got != want && time.Now().After(until) {
				t.Fatalf("%s: the second server gives %s points, want %s", what, got, want)
			}
		}
	}
	switched := func(on bool) {
		t.Helper()
		got := c.must("switch the loyalty rules", c.do(c.first, "setWorkflowRuleSwitches", map[string]any{"loyalty_rules": on}), http.StatusOK)
		if got.data["loyalty_rules"] != on {
			t.Fatalf("loyalty rules are on: %v, want %v", got.data["loyalty_rules"], on)
		}
	}
	gives := func(points string) rule {
		return rule{reads: []string{"amount"}, answers: []string{"points_earned"}, rows: [][]string{{`> 50`, points}}}
	}

	if got := points(c.second); got != "100" {
		t.Fatalf("a sale of 100 earns %s points without a rule, want 100", got)
	}
	c.put("loyalty.calculate", gives("7"))
	follows("published", "7")
	c.turnOff("loyalty.calculate")
	// 110 is the platform's example, which gives a tenth more at the till.
	follows("withdrawn", "100")
	c.put("loyalty.calculate", gives("7"))
	follows("published again", "7")
	switched(false)
	follows("switched off", "100")
	c.put("loyalty.calculate", gives("9"))
	if got := points(c.first); got != "100" {
		t.Fatalf("publishing switched on what the administrator switched off: %s points", got)
	}
	switched(true)
	follows("switched on again", "9")
	c.turnOff("loyalty.calculate")
	follows("withdrawn while the administrator wants loyalty rules", "110")
}
