package service

import "strings"

func saleStockLineKey(productID, variantID string) string {
	if strings.TrimSpace(variantID) != "" {
		return productID + "|" + variantID
	}
	return productID
}
