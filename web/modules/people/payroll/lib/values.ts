/** A finite number from a number or numeric string; 0 for anything else. */
export function num(value: unknown): number {
  const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(n) ? n : 0;
}

/** A string field, trimmed; '' for anything else. */
export function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

/** Whether `value` holds `query`, ignoring case; a blank query matches everything. */
export function matchesQuery(value: string, query: string): boolean {
  const needle = query.trim().toLocaleLowerCase();
  return !needle || value.toLocaleLowerCase().includes(needle);
}
