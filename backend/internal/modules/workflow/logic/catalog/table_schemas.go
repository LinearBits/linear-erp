package catalog

import "encoding/json"

// tableSchemas are the rules whose table reads and answers something else than
// the rule itself: the steps before it hand on what they worked out, and the
// steps after it make the rule's answer of what it says. The tables of the
// other rules with steps read what the rule is told and answer what it answers.
var tableSchemas = map[string]struct{ reads, answers json.RawMessage }{
	"pricing.resolve": {reads: pricingTableInputSchema, answers: pricingTableOutputSchema},
}

func (e *Entry) setTableSchemas() {
	e.TableInputSchema, e.TableOutputSchema = e.InputSchema, e.OutputSchema
	if own, ok := tableSchemas[e.Key]; ok {
		e.TableInputSchema, e.TableOutputSchema = own.reads, own.answers
	}
}

// HasOwnTableSchemas reports that the table of a rule reads and answers
// something else than the rule.
func HasOwnTableSchemas(key string) bool {
	_, own := tableSchemas[key]
	return own
}

var pricingTableInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {` + pricingInputs + `,
    "base_price": { "type": "number", "title": "Price so far", "minimum": 0, "description": "What one unit costs when the table is asked: the price of the product or its variant, or the one on the customer's price list" },
    "catalog_unit_price": { "type": "number", "title": "Catalog price", "minimum": 0, "description": "What one unit costs without a price list: the price of the variant, or of the product without one" },
    "list_price": { "type": "number", "title": "List price", "minimum": 0, "description": "What one unit costs on the customer's price list. The catalog price when no list has a price for it" },
    "cost": { "type": "number", "title": "Cost", "minimum": 0, "description": "What one unit costs you: the cost price of the product, 0 without one" },
    "price_source": { "type": "string", "title": "Price source", "description": "Where the price so far comes from: the product itself, or a price list by its name", "examples": ["base_price", "price_list:Wholesale"] },
    "product": {
      "type": "object",
      "title": "Product details",
      "description": "The product itself, for a table that goes by its name or its own prices",
      "properties": {
        "id": { "type": "string", "title": "Record", "description": "The record of the product" },
        "name": { "type": "string", "title": "Name", "description": "The name of the product" },
        "price": { "type": "number", "title": "Own price", "description": "The price on the product, before its variant and any price list" },
        "cost_price": { "type": "number", "title": "Cost price", "description": "What one unit costs you. Empty for a product without a cost price" }
      }
    }
  }
}`)

var pricingTableOutputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "unit_price": { "type": "number", "title": "Unit price", "minimum": 0, "description": "What one unit costs. 0 gives it away. Leave it empty to keep the price so far" },
    "line_total": { "type": "number", "title": "Line total", "minimum": 0, "description": "What the whole line costs, in place of a price for one unit: 10 for three pieces" },
    "price_source": { "type": "string", "title": "Price source", "description": "A word of your own for where the price comes from. Shown in the price simulator", "examples": ["quantity_break"] },
    "customer_discount": { "type": "boolean", "title": "Customer's discount", "description": "False makes this price final. Otherwise what the customer always gets still comes off it: the discount of their trade tier, else of their membership, else of their group" }
  }
}`)
