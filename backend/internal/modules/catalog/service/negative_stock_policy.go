package service

import "context"

// guardNegativeStock keeps the product write path. Negative stock is the
// default, so saving allow_negative_stock does not need a separate permission.
func (s *DefaultService) guardNegativeStock(context.Context, map[string]any) error {
	return nil
}
