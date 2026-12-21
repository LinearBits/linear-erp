import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { CalendarIcon, CheckIcon, ChevronDownIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface DateRangeSelection {
  readonly key: string;
  readonly startIso: string;
  readonly endIso: string;
  readonly interval: string;
}

export interface DateRangeOption {
  readonly key: string;
  readonly label: string;
  readonly interval?: string | undefined;
}

export function resolveDateRangePreset(key: string, now = new Date()): DateRangeSelection {
  const end = new Date(now);
  const start = new Date(now);
  let interval = '1d';

  switch (key) {
    case '10m':
      start.setMinutes(start.getMinutes() - 10);
      interval = '1m';
      break;
    case '1h':
      start.setHours(start.getHours() - 1);
      interval = '1m';
      break;
    case '3h':
      start.setHours(start.getHours() - 3);
      interval = '5m';
      break;
    case '1d':
      start.setDate(start.getDate() - 1);
      interval = '1h';
      break;
    case '7d':
      start.setDate(start.getDate() - 7);
      interval = '1d';
      break;
    case '30d':
      start.setDate(start.getDate() - 30);
      interval = '1d';
      break;
    case '60d':
      start.setDate(start.getDate() - 60);
      interval = '3d';
      break;
    case 'startMonth':
      start.setDate(1);
      start.setHours(0, 0, 0, 0);
      end.setMonth(end.getMonth() + 1, 1);
      end.setHours(0, 0, 0, 0);
      interval = '1d';
      break;
    default:
      start.setDate(start.getDate() - 7);
      interval = '1d';
      break;
  }

  return { key, startIso: start.toISOString(), endIso: end.toISOString(), interval };
}

export const DEFAULT_DATE_RANGE_OPTIONS: readonly DateRangeOption[] = [
  { key: '1h', label: 'Last hour', interval: '1m' },
  { key: '1d', label: 'Last 24 hours', interval: '1h' },
  { key: '7d', label: 'Last 7 days', interval: '1d' },
  { key: '30d', label: 'Last 30 days', interval: '1d' },
  { key: '60d', label: 'Last 60 days', interval: '3d' },
  { key: 'startMonth', label: 'This month', interval: '1d' },
];

export interface DateRangePickerProps {
  readonly value: string;
  readonly options?: readonly DateRangeOption[] | undefined;
  readonly onChange: (range: DateRangeSelection) => void;
  readonly disabled?: boolean | undefined;
  readonly footer?: ReactNode | undefined;
  readonly className?: string | undefined;
}

/**
 * DateRangePicker — preset period selector computing ISO start/end ranges and
 * suggested chart bucket intervals for reports, payroll, and analytics views.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/DateRangePicker.tsx`
 * (Apache-2.0).
 */
export function DateRangePicker({
  value,
  options = DEFAULT_DATE_RANGE_OPTIONS,
  onChange,
  disabled = false,
  footer,
  className,
}: DateRangePickerProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const activeLabel = options.find((opt) => opt.key === value)?.label ?? value;

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        tabIndex={0}
        ref={triggerRef}
        type="button"
        disabled={disabled}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          focusRing,
          chromeText.xs,
          'inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-border-default bg-surface-100 px-2.5 font-medium text-ink transition-colors hover:border-border-control-hover disabled:cursor-not-allowed disabled:opacity-50',
        )}
      >
        <CalendarIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
        <span>{activeLabel}</span>
        <ChevronDownIcon
          aria-hidden="true"
          className={cn('size-3.5 shrink-0 text-ink3 transition-transform', open && 'rotate-180')}
        />
      </button>

      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label="Date range presets"
          className="absolute start-0 z-50 mt-1.5 min-w-44 overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay py-1 shadow-theme-lg"
        >
          {options.map((option) => {
            const active = option.key === value;
            return (
              <button
                tabIndex={0}
                key={option.key}
                type="button"
                role="menuitemradio"
                aria-checked={active}
                onClick={() => {
                  const range = resolveDateRangePreset(option.key);
                  onChange(option.interval ? { ...range, interval: option.interval } : range);
                  setOpen(false);
                  triggerRef.current?.focus();
                }}
                className={cn(
                  focusRing,
                  chromeText.xs,
                  'flex w-full items-center justify-between gap-2 px-3 py-1.5 text-start text-ink2 transition-colors hover:bg-surface-100 hover:text-ink',
                  active && 'bg-surface-100 font-medium text-ink',
                )}
              >
                <span>{option.label}</span>
                {active && <CheckIcon aria-hidden="true" className="size-3.5 text-accent" />}
              </button>
            );
          })}
          {footer && (
            <div className="mt-1 border-t border-border-default px-2.5 pt-2 pb-1">{footer}</div>
          )}
        </div>
      )}
    </div>
  );
}
