package expressions

import "testing"

func TestEntityNameFallsBackToTheRecordNumber(t *testing.T) {
	order := BuildEvalContext(nil, nil, nil).WithTrigger(map[string]any{
		"entityId": "so-1", "payload": map[string]any{"order_number": "SO-000004", "customer_name": "Delta"},
	})
	if order.Entity["name"] != "SO-000004" {
		t.Fatalf("entity.name = %v, want the order number", order.Entity["name"])
	}
	named := BuildEvalContext(nil, nil, nil).WithTrigger(map[string]any{
		"payload": map[string]any{"name": "Rice", "number": "P-1"},
	})
	if named.Entity["name"] != "Rice" {
		t.Fatalf("entity.name = %v, want the record's own name", named.Entity["name"])
	}
}

func TestEntityNameOfAPaymentIsItsNumber(t *testing.T) {
	payment := BuildEvalContext(nil, nil, nil).WithTrigger(map[string]any{
		"payload": map[string]any{"payment_number": "PAY-000008", "entity_name": "Payment", "amount": 4041},
	})
	if payment.Entity["name"] != "PAY-000008" {
		t.Fatalf("entity.name = %v, want the payment number", payment.Entity["name"])
	}
}
