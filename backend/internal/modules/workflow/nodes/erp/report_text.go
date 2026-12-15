package erp

// reportText is the wording of erp-generate-report in one language: the
// direction the HTML is laid out in, the labels of titles and columns, and the
// summary sentences with their fmt verbs.
type reportText struct {
	lang   string
	dir    string
	labels map[string]string

	salesSummary       string // from, to, transactions, net, sales, returns
	topProducts        string // count, from, to
	cashierPerformance string // transactions, cashiers, from, to, net
	lowStock           string // count, listed
	inventoryValuation string // total value, products
	customerActivity   string // from, to, new, on file
}

func (t reportText) label(key string) string {
	return t.labels[key]
}

var reportTexts = map[string]reportText{
	"en": {
		lang: "en", dir: "ltr",
		labels: map[string]string{
			reportSalesSummary: "Sales Summary", reportTopProducts: "Top Products",
			reportCashierPerformance: "Cashier Performance", reportLowStock: "Low Stock Alert",
			reportInventoryValuation: "Inventory Valuation", reportCustomerActivity: "Customer Activity",
			"date": "Date", "transactions": "Transactions", "sales": "Sales", "returns": "Returns", "net": "Net",
			"product": "Product", "sku": "SKU", "category": "Category", "quantity": "Quantity", "revenue": "Revenue",
			"cashier": "Cashier", "variant": "Variant", "onHand": "On hand", "threshold": "Reorder threshold",
			"unitCost": "Unit cost", "value": "Value",
			"customer": "Customer", "email": "Email", "phone": "Phone", "added": "Added",
		},
		salesSummary:       "Sales %v to %v: %s transactions, net %s (sales %s, returns %s).",
		topProducts:        "Top %d products by net revenue, %v to %v.",
		cashierPerformance: "%s transactions by %d cashiers, %v to %v; net %s.",
		lowStock:           "%s items are at or below their reorder threshold (%d listed).",
		inventoryValuation: "Inventory is valued at %s across %d products.",
		customerActivity:   "Customers %v to %v: %d new, %d on file.",
	},
	"ar": {
		lang: "ar", dir: "rtl",
		labels: map[string]string{
			reportSalesSummary: "ملخص المبيعات", reportTopProducts: "المنتجات الأكثر مبيعاً",
			reportCashierPerformance: "أداء الكاشير", reportLowStock: "تنبيه انخفاض المخزون",
			reportInventoryValuation: "تقييم المخزون", reportCustomerActivity: "نشاط العملاء",
			"date": "التاريخ", "transactions": "العمليات", "sales": "المبيعات", "returns": "المرتجعات", "net": "الصافي",
			"product": "المنتج", "sku": "رمز الصنف", "category": "الفئة", "quantity": "الكمية", "revenue": "الإيراد",
			"cashier": "الكاشير", "variant": "النوع", "onHand": "المتوفر", "threshold": "حد إعادة الطلب",
			"unitCost": "تكلفة الوحدة", "value": "القيمة",
			"customer": "العميل", "email": "البريد الإلكتروني", "phone": "الهاتف", "added": "تاريخ الإضافة",
		},
		salesSummary:       "المبيعات من %v إلى %v: %s عملية، الصافي %s (المبيعات %s، المرتجعات %s).",
		topProducts:        "أعلى %d منتجات حسب صافي الإيراد، من %v إلى %v.",
		cashierPerformance: "%s عملية نفذها %d كاشير، من %v إلى %v؛ الصافي %s.",
		lowStock:           "%s صنف عند حد إعادة الطلب أو أقل (المعروض %d).",
		inventoryValuation: "قيمة المخزون %s لعدد %d منتج.",
		customerActivity:   "العملاء من %v إلى %v: %d جديد، %d مسجل.",
	},
}
