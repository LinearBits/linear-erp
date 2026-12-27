const record = (value: unknown): Readonly<Record<string, unknown>> =>
  value && typeof value === 'object' ? (value as Record<string, unknown>) : {};

/**
 * What the budget check said of an order that goes past a budget, or near its
 * limit: in the answer of the step that asked it, and kept on the order.
 */
export function budgetWarnings(of: unknown): string[] {
  const said =
    record(of)['budget_warnings'] ?? record(record(of)['raw_payload'])['budget_warnings'];
  return Array.isArray(said)
    ? said.filter((line): line is string => typeof line === 'string' && line.trim() !== '')
    : [];
}
