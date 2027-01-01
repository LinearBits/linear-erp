import { useMemo } from 'react';
import {
  CalendarDaysIcon,
  CheckIcon,
  CopyIcon,
  HourglassIcon,
  ListChecksIcon,
  UsersIcon,
} from 'lucide-react';
import { countOf, showingOf } from '@erp/kit/format';
import { PanelShell, SIDEBAR_BUTTON, SIDEBAR_FIELD as FIELD } from '../shared/SidebarShell';
import {
  batchCsv,
  computeDuration,
  computeOverlap,
  countBusinessDays,
  parseBatchLine,
} from './sidebar-tools';
import type { ZoneEntry } from './useEpochWorkspace';

const DATE_LABEL = 'text-[12px] font-bold uppercase tracking-[.06em] text-ink3';
const HOUR_OPTIONS = Array.from({ length: 24 }, (_, hour) => (
  <option key={hour} value={hour}>
    {hour}:00
  </option>
));

function toDatetimeLocal(ms: number) {
  const date = new Date(ms);
  return new Date(ms - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

function timeOf(value: string): number {
  return value ? new Date(value).getTime() : NaN;
}

/** Paste timestamps or dates, one per line, and read each back as ISO 8601. */
export function BatchPanel({
  input,
  onInputChange,
  copied,
  onCopy,
  onClose,
}: {
  readonly input: string;
  readonly onInputChange: (input: string) => void;
  readonly copied: string | null;
  readonly onCopy: (value: string, id: string) => void;
  readonly onClose: () => void;
}) {
  const { results, total } = useMemo(() => {
    const lines = input
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
    return {
      total: lines.length,
      results: lines.slice(0, 300).map((line) => {
        const ms = parseBatchLine(line);
        return { input: line, ms, iso: ms !== null ? new Date(ms).toISOString() : null };
      }),
    };
  }, [input]);
  return (
    <PanelShell title="Batch converter" icon={ListChecksIcon} onClose={onClose}>
      <textarea
        id="epoch-batch-input"
        name="epoch-batch-input"
        className={`${FIELD} h-24 resize-none py-2 font-mono text-[12px]`}
        value={input}
        onChange={(event) => onInputChange(event.target.value)}
        placeholder={'Paste timestamps or dates, one per line\n1700000000\n2026-01-01T00:00:00Z'}
        aria-label="Timestamps or dates, one per line"
        autoCapitalize="off"
        spellCheck={false}
      />
      <div className="mt-2 flex items-center justify-between">
        <span className="text-[12px] text-ink3">{showingOf(results.length, total, 'line')}</span>
        <button
          tabIndex={!results.length ? -1 : 0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={() => onCopy(batchCsv(results), 'batch-csv')}
          disabled={!results.length}
        >
          {copied === 'batch-csv' ? <CheckIcon size={13} /> : <CopyIcon size={13} />} Copy as CSV
        </button>
      </div>
      <ul className="mt-2 grid max-h-[260px] gap-1 overflow-y-auto">
        {results.map((entry, index) => (
          <li
            key={index}
            className={`rounded-lg border px-2 py-1.5 font-mono text-[12px] ${entry.iso ? 'border-edge' : 'border-bad/40 text-bad'}`}
          >
            <div className="truncate text-ink3">{entry.input}</div>
            <div className="truncate">{entry.iso ?? 'unrecognized'}</div>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}

/** Compare working hours across up to four cities and find the hours that suit everyone. */
export function MeetingPanel({
  allZones,
  picked,
  onToggleZone,
  moment,
  workStart,
  workEnd,
  onWorkStartChange,
  onWorkEndChange,
  onClose,
}: {
  readonly allZones: readonly ZoneEntry[];
  readonly picked: readonly string[];
  readonly onToggleZone: (id: string) => void;
  readonly moment: number;
  readonly workStart: number;
  readonly workEnd: number;
  readonly onWorkStartChange: (hour: number) => void;
  readonly onWorkEndChange: (hour: number) => void;
  readonly onClose: () => void;
}) {
  // A zone can be removed elsewhere (e.g. the World card) after being picked
  // here; drop it from the active selection so it stops silently skewing the
  // overlap grid with no button left to deselect it.
  const validZones = useMemo(
    () => picked.filter((id) => allZones.some((entry) => entry.id === id)),
    [picked, allZones],
  );
  const overlap = useMemo(
    () => (validZones.length ? computeOverlap(validZones, moment, workStart, workEnd) : []),
    [validZones, moment, workStart, workEnd],
  );
  return (
    <PanelShell title="Meeting planner" icon={UsersIcon} onClose={onClose}>
      <p className="text-[12px] text-ink3">
        Pick up to 4 cities to compare working hours ({workStart}:00–{workEnd}:00 local).
      </p>
      <div className="mt-2 grid grid-cols-2 gap-1.5">
        {allZones.map((entry) => (
          <button
            tabIndex={0}
            key={entry.id}
            type="button"
            className={`truncate rounded-lg border px-2 py-1.5 text-start text-[12px] font-semibold transition ${picked.includes(entry.id) ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]' : 'border-edge bg-panel2 text-ink3'}`}
            aria-pressed={picked.includes(entry.id)}
            onClick={() => onToggleZone(entry.id)}
          >
            {entry.city}
          </button>
        ))}
      </div>
      <div className="mt-2 flex items-center gap-1.5">
        <span className="text-[12px] text-ink3">Hours</span>
        <select
          id="epoch-work-start"
          name="epoch-work-start"
          className="h-7 rounded-lg border border-edge bg-panel2 px-1 text-[12px]"
          aria-label="Working hours start"
          value={workStart}
          onChange={(event) => onWorkStartChange(Number(event.target.value))}
        >
          {HOUR_OPTIONS}
        </select>
        <span className="text-ink3">–</span>
        <select
          id="epoch-work-end"
          name="epoch-work-end"
          className="h-7 rounded-lg border border-edge bg-panel2 px-1 text-[12px]"
          aria-label="Working hours end"
          value={workEnd}
          onChange={(event) => onWorkEndChange(Number(event.target.value))}
        >
          {HOUR_OPTIONS}
        </select>
      </div>
      {validZones.length > 0 && (
        <div className="mt-3">
          <div className="grid grid-cols-[repeat(24,minmax(0,1fr))] gap-[2px]">
            {overlap.map((slot) => (
              <span
                key={slot.hourUtc}
                className={`h-6 rounded-sm ${slot.allInWindow ? 'bg-good' : 'bg-edge'}`}
                title={`${slot.hourUtc}:00 UTC — ${slot.allInWindow ? "everyone's in working hours" : 'outside working hours for someone'}`}
              />
            ))}
          </div>
          <div className="mt-1 flex justify-between text-[12px] text-ink3">
            <span>00:00 UTC</span>
            <span>23:00 UTC</span>
          </div>
          <p className="mt-2 text-[12px] text-ink3">
            {overlap.some((slot) => slot.allInWindow)
              ? `Green columns work for everyone: ${overlap
                  .filter((s) => s.allInWindow)
                  .map((s) => `${s.hourUtc}:00`)
                  .join(', ')} UTC.`
              : "No hour today falls in everyone's working hours — try a wider window."}
          </p>
        </div>
      )}
    </PanelShell>
  );
}

/** The exact span between two moments, in calendar units and in totals. */
export function AgePanel({
  from,
  to,
  onFromChange,
  onToChange,
  moment,
  now,
  onClose,
}: {
  readonly from: string;
  readonly to: string;
  readonly onFromChange: (value: string) => void;
  readonly onToChange: (value: string) => void;
  readonly moment: number;
  readonly now: number;
  readonly onClose: () => void;
}) {
  const result = useMemo(() => {
    const a = timeOf(from);
    const b = timeOf(to);
    if (Number.isNaN(a) || Number.isNaN(b)) return null;
    return computeDuration(a, b);
  }, [from, to]);
  return (
    <PanelShell title="Age & duration" icon={HourglassIcon} onClose={onClose}>
      <div className="grid gap-2">
        <label className={DATE_LABEL}>
          From
          <input
            id="epoch-age-from"
            name="epoch-age-from"
            className={`${FIELD} mt-1`}
            type="datetime-local"
            value={from}
            onChange={(event) => onFromChange(event.target.value)}
          />
        </label>
        <label className={DATE_LABEL}>
          To
          <input
            id="epoch-age-to"
            name="epoch-age-to"
            className={`${FIELD} mt-1`}
            type="datetime-local"
            value={to}
            onChange={(event) => onToChange(event.target.value)}
          />
        </label>
        <button
          tabIndex={0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={() => {
            onFromChange(toDatetimeLocal(moment));
            onToChange(toDatetimeLocal(now));
          }}
        >
          Use current moment → now
        </button>
      </div>
      {result && (
        <div className="mt-3 rounded-lg bg-[var(--eh-soft)] p-3">
          <strong className="block text-[14px] font-bold text-[var(--eh-ink)]">
            {result.negative ? '−' : ''}
            {result.years}y {result.months}mo {result.days}d {result.hours}h {result.minutes}m
          </strong>
          <small className="mt-1 block text-[12px] text-ink3">
            {countOf(result.totalDays, 'day')} · {countOf(result.totalHours, 'hour')} ·{' '}
            {countOf(result.totalMinutes, 'minute')}
          </small>
        </div>
      )}
    </PanelShell>
  );
}

/** Weekdays between two dates, with the weekend days it skipped. */
export function BizDaysPanel({
  from,
  to,
  onFromChange,
  onToChange,
  onClose,
}: {
  readonly from: string;
  readonly to: string;
  readonly onFromChange: (value: string) => void;
  readonly onToChange: (value: string) => void;
  readonly onClose: () => void;
}) {
  const result = useMemo(() => {
    const a = timeOf(from);
    const b = timeOf(to);
    if (Number.isNaN(a) || Number.isNaN(b)) return null;
    return countBusinessDays(a, b, new Set());
  }, [from, to]);
  return (
    <PanelShell title="Business days" icon={CalendarDaysIcon} onClose={onClose}>
      <div className="grid gap-2">
        <label className={DATE_LABEL}>
          From
          <input
            id="epoch-bizdays-from"
            name="epoch-bizdays-from"
            className={`${FIELD} mt-1`}
            type="date"
            value={from}
            onChange={(event) => onFromChange(event.target.value)}
          />
        </label>
        <label className={DATE_LABEL}>
          To
          <input
            id="epoch-bizdays-to"
            name="epoch-bizdays-to"
            className={`${FIELD} mt-1`}
            type="date"
            value={to}
            onChange={(event) => onToChange(event.target.value)}
          />
        </label>
      </div>
      {result && (
        <div className="mt-3 rounded-lg bg-[var(--eh-soft)] p-3">
          <strong className="block text-[20px] font-bold text-[var(--eh-ink)]">
            {countOf(result.businessDays, 'business day')}
          </strong>
          <small className="mt-1 block text-[12px] text-ink3">
            {countOf(result.totalDays, 'total day')} · {countOf(result.weekendDays, 'weekend day')}
          </small>
        </div>
      )}
    </PanelShell>
  );
}
