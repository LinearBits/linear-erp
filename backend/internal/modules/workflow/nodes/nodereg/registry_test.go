package nodereg

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// updateFixtureEnv, when set to 1, makes TestRegistryContractFixture rewrite
// the fixture instead of comparing with it:
//
//	UPDATE_REGISTRY_FIXTURE=1 go test ./nodes/nodereg/ -run TestRegistryContractFixture
const updateFixtureEnv = "UPDATE_REGISTRY_FIXTURE"

// fixturePath is the canonical backend node contract snapshot committed in testdata/.
const fixturePath = "testdata/backend-node-registry.json"

// TestRegistryMetadata holds every registered node to the metadata the studio
// builds its palette, handles and inspector from.
func TestRegistryMetadata(t *testing.T) {
	RegisterAll()
	types := nodes.Default.Types()
	if len(types) == 0 {
		t.Fatal("the registry is empty")
	}
	names := make(map[string]string, len(types))
	for _, nt := range types {
		if problems := nt.Lint(); len(problems) > 0 {
			t.Errorf("%s: %s", nt.ID, strings.Join(problems, "; "))
		}
		if nt.Category == "" {
			t.Errorf("%s: no category; set Category to one of the nodes.Category constants", nt.ID)
		}
		if other, taken := names[nt.Name]; taken {
			t.Errorf("%s and %s are both named %q; the palette cannot tell them apart", other, nt.ID, nt.Name)
		}
		names[nt.Name] = nt.ID
		if _, ok := nodes.Default.Create(nt.ID); !ok {
			t.Errorf("%s: listed but cannot be created", nt.ID)
		}
	}
}

// fixtureNode is one node of the contract the studio depends on: the type id
// a saved graph stores, and the port names its edges refer to.
type fixtureNode struct {
	Type     string          `json:"type"`
	Name     string          `json:"name"`
	Category string          `json:"category"`
	Inputs   []fixtureInput  `json:"inputs"`
	Outputs  []fixtureOutput `json:"outputs"`
}

type fixtureInput struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type fixtureOutput struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func registryFixture() ([]byte, error) {
	types := nodes.Default.Types()
	contract := make([]fixtureNode, 0, len(types))
	for _, nt := range types {
		node := fixtureNode{
			Type: nt.ID, Name: nt.Name, Category: nt.Category,
			Inputs:  make([]fixtureInput, 0, len(nt.Inputs)),
			Outputs: make([]fixtureOutput, 0, len(nt.Outputs)),
		}
		for _, input := range nt.Inputs {
			node.Inputs = append(node.Inputs, fixtureInput{Name: input.Name, Type: input.Type, Required: input.Required})
		}
		for _, output := range nt.Outputs {
			node.Outputs = append(node.Outputs, fixtureOutput{Name: output.Name, Type: output.Type})
		}
		contract = append(contract, node)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(contract); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func thisFilePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	return file
}

// TestRegistryContractFixture keeps the JSON description of every node type
// and port in step with the registry. The studio maps its nodes onto these
// ids and port names; its tests read the same file, so a rename on either
// side fails a test instead of breaking saved graphs.
func TestRegistryContractFixture(t *testing.T) {
	RegisterAll()
	want, err := registryFixture()
	if err != nil {
		t.Fatalf("encode the registry: %v", err)
	}
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	path := filepath.Join(filepath.Dir(thisFile), filepath.FromSlash(fixturePath))

	if os.Getenv(updateFixtureEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create the fixture directory: %v", err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatalf("write the fixture: %v", err)
		}
		t.Logf("wrote %s", fixturePath)
		return
	}

	got, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s is missing; run %s=1 go test ./internal/modules/workflow/nodes/nodereg/ -run TestRegistryContractFixture", fixturePath, updateFixtureEnv)
	}
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date with the node registry: %s\nIf the change is intended, regenerate it with %s=1 go test ./nodes/nodereg/ -run TestRegistryContractFixture and update the studio mapping to match.",
			fixturePath, firstDifference(got, want), updateFixtureEnv)
	}
}

// firstDifference points at the first line where the stored fixture and the
// registry disagree.
func firstDifference(stored, current []byte) string {
	storedLines := strings.Split(string(stored), "\n")
	currentLines := strings.Split(string(current), "\n")
	for i := 0; i < len(storedLines) && i < len(currentLines); i++ {
		if storedLines[i] != currentLines[i] {
			return "line " + nodes.FormatNumber(float64(i+1)) + " is " + strings.TrimSpace(storedLines[i]) +
				" in the fixture and " + strings.TrimSpace(currentLines[i]) + " in the registry"
		}
	}
	return "the fixture has " + nodes.FormatNumber(float64(len(storedLines))) + " lines and the registry needs " +
		nodes.FormatNumber(float64(len(currentLines)))
}
