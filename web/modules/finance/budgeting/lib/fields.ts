/** Reads loosely typed record fields from the ERP API. */

/** A string field without surrounding spaces; anything else reads as ''. */
export const textOf = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** A number or numeric string; anything else, or a non-finite value, reads as 0. */
export function numberOf(value: unknown): number {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
}

/** Whether `query` (any case, surrounding spaces ignored) occurs in one of `texts`. */
export function matchesQuery(query: string, ...texts: readonly string[]): boolean {
  const needle = query.trim().toLocaleLowerCase();
  return !needle || texts.some((t) => t.toLocaleLowerCase().includes(needle));
}
