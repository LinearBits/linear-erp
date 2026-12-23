package reportdoc

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
)

func buildSales(raw []byte, _ Options) (Document, error) {
	var r struct {
		Sales        float64
		Returns      float64
		Net          float64
		Transactions float64
		AverageSale  float64 `json:"average_sale"`
		Daily        []struct {
			Date         string
			Sales        float64
			Returns      float64
			Net          float64
			Transactions float64
		}
		ByTender []struct {
			Method   string
			Taken    float64
			Refunded float64
			Net      float64
		} `json:"by_tender"`
		ByProduct []struct {
			Name     string
			SKU      string
			Quantity float64
			Revenue  float64
		} `json:"by_product"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Document{}, err
	}
	d := Document{
		empty: "Nothing was sold.",
		facts: []fact{
			{"Net sales", amount, r.Net},
			{"Sales", amount, r.Sales},
			{"Returns", amount, r.Returns},
			{"Number of sales", quantity, r.Transactions},
			{"Average sale", amount, r.AverageSale},
		},
	}
	days := table{title: "By day", columns: []column{{"Day", text}, {"Sales count", quantity}, {"Sales", amount}, {"Returns", amount}, {"Net", amount}}}
	for _, v := range r.Daily {
		days.rows = append(days.rows, row{cells: []any{day(v.Date), v.Transactions, v.Sales, v.Returns, v.Net}})
	}
	if len(days.rows) > 1 {
		days.total = &row{cells: []any{"Total", r.Transactions, r.Sales, r.Returns, r.Net}, strong: true}
	}
	tenders := table{title: "By payment method", columns: []column{{"Paid with", text}, {"Taken", amount}, {"Refunded", amount}, {"Net", amount}}}
	for _, v := range r.ByTender {
		tenders.rows = append(tenders.rows, row{cells: []any{words(v.Method), v.Taken, v.Refunded, v.Net}})
	}
	products := table{title: "Best sellers", columns: []column{{"Product", text}, {"SKU", text}, {"Sold", quantity}, {"Net sales", amount}}}
	for _, v := range r.ByProduct {
		products.rows = append(products.rows, row{cells: []any{v.Name, v.SKU, v.Quantity, v.Revenue}})
	}
	for _, t := range []table{days, tenders, products} {
		if len(t.rows) > 0 {
			d.tables = append(d.tables, t)
		}
	}
	return d, nil
}

func buildTrialBalance(raw []byte, _ Options) (Document, error) {
	var r struct {
		Rows []struct {
			Code   string  `json:"account_code"`
			Name   string  `json:"account_name"`
			Debit  float64 `json:"debit_balance"`
			Credit float64 `json:"credit_balance"`
		}
		TotalDebit  float64 `json:"total_debit"`
		TotalCredit float64 `json:"total_credit"`
		IsBalanced  bool    `json:"is_balanced"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Document{}, err
	}
	t := table{
		columns: []column{{"Code", text}, {"Account", text}, {"Debit", amount}, {"Credit", amount}},
		total:   &row{cells: []any{"", "Total", r.TotalDebit, r.TotalCredit}, strong: true},
	}
	for _, v := range r.Rows {
		t.rows = append(t.rows, row{cells: []any{v.Code, v.Name, v.Debit, v.Credit}})
	}
	d := Document{tables: []table{t}, empty: "Nothing was posted."}
	if !r.IsBalanced {
		d.notes = append(d.notes, "Debits and credits do not agree. Open the trial balance in the app to look into it.")
	}
	return d, nil
}

// AgingData is what an aging document is built from: the report's own bucket
// totals and, when they were read, the open items behind them.
type AgingData struct {
	Report    any `json:"report"`
	OpenItems any `json:"open_items,omitempty"`
}

func aging(party string) func([]byte, Options) (Document, error) {
	return func(raw []byte, o Options) (Document, error) {
		var data struct {
			Report struct {
				Buckets map[string]float64
				Order   []string `json:"bucket_order"`
				Total   float64  `json:"total_outstanding"`
			}
			OpenItems struct {
				Items []openItem
			} `json:"open_items"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return Document{}, err
		}
		d := Document{empty: "Nothing was owed.", facts: []fact{{"Total owed", amount, data.Report.Total}}}
		columns := []column{{party, text}}
		totals := []any{"Total"}
		for i, bucket := range data.Report.Order {
			label := bucket + " days late"
			if i == 0 {
				label = "Not yet due"
			}
			columns = append(columns, column{label, amount})
			totals = append(totals, data.Report.Buckets[bucket])
			d.facts = append(d.facts, fact{label, amount, data.Report.Buckets[bucket]})
		}
		columns, totals = append(columns, column{"Total", amount}), append(totals, data.Report.Total)
		if rows := agingRows(data.OpenItems.Items, len(data.Report.Order), o); len(rows) > 0 {
			d.tables = []table{{columns: columns, rows: rows, total: &row{cells: totals, strong: true}}}
		} else if data.Report.Total != 0 {
			d.tables = []table{{columns: columns[1:], rows: []row{{cells: totals[1:]}}}}
		}
		return d, nil
	}
}

type openItem struct {
	Kind      string
	PartyID   string `json:"party_id"`
	PartyName string `json:"party_name"`
	Date      string
	DueDate   string `json:"due_date"`
	Amount    float64
}

// agingRows splits the open items per party, largest debt first, by the rule
// of the report's own totals: a bill ages from its due day, a credit or a
// payment not yet matched from its own.
func agingRows(items []openItem, buckets int, o Options) []row {
	if buckets != len(o.AgingLimits)+2 {
		return nil
	}
	type party struct {
		name    string
		amounts []float64
		total   float64
	}
	parties := map[string]*party{}
	for _, item := range items {
		p := parties[item.PartyID]
		if p == nil {
			p = &party{name: cmp.Or(item.PartyName, "No name"), amounts: make([]float64, buckets)}
			parties[item.PartyID] = p
		}
		since, known := date(item.DueDate)
		if !known || item.Amount < 0 || item.Kind != "invoice" {
			since, known = date(item.Date)
		}
		late := 0
		if known {
			late = int(o.To.Sub(since).Hours() / 24)
		}
		p.amounts[financesettings.AgingBucketIndex(o.AgingLimits, late)] += item.Amount
		p.total += item.Amount
	}
	sorted := make([]*party, 0, len(parties))
	for _, p := range parties {
		sorted = append(sorted, p)
	}
	slices.SortFunc(sorted, func(a, b *party) int {
		return cmp.Or(cmp.Compare(b.total, a.total), cmp.Compare(a.name, b.name))
	})
	rows := make([]row, 0, len(sorted))
	for _, p := range sorted {
		cells := []any{p.name}
		for _, v := range p.amounts {
			cells = append(cells, v)
		}
		rows = append(rows, row{cells: append(cells, p.total)})
	}
	return rows
}

func buildValuation(raw []byte, _ Options) (Document, error) {
	type stock struct {
		Product     string  `json:"product_name"`
		Warehouse   string  `json:"warehouse_name"`
		Quantity    float64 `json:"quantity"`
		UnitCost    float64 `json:"unit_cost"`
		Value       float64 `json:"total_value"`
		CostUnknown bool    `json:"cost_unknown"`
	}
	var r struct {
		Rows       []stock
		TotalValue float64 `json:"total_value"`
		Negative   int     `json:"negative_stock_rows"`
		Unknown    int     `json:"unknown_cost_rows"`
		Incomplete bool
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Document{}, err
	}
	slices.SortStableFunc(r.Rows, func(a, b stock) int { return cmp.Compare(b.Value, a.Value) })
	t := table{
		columns: []column{{"Product", text}, {"Warehouse", text}, {"Quantity", quantity}, {"Unit cost", amount}, {"Value", amount}},
		total:   &row{cells: []any{"Total", "", nil, nil, r.TotalValue}, strong: true},
	}
	for _, v := range r.Rows {
		cost := any(v.UnitCost)
		if v.CostUnknown {
			cost = nil
		}
		t.rows = append(t.rows, row{cells: []any{v.Product, v.Warehouse, v.Quantity, cost, v.Value}})
	}
	d := Document{tables: []table{t}, empty: "There is no stock on hand.", facts: []fact{{"Stock value", amount, r.TotalValue}}}
	if r.Unknown > 0 {
		d.notes = append(d.notes, count(r.Unknown, "row has", "rows have")+" no cost and count as zero.")
	}
	if r.Negative > 0 {
		d.notes = append(d.notes, count(r.Negative, "row is", "rows are")+" below zero and count as zero.")
	}
	if r.Incomplete {
		d.notes = append(d.notes, incompleteNote)
	}
	return d, nil
}

func buildLowStock(raw []byte, _ Options) (Document, error) {
	var r struct {
		Count float64
		Items []struct {
			Name      string
			Variant   string `json:"variant_name"`
			SKU       string
			OnHand    float64 `json:"on_hand"`
			Threshold float64
		}
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Document{}, err
	}
	t := table{columns: []column{{"Product", text}, {"Variant", text}, {"SKU", text}, {"On hand", quantity}, {"Reorder at", quantity}}}
	for _, v := range r.Items {
		t.rows = append(t.rows, row{cells: []any{v.Name, v.Variant, v.SKU, v.OnHand, v.Threshold}})
	}
	d := Document{tables: []table{t}, empty: "Nothing is low.", facts: []fact{{"Items to reorder", quantity, r.Count}}}
	if int(r.Count) > len(r.Items) {
		d.notes = append(d.notes, fmt.Sprintf("Only the first %d are listed. Open Low stock in the app for all of them.", len(r.Items)))
	}
	return d, nil
}

func buildTaxSummary(raw []byte, _ Options) (Document, error) {
	var figures map[string]any
	if err := json.Unmarshal(raw, &figures); err != nil {
		return Document{}, err
	}
	return Document{tables: []table{linesTable(taxLines, figures)}}, nil
}

func buildTransactions(raw []byte, _ Options) (Document, error) {
	var r struct {
		Rows []struct {
			Date        string `json:"transaction_date"`
			Created     string `json:"created_at"`
			Reference   string `json:"reference_number"`
			Type        string `json:"journal_type"`
			Notes       string
			Description string
			Debit       float64
			Credit      float64
		}
		Incomplete bool
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Document{}, err
	}
	t := table{columns: []column{{"Date", text}, {"Reference", text}, {"From", text}, {"Description", text}, {"Debit", amount}, {"Credit", amount}}}
	var debit, credit float64
	for _, v := range r.Rows {
		debit, credit = debit+v.Debit, credit+v.Credit
		t.rows = append(t.rows, row{cells: []any{
			day(cmp.Or(v.Date, v.Created)), v.Reference, words(v.Type), cmp.Or(v.Notes, v.Description), v.Debit, v.Credit,
		}})
	}
	d := Document{tables: []table{t}, empty: "Nothing was posted."}
	if r.Incomplete {
		d.notes = append(d.notes, incompleteNote)
	} else {
		d.tables[0].total = &row{cells: []any{"Total", "", "", "", debit, credit}, strong: true}
	}
	return d, nil
}

// date is the calendar day written at the start of value.
func date(value string) (time.Time, bool) {
	if len(value) < len(time.DateOnly) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, value[:len(time.DateOnly)])
	return t, err == nil && t.Year() > 1
}

func day(value string) string {
	if t, ok := date(value); ok {
		return t.Format("Mon " + dayLayout)
	}
	return value
}

// words makes a stored code readable: "bank_transfer" is "Bank transfer".
func words(code string) string {
	runes := []rune(strings.TrimSpace(strings.ReplaceAll(code, "_", " ")))
	if len(runes) == 0 {
		return ""
	}
	return strings.ToUpper(string(runes[0])) + string(runes[1:])
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
