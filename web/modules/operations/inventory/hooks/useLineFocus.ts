import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import {
  filterCountLines,
  parseCounted,
  type CountLine,
  type CountView,
  type Entries,
} from '../lib/countSheet';
import { isSendable, type Drafts, type SheetLine } from '../lib/countSession';
import type { LineInfo } from '../lib/countSheetLoad';

export const SHOWN_STEP = 150;

/**
 * Moves between the count inputs of the lines shown: Enter or the down arrow
 * goes to the next line, the up arrow to the previous one.
 */
export function useLineFocus(
  all: readonly SheetLine[],
  entries: Entries,
  drafts: Drafts,
  info: ReadonlyMap<string, LineInfo>,
  view: CountView,
  query: string,
  clearFilters: () => void,
) {
  const issues = useMemo(
    () => new Set([...drafts].filter(([, draft]) => !isSendable(draft)).map(([key]) => key)),
    [drafts],
  );
  const visible = useMemo(
    () =>
      filterCountLines(
        all,
        entries,
        view,
        query,
        (line) => {
          const item = info.get(line.key);
          if (!item) return '';
          const barcodes = item.packs.map((pack) => pack.barcode ?? '');
          return [item.name, item.variant, item.sku, item.bin, ...item.codes, ...barcodes].join(
            ' ',
          );
        },
        issues,
      ),
    [all, entries, view, query, info, issues],
  );
  const inputs = useRef(new Map<string, HTMLInputElement | HTMLButtonElement>());
  const lastLine = useRef('');
  const [start, setStart] = useState(0);
  const [shown, setShown] = useState(SHOWN_STEP);
  const [flash, setFlash] = useState<string | null>(null);
  const first = start < visible.length ? start : 0;

  useEffect(() => {
    if (!flash) return;
    const timer = window.setTimeout(() => setFlash(null), 1200);
    return () => window.clearTimeout(timer);
  }, [flash]);

  const register = (key: string, el: HTMLInputElement | HTMLButtonElement | null) => {
    if (el) inputs.current.set(key, el);
    else inputs.current.delete(key);
  };

  const scrollTo = (key: string) => inputs.current.get(key)?.scrollIntoView({ block: 'nearest' });

  const focusLine = (key: string) => {
    const el = inputs.current.get(key);
    el?.focus();
    if (el instanceof HTMLInputElement) el.select();
    el?.scrollIntoView({ block: 'nearest' });
  };

  const show = (key: string, focus = false) => {
    lastLine.current = key;
    setFlash(key);
    let index = visible.findIndex((line) => line.key === key);
    if (index < 0) {
      clearFilters();
      index = all.findIndex((line) => line.key === key);
    }
    if (index < first || index >= first + shown) {
      setStart(Math.floor(Math.max(index, 0) / SHOWN_STEP) * SHOWN_STEP);
      setShown(SHOWN_STEP);
    }
    window.requestAnimationFrame(() => (focus ? focusLine(key) : scrollTo(key)));
  };

  const nextBlank = () => {
    const index = all.findIndex((line) => line.key === lastLine.current);
    const blank = (line: CountLine) => parseCounted(entries[line.key]) === undefined;
    const next = all.slice(index + 1).find(blank) ?? all.find(blank);
    if (next) show(next.key, true);
  };

  const moveFrom = (key: string, step: 1 | -1) => {
    const index = visible.findIndex((l) => l.key === key);
    if (index < 0) return;
    // A line counted by its serial numbers or batches has no input: go past it.
    for (let i = index + step; i >= 0 && i < visible.length; i += step) {
      const next = visible[i]?.key ?? '';
      if (inputs.current.get(next) instanceof HTMLInputElement) {
        focusLine(next);
        return;
      }
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>, key: string) => {
    if (event.key === 'Enter' || event.key === 'ArrowDown') {
      event.preventDefault();
      moveFrom(key, 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      moveFrom(key, -1);
    }
  };

  return {
    register,
    moveFrom,
    onKeyDown,
    lastLine,
    flash,
    first,
    shown,
    show,
    nextBlank,
    issues,
    visible,
    resetStart: () => setStart(0),
    showMore: () => setShown((count) => count + SHOWN_STEP),
    showEarlier: () => setStart(Math.max(0, first - SHOWN_STEP)),
  };
}
