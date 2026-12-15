import { useMemo } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from './CopyButton';

const ABS_LOCAL = new Intl.DateTimeFormat(undefined, {
  dateStyle: 'medium',
  timeStyle: 'medium',
});

const RELATIVE_UNITS: readonly (readonly [Intl.RelativeTimeFormatUnit, number])[] = [
  ['year', 31_536_000],
  ['month', 2_592_000],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
  ['second', 1],
];

export function parseTimestampDate(value: unknown): Date | null {
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value;
  if (typeof value === 'number' && Number.isFinite(value)) {
    const d = new Date(value);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  const d = new Date(trimmed);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function formatRelativeTimestamp(date: Date, nowMs = Date.now()): string {
  const deltaSec = Math.round((date.getTime() - nowMs) / 1000);
  if (Math.abs(deltaSec) < 5) return 'just now';
  try {
    const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
    for (const [unit, secs] of RELATIVE_UNITS) {
      if (Math.abs(deltaSec) >= secs || unit === 'second') {
        return rtf.format(Math.round(deltaSec / secs), unit);
      }
    }
  } catch {
    // Fallback below if Intl.RelativeTimeFormat is unavailable.
  }
  return ABS_LOCAL.format(date);
}

/**
 * TimestampInfo — displays relative or absolute time inline with a rich native
 * tooltip exposing Local, Relative, and UTC ISO timestamps (ported from
 * archived linear-erp Supabase Studio `TimestampInfo`).
 */
export function TimestampInfo({
  value,
  displayAs = 'relative',
  copyable = false,
  className,
}: {
  readonly value: unknown;
  readonly displayAs?: 'relative' | 'absolute' | undefined;
  readonly copyable?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const parsed = useMemo(() => {
    const date = parseTimestampDate(value);
    if (!date) return null;
    const local = ABS_LOCAL.format(date);
    const relative = formatRelativeTimestamp(date);
    const iso = date.toISOString();
    return { date, local, relative, iso };
  }, [value]);

  if (!parsed) {
    return <span className={cn(chromeText.xs, 'text-ink3', className)}>—</span>;
  }

  const label = displayAs === 'absolute' ? parsed.local : parsed.relative;
  const tooltip = `Local: ${parsed.local}\nRelative: ${parsed.relative}\nUTC: ${parsed.iso}`;

  return (
    <span className={cn('erp-copyable group inline-flex items-center gap-1', className)}>
      <time
        dateTime={parsed.iso}
        title={tooltip}
        className="cursor-default border-b border-transparent tabular-nums transition-colors hover:border-dashed hover:border-ink3"
      >
        {label}
      </time>
      {copyable && <CopyButton value={parsed.iso} label="Copy ISO timestamp" revealOnHover />}
    </span>
  );
}
