package service

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The starter layouts the template catalog offers live with the web module.
const starterDocuments = "../../../../../web/modules/workspace/templates/lib/starters/*.ts"

var starterDocument = regexp.MustCompile("(?s)id: '([a-z0-9-]+)',.*?category: '([a-z_]+)',.*?content: `([^`]*)`")

// Every starter must save and print: with the sample document, and with one
// that has none of the optional details.
func TestStarterDocumentsRender(t *testing.T) {
	files, err := filepath.Glob(starterDocuments)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("the web modules are not in this checkout")
	}
	_, svc := newRenderFixture(t)
	s := svc.(*serviceImpl)
	ctx := context.Background()
	// Set to a folder to look at the pages in a browser.
	outDir := os.Getenv("STARTER_DOCUMENTS_OUT")
	seen := 0
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		matches := starterDocument.FindAllStringSubmatch(string(source), -1)
		if want := strings.Count(string(source), "content: `"); len(matches) != want {
			t.Fatalf("%s: read %d of %d layouts", filepath.Base(file), len(matches), want)
		}
		for _, match := range matches {
			id, category, content := match[1], match[2], match[3]
			seen++
			t.Run(id, func(t *testing.T) {
				if strings.Contains(content, "${") {
					t.Fatal("the layout must be one plain literal")
				}
				rendered, err := s.PreviewContent(ctx, category, content)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"DOC-0001", "Sample Customer", "Basmati rice 5 kg"} {
					if !strings.Contains(rendered.HTML, want) {
						t.Errorf("the page does not show %q", want)
					}
				}
				bare := sampleDocument(documentKinds[category])
				bare["company"] = map[string]any{"name": "Sample Company", "currency": "EGP"}
				bare["party"] = map[string]any{}
				document := bare["document"].(map[string]any)
				for _, field := range []string{"date", "due_date", "payment_terms", "notes"} {
					delete(document, field)
				}
				plain, err := s.engine.Render(ctx, content, bare, nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, html := range []string{rendered.HTML, plain} {
					if strings.Contains(html, "&lt;nil&gt;") || strings.Contains(html, "<nil>") || strings.Contains(html, "{{") {
						t.Error("the page shows an empty value or raw markup")
					}
				}
				if outDir != "" {
					if err := os.WriteFile(filepath.Join(outDir, id+".html"), []byte(rendered.HTML), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
	if seen < 15 {
		t.Errorf("read %d starter layouts, expected at least 15", seen)
	}
}
