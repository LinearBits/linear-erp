import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { InfoIcon } from 'lucide-react';
import { countOf } from '@erp/kit/format';
import { gridToExpression, rampStep, type Cell, type Check as AuditCheck } from './cron';
import type { Schedule } from './useSchedule';

const ROWS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
const ROW_SHORT = ['MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT', 'SUN'];

/**
 * Painting the week grid: a pointer drag or a Shift+arrow keyboard selection
 * previews the nearest cron, and releasing (or Enter) writes it. ⌘/Ctrl adds
 * to the cells already lit. Audit evidence pulses its cells.
 */
export function useGridPaint({
  effective,
  shownCounts,
  applyExpression,
}: {
  readonly effective: string;
  readonly shownCounts: number[][];
  readonly applyExpression: (next: string) => void;
}) {
  const [hovered, setHovered] = useState<Cell | null>(null);
  const [picked, setPicked] = useState<Cell[] | null>(null);
  const [pulsing, setPulsing] = useState<Cell[]>([]);
  const [cursor, setCursor] = useState<Cell>({ dow: 0, hour: 0 });
  const gridRef = useRef<HTMLDivElement>(null);
  const anchorRef = useRef<Cell | null>(null);
  const additiveRef = useRef(false);
  const pointerDragRef = useRef(false);

  const rectCells = useCallback((a: Cell, b: Cell): Cell[] => {
    const cells: Cell[] = [];
    const [r0, r1] = [Math.min(a.dow, b.dow), Math.max(a.dow, b.dow)];
    const [h0, h1] = [Math.min(a.hour, b.hour), Math.max(a.hour, b.hour)];
    for (let r = r0; r <= r1; r++) for (let h = h0; h <= h1; h++) cells.push({ dow: r, hour: h });
    return cells;
  }, []);

  const preview = useMemo(
    () => (picked ? gridToExpression(picked, effective) : null),
    [picked, effective],
  );

  /** Cells currently lit, so a ⌘-drag can add to the schedule instead of replacing it. */
  const litCells = useMemo(() => {
    const out: Cell[] = [];
    for (let r = 0; r < 7; r++)
      for (let h = 0; h < 24; h++)
        if ((shownCounts[r]?.[h] ?? 0) > 0) out.push({ dow: r, hour: h });
    return out;
  }, [shownCounts]);

  const mergePick = useCallback(
    (rect: Cell[]) => {
      if (!additiveRef.current) return rect;
      const seen = new Set(rect.map((c) => `${c.dow}:${c.hour}`));
      return [...rect, ...litCells.filter((c) => !seen.has(`${c.dow}:${c.hour}`))];
    },
    [litCells],
  );

  const onCellDown = useCallback(
    (cell: Cell, event: React.PointerEvent<HTMLElement>) => {
      // Deliberately no setPointerCapture: capturing routes every later pointer
      // event to the origin cell, so the pointer could never reach another one.
      additiveRef.current = event.metaKey || event.ctrlKey;
      anchorRef.current = cell;
      pointerDragRef.current = true;
      setPicked(mergePick([cell]));
    },
    [mergePick],
  );

  /** Abandon any in-flight selection without writing it. */
  const clearPick = useCallback(() => {
    anchorRef.current = null;
    pointerDragRef.current = false;
    setPicked(null);
  }, []);

  /** Hit-test from coordinates so the drag works for mouse and touch alike. */
  const cellFromPoint = useCallback((x: number, y: number): Cell | null => {
    const el = document.elementFromPoint(x, y);
    const cell = el instanceof Element ? el.closest<HTMLElement>('.cell') : null;
    if (!cell?.dataset.dow || !cell.dataset.hour) return null;
    return { dow: Number(cell.dataset.dow), hour: Number(cell.dataset.hour) };
  }, []);

  const onGridPointerMove = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      const cell = cellFromPoint(event.clientX, event.clientY);
      if (!cell) return;
      setHovered(cell);
      if (!anchorRef.current) return;
      event.preventDefault();
      setPicked(mergePick(rectCells(anchorRef.current, cell)));
    },
    [cellFromPoint, rectCells, mergePick],
  );

  const onCellUp = useCallback(() => {
    if (!anchorRef.current || !picked) return;
    const write = gridToExpression(picked, effective);
    clearPick();
    applyExpression(write.expression);
  }, [picked, effective, applyExpression, clearPick]);

  useEffect(() => {
    // Only a pointer drag may be committed by a stray pointerup. A keyboard-set
    // anchor must never be applied by an unrelated click elsewhere on the page.
    const cancel = () => {
      if (pointerDragRef.current) onCellUp();
    };
    window.addEventListener('pointerup', cancel);
    return () => window.removeEventListener('pointerup', cancel);
  }, [onCellUp]);

  // Roving cell cursor — the keyboard equivalent of the drag, so the grid is
  // fully operable without a pointer.
  const focusCell = useCallback((cell: Cell) => {
    setCursor(cell);
    setHovered(cell);
    const el = gridRef.current?.querySelector<HTMLElement>(
      `[data-dow="${cell.dow}"][data-hour="${cell.hour}"]`,
    );
    el?.focus();
  }, []);

  const onGridKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLDivElement>) => {
      const { dow, hour } = cursor;
      const moves: Record<string, Cell> = {
        ArrowRight: { dow, hour: Math.min(23, hour + 1) },
        ArrowLeft: { dow, hour: Math.max(0, hour - 1) },
        ArrowDown: { dow: Math.min(6, dow + 1), hour },
        ArrowUp: { dow: Math.max(0, dow - 1), hour },
        Home: { dow, hour: 0 },
        End: { dow, hour: 23 },
      };
      const next = moves[event.key];
      if (next) {
        event.preventDefault();
        if (event.shiftKey && anchorRef.current)
          setPicked(mergePick(rectCells(anchorRef.current, next)));
        else clearPick();
        focusCell(next);
        return;
      }
      if (event.key === ' ' || event.key === 'Enter') {
        event.preventDefault();
        const cells = picked?.length ? picked : [cursor];
        clearPick();
        applyExpression(gridToExpression(cells, effective).expression);
        return;
      }
      if (event.key === 'Shift' && !anchorRef.current) anchorRef.current = cursor;
    },
    [cursor, picked, effective, applyExpression, focusCell, rectCells, mergePick, clearPick],
  );

  const showEvidence = useCallback((check: AuditCheck) => {
    if (!check.show?.grid?.length) return;
    // scrollIntoView's explicit "smooth" overrides the CSS scroll-behavior that
    // the reduced-motion block sets, so the query has to be read here.
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    gridRef.current?.scrollIntoView({ block: 'nearest', behavior: reduce ? 'auto' : 'smooth' });
    setPulsing(check.show.grid);
    window.setTimeout(() => setPulsing([]), reduce ? 1600 : 900);
  }, []);

  return {
    hovered,
    setHovered,
    picked,
    pulsing,
    cursor,
    setCursor,
    gridRef,
    preview,
    onCellDown,
    onCellUp,
    clearPick,
    onGridPointerMove,
    onGridKeyDown,
    showEvidence,
  };
}

type GridPaint = ReturnType<typeof useGridPaint>;

/** "When it fires": the week grid, its legend, the hovered hour's minutes, and the stale badge. */
export function WhenItFires({
  schedule,
  paint,
  zone,
}: {
  readonly schedule: Schedule;
  readonly paint: GridPaint;
  readonly zone: string;
}) {
  const { parsed, freq, shown, stale, runs } = schedule;
  const { hovered, picked, pulsing, cursor, preview } = paint;
  const shownCounts = shown.counts;

  const hoveredMinutes = useMemo(() => {
    if (parsed.kind !== 'fields' || !hovered) return null;
    const lit = (shownCounts[hovered.dow]?.[hovered.hour] ?? 0) > 0;
    if (!lit) return null;
    return parsed.fields.minute.set;
  }, [parsed, hovered, shownCounts]);

  /** The grid cell the next run lands on, in the schedule zone. */
  const nextCell = useMemo(() => {
    if (!runs[0] || stale) return null;
    try {
      const parts = new Intl.DateTimeFormat('en-US', {
        timeZone: zone,
        weekday: 'short',
        hour: '2-digit',
        hourCycle: 'h23',
      }).formatToParts(runs[0]);
      const wd = parts.find((p) => p.type === 'weekday')?.value ?? '';
      const hour = Number(parts.find((p) => p.type === 'hour')?.value);
      const jsDay = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].indexOf(wd);
      if (jsDay < 0 || Number.isNaN(hour)) return null;
      return { dow: (jsDay + 6) % 7, hour: hour % 24 };
    } catch {
      return null;
    }
  }, [runs, zone, stale]);

  return (
    <section className={`grid-section ${stale ? 'is-stale' : ''}`} aria-labelledby="grid-h">
      <div className="panel-head">
        <h2 id="grid-h">When it fires</h2>
        <p
          className={`freq ${stale ? '' : freq.never ? 'is-err' : freq.perActiveDay > 288 ? 'is-warn' : ''}`}
          id="freq"
        >
          {preview
            ? preview.exact
              ? `${countOf(preview.selected, 'cell')} selected · ${preview.expression}`
              : `Nearest cron: ${preview.expression} — fires ${preview.covered}×, you selected ${preview.selected}. Cron can't express the difference.`
            : shown.freqText}
        </p>
      </div>

      <div
        className="grid-wrap"
        onPointerMove={paint.onGridPointerMove}
        onPointerLeave={() => paint.setHovered(null)}
      >
        <div className="grid-cols" aria-hidden="true">
          <span />
          {[0, 3, 6, 9, 12, 15, 18, 21].map((h) => (
            <span className="grid-col-label" key={h}>
              {String(h).padStart(2, '0')}
            </span>
          ))}
        </div>
        <div
          className="grid-body"
          role="grid"
          aria-labelledby="grid-h"
          aria-describedby="freq"
          onKeyDown={paint.onGridKeyDown}
          onBlur={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) paint.clearPick();
          }}
          ref={paint.gridRef}
        >
          {ROWS.map((label, r) => (
            <div className="grid-row" role="row" key={label}>
              <span className="grid-rowhead" role="rowheader">
                <span className="sr-only">{label}</span>
                <span className="rowhead-abbr" aria-hidden="true">
                  {ROW_SHORT[r]}
                </span>
                <span className="rowhead-mini" aria-hidden="true">
                  {ROW_SHORT[r]?.[0]}
                </span>
              </span>
              {Array.from({ length: 24 }, (_, h) => {
                const n = shownCounts[r]?.[h] ?? 0;
                const step = rampStep(n);
                const isDom = shown.domCounts
                  ? (shown.domCounts[r]?.[h] ?? 0) > 0 && shown.counts[r]?.[h] === 0
                  : false;
                const isPicked = picked?.some((c) => c.dow === r && c.hour === h) ?? false;
                const isPulsing = pulsing.some((c) => c.dow === r && c.hour === h);
                const isNextFire = nextCell?.dow === r && nextCell?.hour === h;
                return (
                  // A <div role="gridcell"> rather than a <button>: ARIA in
                  // HTML does not allow gridcell on button, and activation
                  // flows through the grid's own key handler regardless.
                  <div
                    key={h}
                    role="gridcell"
                    className={`cell ${isPicked ? 'is-picked' : ''} ${isDom ? 'is-dom' : ''} ${isPulsing ? 'is-pulsing' : ''} ${isNextFire ? 'is-nextfire' : ''}`}
                    data-step={step}
                    data-dow={r}
                    data-hour={h}
                    style={{ '--col': h } as CSSProperties}
                    aria-selected={n > 0}
                    aria-label={`${label} ${String(h).padStart(2, '0')}:00 — ${n === 0 ? 'no runs' : `fires ${countOf(n, 'time')}`}${isNextFire ? ', next run' : ''}`}
                    tabIndex={cursor.dow === r && cursor.hour === h ? 0 : -1}
                    onPointerDown={(e) => paint.onCellDown({ dow: r, hour: h }, e)}
                    onPointerUp={paint.onCellUp}
                    onFocus={() => {
                      paint.setCursor({ dow: r, hour: h });
                      paint.setHovered({ dow: r, hour: h });
                    }}
                  />
                );
              })}
            </div>
          ))}
        </div>

        {shown.mode === 'or-trap' ? (
          <p className="grid-legend">
            <b>
              <span className="swatch" /> day-of-week
            </b>
            <b>
              <span className="swatch is-hatch" /> day-of-month
            </b>
            <span>Cron fires on either.</span>
          </p>
        ) : shown.mode === 'conditional' ? (
          <p className="grid-legend">Shape shown for days when the date matches.</p>
        ) : null}

        <div className="minutes">
          <div className="minute-ticks" aria-hidden="true">
            {Array.from({ length: 60 }, (_, m) => (
              <span key={m} className={`tick ${hoveredMinutes?.has(m) ? 'is-on' : ''}`} />
            ))}
          </div>
          <p className="minute-caption">
            {hovered && hoveredMinutes
              ? `${ROW_SHORT[hovered.dow]} ${String(hovered.hour).padStart(2, '0')}:00 — fires at ${[
                  ...hoveredMinutes,
                ]
                  .sort((a, b) => a - b)
                  .slice(0, 8)
                  .map((m) => `:${String(m).padStart(2, '0')}`)
                  .join(' ')}${hoveredMinutes.size > 8 ? ' …' : ''}`
              : 'Hover an hour to see its minutes'}
          </p>
        </div>

        {stale ? (
          <p className="stale-badge">
            <InfoIcon size={12} aria-hidden="true" />
            Showing your last valid schedule
          </p>
        ) : null}
      </div>
    </section>
  );
}
