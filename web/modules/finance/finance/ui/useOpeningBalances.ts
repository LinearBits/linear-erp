import { useEffect, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { addDays, localIsoDay, monthStart } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import {
  openingDraft,
  openingPayload,
  openingSignature,
  problemsByRow,
  type OpeningBalances,
  type OpeningDraft,
  type OpeningProblem,
} from '../lib/openingBalances';

const RESOURCE = 'fn:getOpeningBalances';

/** Everything posting opening balances, or taking them back, changes. */
function invalidateAfterPosting() {
  for (const prefix of [
    'entity:Invoice:',
    'entity:JournalEntry:',
    'entity:TransactionLedger:',
    'entity:Customer:',
    'entity:Vendor:',
    'fn:',
  ]) {
    invalidateErpResources(prefix);
  }
}

const NO_ROWS: ReadonlyMap<string, string> = new Map();
const messageOf = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

export type OpeningBusy = 'save' | 'post' | 'discard' | 'reverse' | null;

/**
 * The company's opening balances with the draft being edited: saving sends the
 * whole draft and brings back what the server matched and checked.
 */
export function useOpeningBalances() {
  const toast = useToast();
  const resource = useErpResource<OpeningBalances>(RESOURCE, (signal) =>
    callErpFunction<OpeningBalances>('getOpeningBalances', {}, signal),
  );
  const [answer, setAnswer] = useState<OpeningBalances | null>(null);
  const [draft, setDraft] = useState<OpeningDraft | null>(null);
  const [baseline, setBaseline] = useState('');
  const [rowProblems, setRowProblems] = useState(NO_ROWS);
  const [general, setGeneral] = useState<readonly OpeningProblem[]>([]);
  const [busy, setBusy] = useState<OpeningBusy>(null);
  const [error, setError] = useState<string | null>(null);
  const loaded = useRef<OpeningBalances | undefined>(undefined);

  const show = (set: OpeningBalances) => {
    const next = openingDraft(set);
    // A new set starts at the end of last month, the usual day to switch.
    const typed = next.cutoverDate
      ? next
      : { ...next, cutoverDate: addDays(monthStart(localIsoDay()), -1) };
    const { rows, general: rest } = problemsByRow(
      set.check?.problems ?? [],
      typed.lines.map((l) => l.key),
      typed.documents.map((d) => d.key),
    );
    setAnswer(set);
    setDraft(typed);
    setBaseline(openingSignature(typed));
    setRowProblems(rows);
    setGeneral(rest);
    setError(null);
  };

  const dirty = draft !== null && openingSignature(draft) !== baseline;
  // A reload shows what the server has, unless something is typed here.
  useEffect(() => {
    if (!resource.data || loaded.current === resource.data) return;
    loaded.current = resource.data;
    if (!dirty) show(resource.data);
  }, [resource.data, dirty]);

  const edit = (patch: Partial<OpeningDraft>, editedRow?: string) => {
    setDraft((d) => (d ? { ...d, ...patch } : d));
    if (editedRow && rowProblems.has(editedRow)) {
      setRowProblems((rows) => new Map([...rows].filter(([key]) => key !== editedRow)));
    }
  };

  const act = async (
    kind: Exclude<OpeningBusy, null>,
    name: string,
    payload: Readonly<Record<string, unknown>>,
    done: string,
    failed: string,
  ): Promise<OpeningBalances | null> => {
    if (busy) return null;
    setBusy(kind);
    setError(null);
    try {
      const set = await callErpFunction<OpeningBalances>(name, payload);
      show(set);
      if (kind === 'post' || kind === 'reverse') invalidateAfterPosting();
      else invalidateErpResources(RESOURCE);
      toast.push(done, 'success');
      return set;
    } catch (err) {
      setError(messageOf(err, failed));
      return null;
    } finally {
      setBusy(null);
    }
  };

  const save = async () => {
    if (!draft) return null;
    const built = openingPayload(draft);
    if ('problems' in built) {
      setRowProblems(built.problems);
      setError('Some amounts are not numbers. They are marked in their tables.');
      return null;
    }
    const { cutover_date, lines, documents } = built.payload;
    return act(
      'save',
      'saveOpeningBalances',
      { cutover_date, lines, documents, revision: answer?.revision ?? 0 },
      'Draft saved',
      'The draft was not saved. Try again.',
    );
  };

  return {
    resource,
    set: answer,
    draft,
    dirty,
    busy,
    error,
    setError,
    rowProblems,
    general,
    edit,
    save,
    discard: () =>
      act(
        'discard',
        'discardOpeningBalances',
        { id: answer?.id },
        'Draft discarded',
        'The draft was not discarded. Try again.',
      ),
    post: () =>
      act(
        'post',
        'postOpeningBalances',
        {
          id: answer?.id,
          revision: answer?.revision,
          accept_difference: (answer?.check?.difference ?? 0) !== 0,
        },
        'Opening balances posted',
        'The opening balances were not posted. Try again.',
      ),
    reverse: (reason: string) =>
      act(
        'reverse',
        'reverseOpeningBalances',
        { id: answer?.id, reason },
        'Opening balances taken back',
        'The opening balances were not taken back. Try again.',
      ),
  } as const;
}
