interface Read {
  readonly data: unknown;
  readonly error: string | null;
}

/** A failed section: `card` replaces its body, `line` sits above the last rows read. */
export type LoadFailureKind = 'card' | 'line';

/**
 * How a section shows its reads failing: `card` when a failed read has
 * nothing to show, `line` when every failed read still shows its last rows,
 * null when none failed.
 */
export function loadFailureKind(reads: readonly Read[]): LoadFailureKind | null {
  if (reads.some((read) => read.error !== null && read.data === undefined)) return 'card';
  return reads.some((read) => read.error !== null) ? 'line' : null;
}
