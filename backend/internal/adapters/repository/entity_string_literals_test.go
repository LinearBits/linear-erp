package repository

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var forbiddenRepoEntityNames = []string{
	"LayawayPayment",
	"PriceListItem",
	"QuantityBreak",
}

// Repo entity strings must use registered API names, not Go type paths (types.X / models.X).
func TestRepoEntityStringsAvoidGoTypePaths(t *testing.T) {
	root := filepath.Join("..", "..", "internal")
	re := regexp.MustCompile(`\.(?:List|Create|Get|Update|Delete|Count|ListForUpdate|ListData|Seed)\([^)]*"(types|models)\.[A-Za-z0-9_]+"`)
	hits := scanRepoEntityStringViolations(root, func(line string) bool {
		return re.FindStringIndex(line) != nil
	})
	if len(hits) > 0 {
		t.Fatalf("found Go type paths used as entity names:\n%s", strings.Join(hits, "\n"))
	}
}

func TestRepoEntityStringsAvoidUnregisteredEntityNames(t *testing.T) {
	root := filepath.Join("..", "..", "internal")
	patterns := make([]*regexp.Regexp, 0, len(forbiddenRepoEntityNames))
	for _, name := range forbiddenRepoEntityNames {
		patterns = append(patterns, regexp.MustCompile(
			`\.(?:List|Create|Get|Update|Delete|Count|ListForUpdate|ListData|Seed)\([^)]*"`+regexp.QuoteMeta(name)+`"`,
		))
	}
	hits := scanRepoEntityStringViolations(root, func(line string) bool {
		for _, re := range patterns {
			if re.FindStringIndex(line) != nil {
				return true
			}
		}
		return false
	})
	if len(hits) > 0 {
		t.Fatalf("found unregistered entity names in repo calls:\n%s", strings.Join(hits, "\n"))
	}
}

func scanRepoEntityStringViolations(root string, match func(string) bool) []string {
	var hits []string
	_ = filepath.WalkDir(root, func(path string, info fs.DirEntry, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			//nolint:nilerr // walk callback skips unreadable entry
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		data, err := os.ReadFile(path)
		if err != nil {
			//nolint:nilerr // walk callback skips unreadable entry
			return nil
		}
		for i, line := range strings.Split(string(data), "\n") {
			if match(line) {
				hits = append(hits, rel+":"+strconv.Itoa(i+1)+":"+strings.TrimSpace(line))
			}
		}
		return nil
	})
	return hits
}
