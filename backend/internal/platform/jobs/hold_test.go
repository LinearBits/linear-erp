package jobs

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func hold(t *testing.T, keys ...string) {
	t.Helper()
	if err := Hold(keys); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Hold(nil) })
}

func TestAJobOnHoldRunsOnlyWhenAnOperatorStartsIt(t *testing.T) {
	hold(t, "depreciation-run")
	s := startServer(memoryLedger{}, at(25, 9, 0))
	s.key = "depreciation-run"
	s.upTo(at(26, 9, 0))
	assertRuns(t, s)
	s.look(context.Background(), true)
	s.upTo(at(27, 9, 0))
	if len(s.ran) != 1 {
		t.Fatalf("ran at %v, want only when an operator started it", s.ran)
	}

	daily := 2 * time.Hour
	_, unregister := registerRunnable("depreciation-run", &daily)
	defer unregister()
	if next, ok := NextDailyRun("depreciation-run", nil, at(25, 9, 0)); ok {
		t.Errorf("a job on hold runs next at %v", next)
	}

	hold(t)
	s.upTo(at(28, 2, 0))
	if len(s.ran) != 3 {
		t.Fatalf("ran at %v, want the missed night and the next one after the hold", s.ran)
	}
}

func TestHoldRefusesANameThatIsNoNightlyJob(t *testing.T) {
	hold(t, "depreciation-run")
	err := Hold([]string{"subscription-renewals", "depreciations"})
	if err == nil || !strings.Contains(err.Error(), `"depreciations"`) || !strings.Contains(err.Error(), "depreciation-run") {
		t.Fatalf("a misspelled hold was answered with %v", err)
	}
	if !OnHold("depreciation-run") || OnHold("subscription-renewals") {
		t.Error("a refused list changed what is on hold")
	}
}

// The list is what an operator can hold back, so a new nightly job has to be on
// it.
func TestEveryNightlyJobCanBeHeldBack(t *testing.T) {
	call := regexp.MustCompile(`jobs\.RunDailyAt\(ctx, .+?, "([^"]+)"`)
	var found []string
	err := filepath.WalkDir(filepath.Join("..", "..", "modules"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		calls := call.FindAllStringSubmatch(string(src), -1)
		if all := strings.Count(string(src), "jobs.RunDailyAt("); all != len(calls) {
			t.Errorf("%s starts %d nightly jobs, and this test can read the names of %d", path, all, len(calls))
		}
		for _, m := range calls {
			found = append(found, m[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	if !slices.Equal(found, dailyJobs) {
		t.Errorf("the modules run %v, an operator can hold back %v", found, dailyJobs)
	}
}
