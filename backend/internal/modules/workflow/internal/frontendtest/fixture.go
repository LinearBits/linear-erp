// Package frontendtest checks workflow contracts against the standalone
// frontend when present or the ERP modules mounted by the unified host.
package frontendtest

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func paths(t testing.TB) (repo, workflow string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the workflow test data")
	}
	workflow = filepath.Join(filepath.Dir(file), "../..")
	return filepath.Join(workflow, "../../../.."), workflow
}

func standaloneMissing(t testing.TB, repo string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(repo, "frontend", "apps", "tenants"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return os.IsNotExist(err)
}

type TriggerSample struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Trigger struct {
		Kind      string         `json:"kind"`
		EventType string         `json:"eventType"`
		EntityID  string         `json:"entityId"`
		Payload   map[string]any `json:"payload"`
	} `json:"trigger"`
}

func TriggerSamples(t testing.TB) map[string][]TriggerSample {
	t.Helper()
	repo, workflow := paths(t)
	path := filepath.Join(repo, "frontend/apps/tenants/src/domains/workflow/studio/data/trigger-samples.json")
	if standaloneMissing(t, repo) {
		path = filepath.Join(workflow, "testdata/trigger-samples.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string][]TriggerSample
	if err := json.Unmarshal(data, &samples); err != nil {
		t.Fatal(err)
	}
	return samples
}

func Check(t testing.TB, contract string, payload any) {
	t.Helper()
	repo, workflow := paths(t)
	if !standaloneMissing(t, repo) {
		t.Fatalf("standalone frontend is missing its %s contract", contract)
	}
	var host string
	for _, name := range []string{"linear-bits", "linear-bits"} {
		web := filepath.Join(repo, "..", name, "web")
		if _, err := os.Stat(filepath.Join(web, "node_modules")); os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		host = web
		break
	}
	if host == "" {
		t.Skip("unified frontend tests require npm ci in ../linear-bits/web or ../linear-bits/web")
	}
	input, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	//nolint:gosec // G204: internal test fixture runs local node script.
	cmd := exec.CommandContext(ctx, "node", filepath.Join(workflow, "testdata/unified-workflow.mjs"), contract, host)
	cmd.Dir = repo
	cmd.Stdin = bytes.NewReader(input)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("unified workflow %s: %v\n%s", contract, err, output)
	}
}
