/**
 * Whether a later completion of the same course by the same person replaced a
 * completion, so that its expiry no longer matters.
 */
export function renewedCompletions<T>(
  completions: readonly T[],
  courseOf: (row: T) => string,
  dayOf: (row: T) => string | null,
): (row: T) => boolean {
  const latest = new Map<string, string>();
  for (const row of completions) {
    const day = dayOf(row);
    if (day && day > (latest.get(courseOf(row)) ?? '')) latest.set(courseOf(row), day);
  }
  return (row) => {
    const day = dayOf(row);
    return day ? day < (latest.get(courseOf(row)) ?? '') : false;
  };
}
