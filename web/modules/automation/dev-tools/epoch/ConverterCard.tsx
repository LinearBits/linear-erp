import {
  ArrowDownUpIcon,
  CheckIcon,
  CopyIcon,
  HistoryIcon,
  Link2Icon,
  RadioIcon,
  RotateCcwIcon,
  Wand2Icon,
  ZapIcon,
} from 'lucide-react';
import { formatDate, formatTime } from '@erp/kit/format';
import { PANEL, QUICK_BUTTON, SMALL_BUTTON } from '../shared/board';
import { CardHeading } from '../shared/CardHeading';
import { isDST } from './time-extras';
import { formatClock, formatLongDate, formatZoneName } from './time-format';
import type { EpochWorkspace } from './useEpochWorkspace';

const HOUR = 3600000;
const DAY = 86400000;

const QUICK_JUMPS = [
  ['−1 day', -DAY],
  ['−1 hour', -HOUR],
  ['+1 hour', HOUR],
  ['+1 day', DAY],
  ['+1 week', 7 * DAY],
] as const;

/** Card 01: type a timestamp or a date and see the other, in the chosen zone. */
export function ConverterCard({
  epoch,
  onFocus,
}: {
  readonly epoch: EpochWorkspace;
  readonly onFocus: () => void;
}) {
  const { moment, zone, copied, validEpoch, live } = epoch;
  const heroDst = isDST(moment, zone);
  return (
    <section
      className={`card converter-card w-full p-[clamp(16px,1.6vw,21px)] before:from-accent ${PANEL}`}
    >
      <CardHeading
        kind="hero"
        eyebrow="text-accent-text"
        step="01"
        icon={<ZapIcon size={12} fill="currentColor" />}
        lead="Start here"
        action="Convert"
        title="Start with a moment."
        onFocus={onFocus}
      >
        <div className="flex shrink-0 items-center gap-1.5">
          <button
            tabIndex={0}
            className="share-button nodrag grid size-9 place-items-center rounded-xl border border-edge bg-panel text-ink3 transition hover:-translate-y-px hover:border-[var(--eh)] hover:text-[var(--eh-ink)]"
            type="button"
            onClick={epoch.shareMoment}
            aria-label="Copy shareable link to this moment"
            title="Copy shareable link"
          >
            {copied === 'share' ? <CheckIcon size={15} /> : <Link2Icon size={15} />}
          </button>
          <button
            tabIndex={0}
            className="now-button nodrag inline-flex min-h-9 shrink-0 items-center justify-center gap-2 rounded-xl bg-ink px-3.5 text-[12px] font-bold text-bg shadow-lg shadow-ink/15 transition hover:-translate-y-px dark:bg-[var(--eh)]"
            type="button"
            onClick={epoch.setCurrent}
            aria-keyshortcuts="N"
          >
            <RadioIcon size={14} /> Use now
          </button>
        </div>
      </CardHeading>

      <div className="converter-grid mt-3 grid grid-cols-[minmax(0,1fr)_32px_minmax(0,1fr)] items-end gap-2 max-[620px]:grid-cols-1">
        <div
          className={`field-shell min-w-0 rounded-[14px] border bg-panel2 px-2.5 pb-2 pt-2 transition focus-within:border-[var(--eh)] focus-within:ring-4 focus-within:ring-[var(--eh-soft-2)] ${validEpoch ? 'border-edge' : 'has-error border-bad'}`}
        >
          <label htmlFor="epoch-input">Unix timestamp</label>
          <div className="field-control mt-1.5 flex min-w-0 items-center gap-1.5">
            <input
              className="h-7 min-w-0 w-full border-0 bg-transparent font-mono text-[clamp(14px,1.6vw,18px)] font-bold tracking-[-.045em] tabular-nums outline-none"
              id="epoch-input"
              name="epoch-timestamp"
              inputMode="numeric"
              autoComplete="off"
              value={epoch.epochText}
              onChange={epoch.changeEpoch}
              onBlur={() => {
                if (validEpoch && !live) epoch.recordRecent(moment);
              }}
              aria-invalid={!validEpoch}
            />
            <select
              id="epoch-unit"
              name="epoch-unit"
              className="h-8 w-[108px] shrink-0 cursor-pointer border-0 border-s border-edge bg-transparent ps-3 font-sans text-[13px] font-semibold text-ink2 outline-none"
              value={epoch.unit}
              onChange={epoch.changeUnit}
              aria-label="Timestamp precision"
            >
              <option value="seconds">seconds</option>
              <option value="milliseconds">milliseconds</option>
            </select>
          </div>
          {!validEpoch && <small>Enter a whole-number timestamp</small>}
        </div>

        <span
          className="swap-mark mb-2.5 grid size-8 place-items-center rounded-full border border-edge bg-panel text-accent-text max-[620px]:relative max-[620px]:z-10 max-[620px]:-my-3 max-[620px]:mx-auto max-[620px]:rotate-90"
          aria-hidden="true"
        >
          <ArrowDownUpIcon size={16} />
        </span>

        <div className="field-shell min-w-0 rounded-[14px] border border-edge bg-panel2 px-2.5 pb-2 pt-2 transition focus-within:border-[var(--eh)] focus-within:ring-4 focus-within:ring-[var(--eh-soft-2)]">
          <div className="field-label-row flex items-center justify-between gap-2">
            <label htmlFor="date-input">Local date &amp; time</label>
            <select
              id="epoch-zone"
              name="epoch-zone"
              className="max-w-[112px] cursor-pointer border-0 bg-transparent font-sans text-[12px] font-semibold text-accent-text outline-none"
              value={zone}
              onChange={(event) => epoch.setZone(event.target.value)}
              aria-label="Output time zone"
            >
              {epoch.allZones.map((entry) => (
                <option key={entry.id} value={entry.id}>
                  {entry.city}
                </option>
              ))}
            </select>
          </div>
          <div className="field-control date-control mt-1.5 flex min-w-0 items-center gap-1.5">
            <input
              className="h-7 min-w-0 w-full border-0 bg-transparent font-mono text-[13px] font-bold tracking-[-.03em] tabular-nums outline-none"
              id="date-input"
              name="epoch-local-date"
              type="datetime-local"
              step="0.001"
              value={epoch.dateText}
              onChange={epoch.changeDate}
              onBlur={() => {
                if (!live) epoch.recordRecent(moment);
              }}
            />
          </div>
        </div>
      </div>

      <div className="hero-result mt-2 grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-3 rounded-[var(--radius)] border border-border-default bg-surface-75 px-3 py-2.5 max-[620px]:grid-cols-[1fr_auto]">
        <div>
          <span className="heading-meta block text-foreground-lighter">
            {epoch.allZones.find((entry) => entry.id === zone)?.city} ·{' '}
            {formatZoneName(moment, zone)}
            {heroDst ? ' · DST' : ''}
          </span>
          <strong className="mt-1 block truncate text-xs font-medium text-foreground">
            {formatLongDate(moment, zone)}
          </strong>
        </div>
        <time className="font-mono text-[clamp(19px,2.25vw,28px)] font-medium tracking-[-.04em] tabular-nums text-accent-text">
          {formatClock(moment, zone)}
        </time>
        <button
          tabIndex={0}
          className="copy-primary inline-flex min-h-9 items-center justify-center gap-2 rounded-[var(--radius)] border border-border-brand bg-primary-solid px-3 text-xs font-medium text-primary-solid-foreground transition-colors hover:bg-primary-solid-hover active:scale-[0.98] max-[620px]:col-span-2"
          type="button"
          onClick={() => epoch.copy(epoch.iso, 'hero-iso')}
          aria-keyshortcuts="C"
        >
          {copied === 'hero-iso' ? <CheckIcon size={15} /> : <CopyIcon size={15} />}
          {copied === 'hero-iso' ? 'Copied' : 'Copy ISO'}
        </button>
      </div>

      <div
        className="quick-actions quick-scroll nowheel mt-2 flex items-center gap-1 overflow-x-auto max-[620px]:-me-4 max-[620px]:pe-4"
        role="group"
        aria-label="Quick time adjustments"
      >
        <span className="me-1 shrink-0 font-sans text-[12px] font-normal uppercase tracking-[.04em] text-ink3">
          Quick jump
        </span>
        {QUICK_JUMPS.map(([label, amount]) => (
          <button
            tabIndex={0}
            key={label}
            className={QUICK_BUTTON}
            type="button"
            onClick={() => epoch.shiftMoment(amount)}
          >
            {label}
          </button>
        ))}
        <button
          tabIndex={0}
          className={QUICK_BUTTON}
          type="button"
          onClick={() => epoch.jumpToMoment(Math.floor(moment / DAY) * DAY)}
        >
          UTC midnight
        </button>
        <button tabIndex={0} className={QUICK_BUTTON} type="button" onClick={epoch.startOfDay}>
          <RotateCcwIcon size={14} /> Start of day
        </button>
      </div>

      <form
        className="natural-row mt-2 flex items-center gap-1.5"
        onSubmit={(event) => {
          event.preventDefault();
          epoch.applyNaturalJump();
        }}
      >
        <span
          className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent/10 text-accent-text"
          aria-hidden="true"
        >
          <Wand2Icon size={13} />
        </span>
        <input
          id="epoch-smart-jump"
          name="epoch-smart-jump"
          className={`h-8 w-full min-w-0 rounded-lg border bg-panel px-2.5 font-mono text-[12px] tabular-nums outline-none transition placeholder:font-sans placeholder:text-ink3 focus:border-[var(--eh)] ${epoch.naturalError ? 'border-bad' : 'border-edge'}`}
          value={epoch.naturalText}
          onChange={(event) => epoch.changeNaturalText(event.target.value)}
          placeholder='Smart jump — try "+2h", "tomorrow 9am", "next fri", then Enter'
          aria-label="Smart jump expression"
          aria-invalid={epoch.naturalError}
          enterKeyHint="go"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
        />
        <button type="submit" className="sr-only" tabIndex={-1}>
          Apply smart jump
        </button>
      </form>

      {epoch.mounted && epoch.recents.length > 0 && (
        <div
          className="recents-row quick-scroll nowheel mt-2 flex items-center gap-1 overflow-x-auto"
          role="group"
          aria-label="Recently used moments"
        >
          <span className="me-1 inline-flex shrink-0 items-center gap-1 font-sans text-[12px] uppercase tracking-[.04em] text-ink3">
            <HistoryIcon size={11} /> Recent
          </span>
          {epoch.recents.map((entry) => (
            <button
              tabIndex={0}
              className={`${SMALL_BUTTON} nodrag shrink-0 font-mono tabular-nums`}
              type="button"
              key={entry}
              onClick={() => epoch.restoreRecent(entry)}
              title={new Date(entry).toISOString()}
            >
              {`${formatDate(entry, { year: false })} ${formatTime(entry, { hourCycle: 'h23' })}`}
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
