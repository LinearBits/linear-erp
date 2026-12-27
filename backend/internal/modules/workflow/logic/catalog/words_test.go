package catalog

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// field is an input or an answer as its schema describes it to people.
type field struct {
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Type        any              `json:"type"`
	Properties  map[string]field `json:"properties"`
	Items       *field           `json:"items"`
}

// fieldsOf lists what a schema names, nested fields with the name of the one
// they are in.
func fieldsOf(t *testing.T, schema json.RawMessage) map[string]field {
	t.Helper()
	var root field
	if err := json.Unmarshal(schema, &root); err != nil {
		t.Fatalf("%v in the schema %s", err, schema)
	}
	out := map[string]field{}
	var add func(within string, fields map[string]field)
	add = func(within string, fields map[string]field) {
		for name, f := range fields {
			out[within+name] = f
			add(within+name+".", f.Properties)
			if f.Items != nil {
				add(within+name+".", f.Items.Properties)
			}
		}
	}
	add("", root.Properties)
	return out
}

func schemasOf(e Entry) map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"inputs": e.InputSchema, "answers": e.OutputSchema,
		"table inputs": e.TableInputSchema, "table answers": e.TableOutputSchema,
	}
}

var codeSigns = regexp.MustCompile("[{}<>=`|]|[a-z]\\.[a-z]|\\(\\)")

// People choose a rule, an input or an answer by these words, so each has some.
func TestEveryRuleSaysWhenItIsAskedAndWhatItsFieldsMean(t *testing.T) {
	for _, entry := range LogicCatalog() {
		if entry.Hook == nil || !strings.HasPrefix(entry.Hook.When, "When ") && !strings.HasPrefix(entry.Hook.When, "Every ") {
			t.Errorf("%s does not say when it is asked: Hook.When starts with When or Every", entry.Key)
		} else if words := entry.Hook.When; strings.HasSuffix(words, ".") || codeSigns.MatchString(words) {
			t.Errorf("%s: %q reads like code or ends in a period", entry.Key, words)
		}
		if entry.StandsBeforeAChange() {
			t.Errorf("%s is taken for a rule on a record or an action", entry.Key)
		}
		if entry.Title == "" || entry.Description == "" {
			t.Errorf("%s has no title or no description", entry.Key)
		}
		for which, schema := range schemasOf(entry) {
			fields := fieldsOf(t, schema)
			if len(fields) == 0 {
				t.Errorf("%s has no %s", entry.Key, which)
			}
			titles := map[string]string{}
			for name, f := range fields {
				at := entry.Key + ", " + which + ", " + name
				within := name[:strings.LastIndex(name, ".")+1]
				if other, taken := titles[within+f.Title]; taken {
					t.Errorf("%s and %s are both called %q", at, other, f.Title)
				}
				titles[within+f.Title] = name
				checkTitle(t, at, f.Title)
				checkDescription(t, at, f.Description, fields)
			}
		}
	}
}

func checkTitle(t *testing.T, at, title string) {
	t.Helper()
	first, _ := utf8.DecodeRuneInString(title)
	switch {
	case title == "":
		t.Errorf("%s has no title", at)
	case len(strings.Fields(title)) > 4 || utf8.RuneCountInString(title) > 30:
		t.Errorf("%s: %q is too long for a label", at, title)
	case !unicode.IsUpper(first) || strings.ContainsAny(title, "_.:"):
		t.Errorf("%s: %q does not read like a label", at, title)
	}
}

func checkDescription(t *testing.T, at, words string, fields map[string]field) {
	t.Helper()
	switch {
	case words == "":
		t.Errorf("%s has no description", at)
	case strings.HasSuffix(words, ".") || codeSigns.MatchString(words):
		t.Errorf("%s: %q reads like code or ends in a period", at, words)
	}
	for name := range fields {
		if strings.Contains(name, "_") && regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).MatchString(words) {
			t.Errorf("%s: %q names the field %s, not what people call it", at, words, name)
		}
	}
}

// examples are the rules whose standard version decides nothing. The module
// that asks acts on such a rule only once logicinvoke.Source.Own says that
// somebody here wrote it.
var examples = []string{
	"bookings.cancellation_policy", "memberships.tier_policy", "pricing.resolve",
	"subscriptions.dunning_policy", "timesheets.overtime_policy", "tips.guard_policy",
}

func TestRulesThatAreOnlyAnExampleSaySo(t *testing.T) {
	var marked []string
	for _, entry := range LogicCatalog() {
		if entry.Example {
			marked = append(marked, entry.Key)
			if !strings.Contains(entry.Description, "example") {
				t.Errorf("the description of %s does not say that the built-in version is an example", entry.Key)
			}
		}
	}
	if slices.Sort(marked); !slices.Equal(marked, examples) {
		t.Fatalf("marked as an example: %v, want %v", marked, examples)
	}
}

// Only the table of pricing.resolve stands between steps that work something
// out for it and of its answer. It still reads what the rule is told.
func TestATableReadsAndAnswersWhatItsRuleDoesUnlessStepsStandAroundIt(t *testing.T) {
	for _, entry := range LogicCatalog() {
		same := string(entry.TableInputSchema) == string(entry.InputSchema) && string(entry.TableOutputSchema) == string(entry.OutputSchema)
		if own := entry.Key == "pricing.resolve"; same == own {
			t.Errorf("%s: the schemas of the table are those of the rule: %v", entry.Key, same)
		}
	}
	pricing := EntryByKey("pricing.resolve")
	reads, answers := fieldsOf(t, pricing.TableInputSchema), fieldsOf(t, pricing.TableOutputSchema)
	for name := range fieldsOf(t, pricing.InputSchema) {
		if _, ok := reads[name]; !ok {
			t.Errorf("the pricing table does not read %s", name)
		}
	}
	for _, name := range []string{"base_price", "catalog_unit_price", "list_price", "cost", "price_source", "product.price"} {
		if _, ok := reads[name]; !ok {
			t.Errorf("the pricing table is not said to read %s", name)
		}
	}
	for _, name := range []string{"unit_price", "line_total", "price_source", "customer_discount"} {
		if _, ok := answers[name]; !ok {
			t.Errorf("the pricing table is not said to answer %s", name)
		}
	}
	if len(answers) != 4 {
		t.Errorf("the pricing table answers %v", answers)
	}
}
