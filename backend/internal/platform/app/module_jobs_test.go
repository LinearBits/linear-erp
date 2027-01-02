package app

import (
	"reflect"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A module that wraps a plugin and does not pass its jobs on keeps them from
// the server, which starts only what the module itself offers. Nobody notices:
// subscriptions were never billed and assets never depreciated by themselves.
func TestNoModuleKeepsAJobFromTheServer(t *testing.T) {
	w, err := wireOfflineModuleServices(openAPICfg())
	if err != nil {
		t.Fatal(err)
	}
	registry, _, err := registerModulesAndFunctions(w.deps, w.services)
	if err != nil {
		t.Fatal(err)
	}
	offered := func(v any) []string {
		jobs, ok := v.(pluginkit.JobRegistrar)
		if !ok {
			return nil
		}
		var names []string
		jobs.RegisterJobs(pluginkit.BackgroundJobDeps{Pool: w.pool}, func(job pluginkit.BackgroundJobSpec) {
			names = append(names, job.Name)
		})
		slices.Sort(names)
		return names
	}
	var all []string
	for _, m := range registry.Modules() {
		started := offered(m)
		all = append(all, started...)
		v := reflect.Indirect(reflect.ValueOf(m))
		for i := range v.NumField() {
			if f := v.Type().Field(i); !f.Anonymous || !f.IsExported() || !v.Field(i).CanInterface() {
				continue
			}
			for _, name := range offered(v.Field(i).Interface()) {
				if !slices.Contains(started, name) {
					t.Errorf("%s has the job %s and does not tell the server", m.Name(), name)
				}
			}
		}
	}
	for _, name := range []string{"subscription-renewals", "depreciation-run", "exchange-rates"} {
		if !slices.Contains(all, name) {
			t.Errorf("no module offers %s; the server starts %v", name, all)
		}
	}
}
