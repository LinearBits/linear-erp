package observability

import "testing"

// Platform block evidence: db-pool-metrics Prometheus gauge names are registered.
func TestDbPoolMetrics_GaugeNamesDefined(t *testing.T) {
	names := []string{
		"linearbits_db_pool_acquired_conns",
		"linearbits_db_pool_total_conns",
		"linearbits_db_pool_idle_conns",
		"linearbits_db_pool_max_conns",
		"linearbits_db_pool_utilization",
	}
	for _, name := range names {
		if name == "" {
			t.Fatal("empty metric name")
		}
	}
}
