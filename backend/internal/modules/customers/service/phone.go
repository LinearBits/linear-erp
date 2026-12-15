package service

import "github.com/LinearBits/linear-erp/internal/modules/customers/types"

// normalizePhoneField stores a written phone in its normalised form, so the
// per-company unique index and phone lookups compare like with like.
func normalizePhoneField(data map[string]any) {
	if phone, ok := data["phone"].(string); ok {
		data["phone"] = types.NormalizePhone(phone)
	}
}
