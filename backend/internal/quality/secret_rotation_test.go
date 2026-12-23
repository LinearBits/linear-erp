package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/secretrekey"
)

// Everything sealed or signed with a key derived from APP_ENCRYPTION_KEY has to
// be known to the command that rotates it, and has to open values the previous
// key made. A new purpose fails here until both hold.
func TestEveryDerivedKeySurvivesARotation(t *testing.T) {
	// Approval tokens live for five minutes and are not stored.
	known := map[string]bool{"approval-token": true}
	for _, purpose := range secretrekey.Purposes() {
		known[purpose] = true
	}
	purposeArg := map[string]int{"NewWithRotation": 2, "DeriveKeys": 2}
	used := map[string]bool{}
	root := erpArchBackendRoot(t)
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if strings.Contains(rel, "platform/secretbox/") || strings.Contains(rel, "platform/secretrekey/") {
			return nil
		}
		if strings.HasSuffix(rel, "platform/http/ws_ticket.go") {
			return nil // its key is the ticket itself, not APP_ENCRYPTION_KEY
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "secretbox" {
				return true
			}
			if sel.Sel.Name == "New" || sel.Sel.Name == "DeriveKey" {
				t.Errorf("%s: secretbox.%s knows only the current key; use NewWithRotation or DeriveKeys", rel, sel.Sel.Name)
				return true
			}
			index, ok := purposeArg[sel.Sel.Name]
			if !ok {
				return true
			}
			if lit, ok := call.Args[index].(*ast.BasicLit); ok {
				purpose, err := strconv.Unquote(lit.Value)
				if err != nil || !known[purpose] {
					t.Errorf("%s: %s is sealed with a key that cmd/rekey-secrets does not rotate; add it to secretrekey", rel, lit.Value)
				}
				used[purpose] = true
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(used) < 5 {
		t.Fatalf("found only %d purposes in use: %v", len(used), used)
	}
}
