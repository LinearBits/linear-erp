package quality

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var (
	webListOf = regexp.MustCompile(`(?:list\w*Entities|list\w*Every\w*)(?:<[^>]*>)?\(\s*'([A-Z]\w+)'|\bentity:\s*'([A-Z]\w+)'`)
	webSort   = regexp.MustCompile(`\b(?:sort|defaultSort):\s*'([^']+)'`)
)

// A screen that sorts a list by a field its entity does not allow is refused
// the whole list, and its own tests do not notice: they answer the request
// themselves.
func TestScreensSortListsByAllowedFields(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	entitywire.ManifestEntities(pluginkit.All())
	root := filepath.Join("..", "..", "..", "web")
	if _, err := os.Stat(root); err != nil {
		t.Skip("the web sources are not here")
	}
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); (ext != ".ts" && ext != ".tsx") || strings.Contains(path, ".test.") || strings.Contains(path, ".generated.") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		lists := webListOf.FindAllStringSubmatchIndex(text, -1)
		for i, at := range lists {
			end := min(at[1]+500, len(text))
			if i+1 < len(lists) {
				end = min(end, lists[i+1][0])
			}
			entity := text[max(at[2], at[4]):max(at[3], at[5])]
			found := webSort.FindStringSubmatch(text[at[1]:end])
			if found == nil {
				continue
			}
			for _, field := range strings.Split(found[1], ",") {
				field = strings.TrimLeft(strings.TrimSpace(field), "+-")
				checked++
				if !entitypolicy.IsAllowedSortField(entity, field) {
					line := 1 + strings.Count(text[:at[0]], "\n")
					t.Errorf("%s:%d sorts %s by %q; add it to the entity's AllowedSortFields", path, line, entity, field)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 200 {
		t.Fatalf("read only %d sorts from the web sources", checked)
	}
}
