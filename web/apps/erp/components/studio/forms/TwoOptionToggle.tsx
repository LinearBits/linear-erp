import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface TwoOptionToggleOption {
  readonly value: string;
  readonly label?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly disabledReason?: string | undefined;
}

export interface TwoOptionToggleProps {
  readonly options: readonly [string | TwoOptionToggleOption, string | TwoOptionToggleOption];
  readonly activeOption: string;
  readonly onChange: (value: string) => void;
  readonly optionWidth?: number | undefined;
  readonly ariaLabel?: string | undefined;
  readonly className?: string | undefined;
}

function normalizeOption(opt: string | TwoOptionToggleOption): TwoOptionToggleOption {
  return typeof opt === 'string' ? { value: opt, label: opt } : opt;
}

/**
 * TwoOptionToggle — sliding-thumb binary pill toggle for mode switches
 * (e.g., Net/Gross, Monthly/Annual, List/Grid, Inclusive/Exclusive tax).
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/TwoOptionToggle.tsx`
 * (Apache-2.0).
 */
export function TwoOptionToggle({
  options,
  activeOption,
  onChange,
  optionWidth = 68,
  ariaLabel = 'Toggle option',
  className,
}: TwoOptionToggleProps) {
  const first = normalizeOption(options[0]);
  const second = normalizeOption(options[1]);
  const pair = [first, second] as const;
  const activeIdx = activeOption === second.value ? 1 : 0;

  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className={cn(
        'relative inline-grid h-7 grid-cols-2 rounded-[var(--radius)] border border-border-control bg-surface-75 p-0.5',
        className,
      )}
      style={{ width: optionWidth * 2 + 4 }}
    >
      <span
        aria-hidden="true"
        className={cn(
          'pointer-events-none col-start-1 row-start-1 rounded-[calc(var(--radius)-2px)] border border-border-control bg-surface-200 shadow-theme-xs transition-transform duration-150 ease-out motion-reduce:transition-none',
          activeIdx === 1 ? 'translate-x-full rtl:-translate-x-full' : 'translate-x-0',
        )}
      />
      {pair.map((opt, idx) => {
        const active = activeIdx === idx;
        return (
          <button
            tabIndex={0}
            key={opt.value}
            type="button"
            aria-pressed={active}
            aria-disabled={opt.disabled || undefined}
            title={opt.disabled ? opt.disabledReason : undefined}
            onClick={() => {
              if (!opt.disabled) onChange(opt.value);
            }}
            className={cn(
              focusRing,
              chromeText.xs,
              'relative z-10 row-start-1 inline-flex h-full items-center justify-center rounded-[calc(var(--radius)-2px)] font-medium transition-colors',
              idx === 0 ? 'col-start-1' : 'col-start-2',
              active ? 'text-ink' : 'text-ink3 hover:text-ink2',
              opt.disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer',
            )}
          >
            <span className="truncate px-1.5">{opt.label ?? opt.value}</span>
          </button>
        );
      })}
    </div>
  );
}
