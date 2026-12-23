import { useCallback, useEffect, useRef, useState } from 'react';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  draftEntry,
  isSendable,
  settle,
  sheetLine,
  withNews,
  type Draft,
  type Drafts,
  type SavedLine,
  type SheetLine,
  type SheetLineData,
  type SheetLines,
} from '../lib/countSession';

const PAGE = 1000;
/** Typing on a line rests this long before the line is sent. */
const REST_MS = 900;
const POLL_MS = 10_000;
const RETRY_MS = 5_000;
const MAX_LINES_PER_SAVE = 200;

export interface CountHeader {
  readonly stock_count_id: string;
  readonly count_number: string;
  readonly warehouse_id: string;
  readonly count_type: string;
  readonly status: string;
  readonly part: {
    readonly category_id?: string;
    readonly category_name?: string;
    readonly bin_prefix?: string;
  };
  readonly started_at: string;
  readonly notes?: string;
  readonly blind?: boolean;
}

interface SheetPage extends CountHeader {
  readonly as_of: string;
  readonly lines: readonly SheetLineData[];
  readonly next?: string;
  /** How many lines the sheet has on the server. */
  readonly total: number;
  readonly people: Readonly<Record<string, string>>;
}

/** Why counts did not reach the server. */
export interface SaveProblem {
  readonly message: string;
  /** Trying again by itself can work: the server was not reached, or was busy. */
  readonly passing: boolean;
}

/** What changes on a line; what is left out keeps its usual value. */
export type LineEntry = Partial<Draft> & Pick<Draft, 'raw'>;

const NO_DRAFTS: Drafts = new Map();

const readPage = (body: Record<string, unknown>, signal?: AbortSignal) =>
  callErpFunction<SheetPage>('getStockCountSheet', { ...body, size: PAGE }, signal);

/** Whether sending the same again can work: the server was not reached, or was busy. */
const isPassing = (err: unknown) =>
  !(err instanceof ErpApiError) || err.status >= 500 || err.status === 408 || err.status === 429;

/**
 * One count sheet, shared with everybody counting it: its lines, what this
 * person typed and the server does not have yet, and what the others count.
 * Each count is sent as soon as typing rests, and again until it arrives.
 */
export function useCountSheet(countId: string) {
  const [header, setHeader] = useState<CountHeader | null>(null);
  const [people, setPeople] = useState<Readonly<Record<string, string>>>({});
  const [lines, setLinesState] = useState<SheetLines>(new Map());
  const [drafts, setDraftsState] = useState<Drafts>(NO_DRAFTS);
  const [loadError, setLoadError] = useState<Error | null>(null);
  const [saveError, setSaveError] = useState<SaveProblem | null>(null);
  const [saving, setSaving] = useState(false);
  const [loads, setLoads] = useState(0);

  const now = useRef({ lines, drafts, asOf: '', clock: 0, saves: 0, alive: true });
  const timer = useRef<number | undefined>(undefined);
  const sending = useRef<Promise<boolean> | null>(null);

  const setLines = useCallback((next: SheetLines) => {
    now.current.lines = next;
    setLinesState(next);
  }, []);
  const setDrafts = useCallback((next: Drafts) => {
    now.current.drafts = next;
    setDraftsState(next);
  }, []);
  const read = useCallback((page: SheetPage) => {
    now.current.asOf = page.as_of;
    now.current.clock = Date.parse(page.as_of) - Date.now();
    setHeader(page);
    setPeople((known) => ({ ...known, ...page.people }));
  }, []);

  useEffect(() => {
    const state = now.current;
    state.alive = true;
    return () => {
      state.alive = false;
      window.clearTimeout(timer.current);
    };
  }, []);

  useEffect(() => {
    if (!countId) return undefined;
    const abort = new AbortController();
    void (async () => {
      const all = new Map<string, SheetLine>();
      let after = '';
      let first: SheetPage | null = null;
      try {
        do {
          const page = await readPage(
            { stock_count_id: countId, ...(after ? { after } : {}) },
            abort.signal,
          );
          first ??= page;
          for (const data of page.lines) {
            const line = sheetLine(data, page.as_of);
            all.set(line.key, line);
          }
          setPeople((known) => ({ ...known, ...page.people }));
          after = page.next ?? '';
        } while (after);
        // A line this person added and that did not arrive yet stays listed.
        for (const key of now.current.drafts.keys()) {
          const typed = now.current.lines.get(key);
          if (typed && !all.has(key)) all.set(key, { ...typed, stored: null });
        }
        setLines(all);
        if (first) read(first);
        setLoadError(null);
      } catch (err) {
        if (!abort.signal.aborted) setLoadError(err instanceof Error ? err : new Error('failed'));
      }
    })();
    return () => abort.abort();
  }, [countId, loads, read, setLines]);

  const send = useCallback((): Promise<boolean> => {
    if (sending.current) return sending.current;
    window.clearTimeout(timer.current);
    const run = async () => {
      for (;;) {
        const state = now.current;
        const batch: Drafts = new Map(
          [...state.drafts]
            .filter(([key, draft]) => isSendable(draft) && state.lines.has(key))
            .slice(0, MAX_LINES_PER_SAVE),
        );
        if (batch.size === 0) return state.drafts.size === 0;
        const res = await callErpFunction<{
          readonly lines: readonly SavedLine[];
          readonly people: Readonly<Record<string, string>>;
        }>('saveStockCountLines', {
          stock_count_id: countId,
          lines: [...batch].map(([key, draft]) => draftEntry(state.lines.get(key)!, draft)),
        });
        now.current.saves += 1;
        const next = settle(state.lines, state.drafts, batch, res.lines, serverTime(state.clock));
        setPeople((known) => ({ ...known, ...res.people }));
        setLines(next.lines);
        setDrafts(next.drafts);
        setSaveError(null);
      }
    };
    setSaving(true);
    sending.current = run()
      .catch((err: unknown) => {
        const passing = isPassing(err);
        setSaveError({
          passing,
          message: err instanceof Error && err.message ? err.message : 'The counts were not saved.',
        });
        if (passing) {
          if (now.current.alive) {
            timer.current = window.setTimeout(() => void send(), RETRY_MS);
          }
        } else {
          // The count was finished or cancelled meanwhile: show what became of it.
          setLoads((n) => n + 1);
        }
        return false;
      })
      .finally(() => {
        sending.current = null;
        setSaving(false);
      });
    return sending.current;
  }, [countId, setDrafts, setLines]);

  const later = useCallback(() => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => void send(), REST_MS);
  }, [send]);

  const change = useCallback(
    (entries: ReadonlyMap<string, LineEntry>) => {
      const state = now.current;
      const next = new Map(state.drafts);
      for (const [key, entry] of entries) {
        const line = state.lines.get(key);
        if (!line) continue;
        const before = next.get(key);
        // While a count of it is on its way, emptying the line has to follow it.
        if (entry.raw.trim() === '' && !line.stored && !sending.current) {
          next.delete(key);
          continue;
        }
        next.set(key, {
          at: serverTime(state.clock),
          seen: before?.state === 'waiting' ? before.seen : (line.stored?.at ?? ''),
          ...entry,
          state: 'waiting',
        });
      }
      setDrafts(next);
      later();
    },
    [later, setDrafts],
  );

  /** Drops what was typed on a line; an added line the server never had goes too. */
  const discard = useCallback(
    (key: string) => {
      const state = now.current;
      const nextDrafts = new Map(state.drafts);
      nextDrafts.delete(key);
      setDrafts(nextDrafts);
      const line = state.lines.get(key);
      if (line?.added && !line.stored) {
        const nextLines = new Map(state.lines);
        nextLines.delete(key);
        setLines(nextLines);
      }
    },
    [setDrafts, setLines],
  );

  const add = useCallback(
    (line: Pick<SheetLine, 'key' | 'productId' | 'variantId' | 'tracked'>) => {
      const state = now.current;
      if (state.lines.has(line.key)) return;
      const next = new Map(state.lines);
      next.set(line.key, {
        ...line,
        expected: 0,
        unit: '',
        added: true,
        stored: null,
        notes: '',
        readAt: serverTime(state.clock),
      });
      setLines(next);
    },
    [setLines],
  );

  const counting = header?.status === 'in_progress';
  useEffect(() => {
    if (!counting) return undefined;
    const abort = new AbortController();
    const poll = async () => {
      if (document.visibilityState === 'hidden') return;
      try {
        const { asOf: since, saves } = now.current;
        const page = await readPage(
          { stock_count_id: countId, changed_since: since },
          abort.signal,
        );
        // An answer from before a save that arrived meanwhile would undo it here.
        if (now.current.saves !== saves) return;
        if (page.next) {
          setLoads((n) => n + 1);
          return;
        }
        const lines = withNews(now.current.lines, page.lines, page.as_of);
        setLines(lines);
        read(page);
        // Somebody took an item they had found off the sheet again.
        const stored = [...lines.values()].filter((line) => line.stored || !line.added).length;
        if (stored > page.total) setLoads((n) => n + 1);
      } catch {
        // The next round asks again, for everything since the last answer.
      }
    };
    const interval = window.setInterval(() => void poll(), POLL_MS);
    return () => {
      abort.abort();
      window.clearInterval(interval);
    };
  }, [counting, countId, read, setLines]);

  // Counts typed without a connection go out as soon as there is one.
  useEffect(() => {
    const online = () => void send();
    window.addEventListener('online', online);
    return () => window.removeEventListener('online', online);
  }, [send]);

  const reload = useCallback(() => setLoads((n) => n + 1), []);
  const finished = useCallback(() => {
    invalidateErpResources('entity:StockCount:');
  }, []);

  return {
    header,
    people,
    lines,
    drafts,
    loadError,
    saveError,
    saving,
    change,
    discard,
    add,
    send,
    reload,
    finished,
  };
}

function serverTime(clock: number): string {
  return new Date(Date.now() + clock).toISOString();
}
