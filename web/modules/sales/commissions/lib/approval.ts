import type { ToastTone } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';

/** One entry's outcome; `code` names a refusal the caller can act on. */
export interface EntryResult {
  readonly ok?: boolean | undefined;
  readonly error?: string | undefined;
  readonly code?: string | undefined;
}

/** The entry functions answer 200 and report each entry they refused in `results`. */
export interface EntriesResponse {
  readonly results?: readonly EntryResult[] | undefined;
  readonly failed?: number | undefined;
}

/**
 * The toast after approving `requested` pending entries in one call: success
 * only when the server refused none of them.
 */
export function approvalNotice(
  response: EntriesResponse | null | undefined,
  requested: number,
): { readonly text: string; readonly tone: ToastTone } {
  const refusals = response?.results?.filter((result) => result.ok === false) ?? [];
  const refused = Math.min(requested, Math.max(refusals.length, response?.failed ?? 0));
  const approved = requested - refused;
  const reason = refusals.find((result) => result.error)?.error;
  const why = reason ? ` ${reason}` : '';
  if (refused === 0) {
    return {
      text: `Approved ${countOf(approved, 'pending commission entry', 'pending commission entries')}.`,
      tone: 'success',
    };
  }
  if (approved === 0) {
    return {
      text: `Could not approve ${countOf(refused, 'pending entry', 'pending entries')}.${why}`,
      tone: 'error',
    };
  }
  return {
    text: `Approved ${countOf(approved, 'pending commission entry', 'pending commission entries')}. ${countOf(refused, 'entry was', 'entries were')} refused.${why}`,
    tone: 'warn',
  };
}

/** The most entry ids one call of an entry function takes (the server refuses more). */
export const ENTRY_BATCH = 200;

/**
 * Runs an entry function over `ids` in calls of at most ENTRY_BATCH ids and
 * reports them as one response: a call over more ids would be refused whole.
 */
export async function inEntryBatches(
  ids: readonly string[],
  call: (batch: readonly string[]) => Promise<EntriesResponse | null>,
): Promise<EntriesResponse> {
  const results: EntryResult[] = [];
  let failed = 0;
  for (let start = 0; start < ids.length; start += ENTRY_BATCH) {
    const response = await call(ids.slice(start, start + ENTRY_BATCH));
    results.push(...(response?.results ?? []));
    failed += response?.failed ?? 0;
  }
  return { results, failed };
}
