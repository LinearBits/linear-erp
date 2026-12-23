import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { usePageKeys } from './pageKeys';

const STEP_CLS = cn(
  'grid size-7 place-items-center text-ink2 not-aria-disabled:hover:bg-[var(--eh-soft,var(--panel2))] not-aria-disabled:hover:text-ink aria-disabled:cursor-not-allowed aria-disabled:opacity-40 pointer-coarse:size-8',
  RADIUS_CTRL,
  focusRing,
);

/** The stepper's page keys: free of the shell's `[` (rail), `n` (New), `j`/`k` (rows), and arrows. */
const KEYS = { back: ',', forward: '.', today: 't' } as const;

/**
 * Previous / today / next over a day, a week, or a month, with the period
 * named between. `shortcuts` adds `,` (previous), `.` (next), and `t` (today)
 * as page keys, announced on the buttons and listed in the `?` sheet; turn it
 * on for one stepper per page. In a toolbar that prints its parameters it
 * prints as "Year: 2026" (`printLabel` replaces the capitalised `unit`).
 */
export function PeriodStepper({
  label,
  unit,
  onStep,
  onToday,
  todayLabel = 'Today',
  canStepBack = true,
  canStepForward = true,
  shortcuts = false,
  printLabel,
}: {
  readonly label: string;
  /** "day", "week": read in the buttons' accessible names. */
  readonly unit: string;
  readonly onStep: (step: -1 | 1) => void;
  readonly onToday: () => void;
  readonly todayLabel?: string;
  /** False at the first period there is data for. */
  readonly canStepBack?: boolean | undefined;
  /** False at the latest period (this year, this month). */
  readonly canStepForward?: boolean | undefined;
  readonly shortcuts?: boolean | undefined;
  /** Names the period on paper ("Pay period"); the unit with a capital by default. */
  readonly printLabel?: string | undefined;
}) {
  usePageKeys(
    {
      [KEYS.back]: {
        run: () => (canStepBack ? onStep(-1) : false),
        label: `Previous ${unit}`,
      },
      [KEYS.forward]: {
        run: () => (canStepForward ? onStep(1) : false),
        label: `Next ${unit}`,
      },
      [KEYS.today]: { run: onToday, label: todayLabel },
    },
    shortcuts,
  );
  const keyOf = (key: string) => (shortcuts ? key : undefined);
  const hint = (name: string, key: string) => (shortcuts ? `${name} (${key})` : undefined);
  return (
    <div
      role="group"
      aria-label={`Choose the ${unit}`}
      data-print-label={printLabel ?? `${unit.charAt(0).toUpperCase()}${unit.slice(1)}`}
      className="erp-stepper inline-flex min-w-0 items-center divide-x divide-edge/60 overflow-hidden rounded-[var(--radius)] border border-edge bg-panel"
    >
      <button
        tabIndex={0}
        type="button"
        className={cn(
          STEP_CLS,
          'size-7 rounded-none focus-visible:ring-inset pointer-coarse:size-11',
        )}
        aria-label={`Previous ${unit}`}
        aria-keyshortcuts={keyOf(KEYS.back)}
        title={hint(`Previous ${unit}`, KEYS.back)}
        aria-disabled={canStepBack ? undefined : true}
        onClick={() => {
          if (canStepBack) onStep(-1);
        }}
      >
        <ChevronLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
      </button>
      <span
        aria-live="polite"
        className={cn(
          chromeText.xs,
          'inline-flex min-w-0 items-center gap-1.5 truncate px-2 py-1 font-semibold text-ink tabular-nums',
        )}
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 12 12"
          className="size-3 shrink-0 text-[var(--eh-ink,var(--accent))]"
        >
          <rect
            x="1.25"
            y="2.25"
            width="9.5"
            height="8.25"
            rx="1.8"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.2"
          />
          <path
            d="M1.5 5H10.5M4 1.2V3M8 1.2V3"
            stroke="currentColor"
            strokeWidth="1.2"
            strokeLinecap="round"
          />
        </svg>
        <span className="truncate">{label}</span>
      </span>
      <button
        tabIndex={0}
        type="button"
        className={cn(
          STEP_CLS,
          'size-7 rounded-none focus-visible:ring-inset pointer-coarse:size-11',
        )}
        aria-label={`Next ${unit}`}
        aria-keyshortcuts={keyOf(KEYS.forward)}
        title={hint(`Next ${unit}`, KEYS.forward)}
        aria-disabled={canStepForward ? undefined : true}
        onClick={() => {
          if (canStepForward) onStep(1);
        }}
      >
        <ChevronRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
      </button>
      <button
        tabIndex={0}
        type="button"
        onClick={onToday}
        aria-keyshortcuts={keyOf(KEYS.today)}
        title={hint(todayLabel, KEYS.today)}
        className={cn(
          chromeText.xs,
          focusRing,
          'h-7 bg-panel2/50 px-2 font-medium text-[var(--eh-ink,var(--accent))] hover:bg-[var(--eh-soft,var(--panel2))] focus-visible:ring-inset pointer-coarse:h-11',
        )}
      >
        {todayLabel}
      </button>
    </div>
  );
}
