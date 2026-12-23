import { useMemo, useRef } from 'react';
import {
  BracesIcon,
  CalendarPlusIcon,
  Code2Icon,
  Globe2Icon,
  SparklesIcon,
  TimerResetIcon,
  TriangleAlertIcon,
  XIcon,
} from 'lucide-react';
import { useFocusRescue } from '@erp/components/focusRescue';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { COPY_BUTTON, CopyAction, PANEL, SMALL_BUTTON } from '../shared/board';
import { CardHeading } from '../shared/CardHeading';
import { CODE_LANGUAGES } from '../shared/code-languages';
import { REMOVE_CONTROL } from '../shared/SidebarShell';
import { extraFormats, isDST } from './time-extras';
import {
  codeFor,
  formatClock,
  formatDuration,
  formatRelative,
  formatZoneName,
  getCalendarStats,
} from './time-format';
import type { EpochWorkspace } from './useEpochWorkspace';

const MAX_32_BIT_MOMENT = 2147483647000;

interface CardProps {
  readonly epoch: EpochWorkspace;
  readonly onFocus: () => void;
}

/** Card 02: the moment on every world clock; a row picks the primary zone. */
export function WorldCard({ epoch, onFocus }: CardProps) {
  const { moment, zone } = epoch;
  const addCityRef = useRef<HTMLSelectElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef, { control: REMOVE_CONTROL, fallback: addCityRef });
  return (
    <section
      className={`card world-card w-full p-4 before:from-emerald-500 min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-emerald-600 dark:text-emerald-400"
        step="02"
        icon={<Globe2Icon size={12} />}
        lead="Next"
        action="Compare"
        title="See it everywhere"
        onFocus={onFocus}
      >
        <span className="selection-badge inline-flex items-center rounded-full border border-edge bg-panel2 px-2.5 py-1.5 font-mono text-[9px] font-bold text-emerald-600 dark:text-emerald-400">
          {formatZoneName(moment, zone)}
        </span>
      </CardHeading>
      <div ref={listRef} className="world-list mt-3 grid grid-cols-2 gap-1.5">
        {epoch.allZones.map((entry, index) => {
          const custom = entry.country === 'Custom';
          const zoneDst = isDST(moment, entry.id);
          return (
            <div
              key={entry.id}
              data-row-key={custom ? entry.id : undefined}
              className={`group relative min-w-0 ${index === 0 ? 'col-span-2' : ''}`}
            >
              <button
                tabIndex={0}
                className={`world-row grid min-h-11 w-full min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2 rounded-xl border p-2 text-start transition hover:border-emerald-500/30 hover:bg-emerald-50 dark:hover:bg-emerald-500/10 ${zone === entry.id ? 'is-selected border-emerald-500/30 bg-emerald-50 dark:bg-emerald-500/10' : 'border-edge bg-panel2'}`}
                type="button"
                aria-pressed={zone === entry.id}
                onClick={() => epoch.setZone(entry.id)}
              >
                <span className="world-city min-w-0">
                  <strong className="block truncate text-[11px] font-bold">{entry.city}</strong>
                  {zoneDst && (
                    <small className="mt-0.5 inline-block rounded-full bg-amber-400/20 px-1 text-[7px] font-extrabold uppercase tracking-[.08em] text-amber-600 dark:text-amber-400">
                      DST
                    </small>
                  )}
                </span>
                <span className="world-time min-w-[60px] text-end">
                  <strong className="block font-mono text-[13px] font-bold tabular-nums text-emerald-600 dark:text-emerald-400">
                    {formatClock(moment, entry.id, false)}
                  </strong>
                  <small className="mt-0.5 block text-[8px] text-ink3">
                    {formatZoneName(moment, entry.id)}
                  </small>
                </span>
              </button>
              {custom && (
                <button
                  tabIndex={0}
                  type="button"
                  className="nodrag absolute -end-1.5 -top-1.5 grid size-4 cursor-pointer place-items-center rounded-full border border-edge bg-panel text-ink3 opacity-0 transition-opacity hover:text-bad focus-visible:opacity-100 group-hover:opacity-100 max-[620px]:size-6 max-[620px]:opacity-100 [@media(hover:none)]:opacity-100"
                  aria-label={`Remove ${entry.city}`}
                  data-remove
                  title={`Remove ${entry.city}`}
                  onClick={() => epoch.removeZone(entry.id)}
                >
                  <XIcon size={10} aria-hidden="true" />
                </button>
              )}
            </div>
          );
        })}
      </div>
      {epoch.mounted && epoch.zoneOptions.length > 0 && (
        <select
          ref={addCityRef}
          className="nodrag mt-2 h-8 w-full cursor-pointer rounded-lg border border-dashed border-edge bg-transparent px-2 font-sans text-[11px] font-semibold text-ink3 outline-none transition hover:border-emerald-500 hover:text-emerald-600"
          defaultValue=""
          onChange={epoch.addZone}
          aria-label="Add a city to the world clock"
        >
          <option value="" disabled>
            + Add a city…
          </option>
          {epoch.zoneOptions.map((id) => (
            <option key={id} value={id}>
              {id.replace(/_/g, ' ')}
            </option>
          ))}
        </select>
      )}
    </section>
  );
}

/** Card 03: the moment in every production format, each one copyable. */
export function FormatsCard({ epoch, onFocus }: CardProps) {
  const { moment, iso } = epoch;
  const formats = [
    { label: 'ISO 8601', value: iso },
    { label: 'RFC 7231', value: new Date(moment).toUTCString() },
    { label: 'Unix seconds', value: String(Math.floor(moment / 1000)) },
    { label: 'Unix milliseconds', value: String(moment) },
    { label: 'SQL UTC', value: `${iso.slice(0, 19).replace('T', ' ')} UTC` },
    { label: 'Date key', value: iso.slice(0, 10) },
    ...extraFormats(moment),
  ];
  return (
    <section
      className={`card formats-card w-full p-[15px] before:from-accent min-[621px]:pt-7 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-accent-text"
        step="03"
        icon={<BracesIcon size={12} />}
        lead="Take it"
        action="Copy"
        title="Copy what you need"
        onFocus={onFocus}
      >
        <span className="count-badge grid size-7 place-items-center rounded-full border border-edge bg-panel2 font-mono text-[10px] font-bold text-accent-text">
          {formats.length}
        </span>
      </CardHeading>
      <div className="format-list code-scroll nowheel mt-2.5 grid max-h-[228px] overflow-y-auto pe-1 max-[620px]:max-h-[300px]">
        {formats.map((entry, index) => (
          <div
            className="format-row grid min-h-8 grid-cols-[72px_minmax(0,1fr)_28px] items-center gap-2 border-b border-edge last:border-0 max-[620px]:min-h-10 max-[620px]:grid-cols-[76px_minmax(0,1fr)_32px]"
            key={entry.label}
          >
            <span className="text-[8px] font-bold text-ink3">{entry.label}</span>
            <code className="truncate font-mono text-[9px] tabular-nums">{entry.value}</code>
            <CopyAction
              value={entry.value}
              id={`format-${index}`}
              label={entry.label}
              copied={epoch.copied}
              onCopy={epoch.copy}
            />
          </div>
        ))}
      </div>
    </section>
  );
}

const CALENDAR_TILE = 'rounded-[10px] border border-edge bg-panel2 px-1 py-2 text-center';
const CALENDAR_LABEL = 'block truncate text-[7px] font-semibold text-ink3';

/** Card 04: how far the moment is from now, a week-long slider, and its calendar facts. */
export function RelativeCard({ epoch, onFocus }: CardProps) {
  const { moment, now, zone } = epoch;
  const sliderValue = Math.max(-168, Math.min(168, Math.round((moment - now) / 3600000)));
  const calendar = useMemo(() => getCalendarStats(moment, zone), [moment, zone]);
  const tiles = [
    ['ISO week', `W${calendar.week}`],
    ['Day of year', String(calendar.dayOfYear)],
    ['Quarter', `Q${calendar.quarter}`],
    ['Year', `${calendar.yearProgress}%`],
  ] as const;
  return (
    <section
      className={`card relative-card w-full p-[15px] before:from-amber-500 min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-amber-600 dark:text-amber-400"
        step="04"
        icon={<TimerResetIcon size={12} />}
        lead="Play"
        action="Explore"
        title="Move through time"
        onFocus={onFocus}
      >
        <button
          tabIndex={0}
          className={`nodrag ${COPY_BUTTON}`}
          type="button"
          onClick={epoch.downloadIcs}
          aria-label="Download this moment as a calendar event"
          title="Download .ics calendar event"
        >
          <CalendarPlusIcon size={14} />
        </button>
      </CardHeading>
      <div className="relative-hero mt-3 rounded-[14px] bg-amber-50 p-3 dark:bg-amber-400/10">
        <strong className="block font-[family-name:var(--font-playful)] text-2xl font-semibold leading-none tracking-[-.025em]">
          {formatRelative(moment, now)}
        </strong>
        <span className="mt-1.5 block font-mono text-[8px] font-semibold tabular-nums text-amber-600 dark:text-amber-400">
          {formatDuration(moment, now)} · {formatCount(Math.round((moment - now) / 1000))} sec
        </span>
      </div>
      <input
        className="time-range mt-4 h-1 w-full cursor-pointer accent-amber-500"
        type="range"
        min="-168"
        max="168"
        value={sliderValue}
        onChange={(event) => epoch.setRelativeHours(Number(event.target.value))}
        aria-label="Move moment within one week"
      />
      <div className="range-labels mt-1.5 flex justify-between text-[8px] font-semibold text-ink3">
        <span>−7 days</span>
        <span>now</span>
        <span>+7 days</span>
      </div>
      <div className="relative-presets mt-2.5 grid grid-cols-3 gap-1.5">
        <button
          tabIndex={0}
          className={SMALL_BUTTON}
          type="button"
          onClick={() => epoch.setRelativeHours(-24)}
        >
          Yesterday
        </button>
        <button
          tabIndex={0}
          className={SMALL_BUTTON}
          type="button"
          onClick={() => epoch.setRelativeHours(0)}
        >
          Now
        </button>
        <button
          tabIndex={0}
          className={SMALL_BUTTON}
          type="button"
          onClick={() => epoch.setRelativeHours(24)}
        >
          Tomorrow
        </button>
      </div>
      <div className="calendar-strip mt-2.5 grid grid-cols-4 gap-1.5">
        {tiles.map(([label, value]) => (
          <span className={CALENDAR_TILE} key={label}>
            <small className={CALENDAR_LABEL}>{label}</small>
            <strong className="mt-1 block font-mono text-[11px]">{value}</strong>
          </span>
        ))}
      </div>
    </section>
  );
}

/** Card 05: the moment as code in each language, and how close it is to 2038. */
export function CodeCard({ epoch, onFocus }: CardProps) {
  const { moment, language } = epoch;
  const code = useMemo(() => codeFor(language, moment), [language, moment]);
  const remaining = MAX_32_BIT_MOMENT - moment;
  const horizonYears = Math.abs(remaining) / 31557600000;
  const horizonProgress = Math.min(100, Math.max(0, (moment / MAX_32_BIT_MOMENT) * 100));
  return (
    <section
      className={`card code-card w-full p-[15px] before:from-rose-500 min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-rose-600 dark:text-rose-400"
        step="05"
        icon={<Code2Icon size={12} />}
        lead="Finish"
        action="Ship"
        title="Drop it into code"
        onFocus={onFocus}
      >
        <CopyAction
          value={code}
          id="code"
          label="code snippet"
          copied={epoch.copied}
          onCopy={epoch.copy}
        />
      </CardHeading>
      <div
        className="language-tabs nowheel mt-3 flex gap-1.5 overflow-x-auto"
        role="tablist"
        aria-label="Programming languages"
      >
        {CODE_LANGUAGES.map((entry) => (
          <button
            tabIndex={0}
            className={`min-h-7 shrink-0 rounded-lg px-2.5 text-[8px] font-bold transition max-[620px]:min-h-8 max-[620px]:flex-1 ${language === entry ? 'is-active bg-rose-500 text-white' : 'bg-panel2 text-ink3 hover:bg-rose-500 hover:text-white'}`}
            key={entry}
            onClick={() => {
              epoch.setLanguage(entry);
            }}
            role="tab"
            aria-selected={language === entry}
            type="button"
          >
            {entry === 'JavaScript' ? 'JS' : entry}
          </button>
        ))}
      </div>
      <pre className="code-scroll nowheel mt-2 max-h-[108px] min-h-[108px] overflow-auto rounded-[14px] border border-white/10 bg-[#151720] p-3 text-[#c9ffd5] max-[820px]:max-h-[118px] max-[820px]:min-h-[118px]">
        <code className="whitespace-pre-wrap font-mono text-[8.5px] leading-relaxed">{code}</code>
      </pre>
      <div className="horizon-card mt-2 grid grid-cols-[auto_minmax(0,1fr)_minmax(55px,.75fr)_auto] items-center gap-2 rounded-xl bg-rose-50 p-2 text-rose-500 dark:bg-rose-500/10 dark:text-rose-400">
        <span className="horizon-icon grid size-7 place-items-center rounded-lg bg-rose-500/10">
          <TriangleAlertIcon size={15} />
        </span>
        <div>
          <strong className="block text-[9px] text-ink">The 2038 horizon</strong>
          <small className="mt-0.5 block text-[7px]">
            {remaining < 0 ? 'Limit passed' : `${formatDecimal(horizonYears, 2)} years remaining`}
          </small>
        </div>
        <div className="horizon-meter h-1.5 overflow-hidden rounded-full bg-rose-500/15">
          <i
            className="block h-full rounded-full bg-rose-500"
            style={{ width: `${horizonProgress}%` }}
          />
        </div>
        <SparklesIcon size={14} />
      </div>
    </section>
  );
}
