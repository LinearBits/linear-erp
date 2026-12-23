package workspacedata

import "sort"

// extraOrder holds the orders a foreign key does not state. The triggers of the
// first table read the second, or check the pair at the end of the transaction.
var extraOrder = []reference{
	// A posted journal without its lines does not balance, so both go together.
	{From: "transaction_ledgers", To: "journals"},
	{From: "journals", To: "transaction_ledgers"},
	{From: "invoice_allocations", To: "payments"},
	{From: "invoice_allocations", To: "returns"},
	{From: "invoice_allocations", To: "invoices"},
	{From: "cash_movements", To: "returns"},
	{From: "returns", To: "sales"},
}

// eraseOrder sorts tables so a row goes before the rows it points at. Tables
// that point at each other in a circle share a group and are erased in one
// statement.
func eraseOrder(tables []table, refs []reference) [][]string {
	names := make([]string, 0, len(tables))
	next := make(map[string][]string, len(tables))
	for _, t := range tables {
		names = append(names, t.Name)
		next[t.Name] = nil
	}
	sort.Strings(names)
	for _, ref := range append(append([]reference{}, refs...), extraOrder...) {
		_, from := next[ref.From]
		_, to := next[ref.To]
		if from && to && ref.From != ref.To {
			next[ref.From] = append(next[ref.From], ref.To)
		}
	}
	for _, targets := range next {
		sort.Strings(targets)
	}

	// Tarjan's algorithm: a group comes out after every group it points at.
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var groups [][]string
	var visit func(name string)
	visit = func(name string) {
		index[name], low[name] = len(index), len(index)
		stack = append(stack, name)
		onStack[name] = true
		for _, target := range next[name] {
			if _, seen := index[target]; !seen {
				visit(target)
				low[name] = min(low[name], low[target])
			} else if onStack[target] {
				low[name] = min(low[name], index[target])
			}
		}
		if low[name] != index[name] {
			return
		}
		var group []string
		for {
			member := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[member] = false
			group = append(group, member)
			if member == name {
				break
			}
		}
		sort.Strings(group)
		groups = append(groups, group)
	}
	for _, name := range names {
		if _, seen := index[name]; !seen {
			visit(name)
		}
	}
	for i, j := 0, len(groups)-1; i < j; i, j = i+1, j-1 {
		groups[i], groups[j] = groups[j], groups[i]
	}
	return groups
}
