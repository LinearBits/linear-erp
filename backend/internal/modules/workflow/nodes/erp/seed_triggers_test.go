package erp

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every seeded workflow and template that starts on an ERP event names one
// the catalog offers: one outside it would never fire and shows as a raw key.
func TestSeededTriggersAreKnownEvents(t *testing.T) {
	// nodes/erp → workflow → modules → internal → backend
	seedDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "db", "seed"))
	if err != nil {
		t.Fatal(err)
	}
	trigger := regexp.MustCompile(`"(?:trigger|eventName)"\s*:\s*"([a-z_]+\.[a-z_.]+)"`)
	eventInput := regexp.MustCompile(`"name"\s*:\s*"eventName"[^}]*?"value"\s*:\s*"([a-z_]+\.[a-z_.]+)"`)
	err = filepath.WalkDir(seedDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{trigger, eventInput} {
			for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
				if !KnownEvents[m[1]] {
					t.Errorf("%s: trigger %q is not an event the catalog offers", strings.TrimPrefix(path, seedDir), m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
