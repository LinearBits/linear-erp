import { useMemo, useState } from 'react';
import { Btn, chromeText, cn, focusRing, Select } from '@linearbits/sdk/ui';

export interface TimelineBucket {
  readonly timestamp: number;
  readonly success: number;
  readonly warning?: number | undefined;
  readonly error?: number | undefined;
}

export interface TimelineChartProps {
  readonly data: readonly TimelineBucket[];
  readonly height?: number | undefined;
  readonly ariaLabel?: string | undefined;
  readonly onSelectRange?: ((startMs: number, endMs: number) => void) | undefined;
  readonly className?: string | undefined;
}

const FMT_TIME = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' });
const FMT_DAY = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' });
const FMT_FULL = new Intl.DateTimeFormat(undefined, {
  month: 'short',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
});

function TimelineRangePicker({
  data,
  onSelectRange,
}: {
  data: readonly TimelineBucket[];
  onSelectRange: (start: number, end: number) => void;
}) {
  const [startChoice, setStartChoice] = useState<number | null>(null);
  const [endChoice, setEndChoice] = useState<number | null>(null);
  const nearestTime = (choice: number | null, fallback: number) => {
    if (choice === null) return fallback;
    return data.reduce(
      (nearest, { timestamp }) =>
        Math.abs(timestamp - choice) < Math.abs(nearest - choice) ? timestamp : nearest,
      fallback,
    );
  };
  const start = nearestTime(startChoice, data[0]!.timestamp);
  const end = nearestTime(endChoice, data[data.length - 1]!.timestamp);
  const options = data.map(({ timestamp }, index) => ({
    value: String(timestamp),
    label: `${index + 1} · ${FMT_FULL.format(new Date(timestamp))}`,
  }));
  return (
    <details className="mt-2 text-xs text-ink2">
      <summary className={cn(focusRing, 'w-fit cursor-pointer rounded')}>
        Choose timeline range
      </summary>
      <form
        className="mt-2 flex flex-wrap items-end gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          onSelectRange(Math.min(start, end), Math.max(start, end));
        }}
      >
        <Select
          name="start"
          label="First interval"
          options={options}
          value={String(start)}
          onChange={(event) => setStartChoice(Number(event.target.value))}
        />
        <Select
          name="end"
          label="Last interval"
          options={options}
          value={String(end)}
          onChange={(event) => setEndChoice(Number(event.target.value))}
        />
        <Btn type="submit" variant="quiet" size="sm">
          Apply range
        </Btn>
      </form>
    </details>
  );
}

export function resolveTimelinePeriod(spanMs: number): '10m' | '1d' | '1w' | '1mo' {
  if (spanMs <= 10 * 60_000) return '10m';
  if (spanMs <= 24 * 60 * 60_000) return '1d';
  if (spanMs <= 7 * 24 * 60 * 60_000) return '1w';
  return '1mo';
}

function formatTick(ms: number, period: '10m' | '1d' | '1w' | '1mo'): string {
  const date = new Date(ms);
  return period === '1d' || period === '10m' ? FMT_TIME.format(date) : FMT_DAY.format(date);
}

/**
 * TimelineChart — stacked success/warning/error time-bucket bar chart with
 * pointer drag range selection to zoom or filter audit/order/log tables.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/DataTable/TimelineChart.tsx` (Apache-2.0).
 */
export function TimelineChart({
  data,
  height = 68,
  ariaLabel = 'Timeline activity chart',
  onSelectRange,
  className,
}: TimelineChartProps) {
  const [dragStart, setDragStart] = useState<number | null>(null);
  const [dragEnd, setDragEnd] = useState<number | null>(null);

  const meta = useMemo(() => {
    if (data.length === 0) return { max: 1, period: '1d' as const, start: 0, end: 0 };
    let max = 1;
    let minTs = data[0]!.timestamp;
    let maxTs = minTs;
    for (const row of data) {
      const total = row.success + (row.warning ?? 0) + (row.error ?? 0);
      if (total > max) max = total;
      if (row.timestamp < minTs) minTs = row.timestamp;
      if (row.timestamp > maxTs) maxTs = row.timestamp;
    }
    return { max, period: resolveTimelinePeriod(maxTs - minTs), start: minTs, end: maxTs };
  }, [data]);

  const selLow = dragStart !== null && dragEnd !== null ? Math.min(dragStart, dragEnd) : null;
  const selHigh = dragStart !== null && dragEnd !== null ? Math.max(dragStart, dragEnd) : null;

  const commitSelection = () => {
    if (selLow !== null && selHigh !== null && onSelectRange) {
      const startRow = data[selLow];
      const endRow = data[selHigh];
      if (startRow && endRow) {
        const left = Math.min(startRow.timestamp, endRow.timestamp);
        const right = Math.max(startRow.timestamp, endRow.timestamp);
        onSelectRange(left, right);
      }
    }
    setDragStart(null);
    setDragEnd(null);
  };

  if (data.length === 0) {
    return (
      <div
        role="img"
        aria-label={ariaLabel}
        className={cn(
          chromeText.xs,
          'flex items-center justify-center rounded-[var(--radius)] border border-dashed border-border-default bg-surface-75 text-ink3',
          className,
        )}
        style={{ height }}
      >
        No timeline data
      </div>
    );
  }

  return (
    <div
      className={cn('select-none', className)}
      onPointerUp={commitSelection}
      onPointerLeave={() => {
        if (dragStart !== null) commitSelection();
      }}
    >
      <div
        role="list"
        aria-label={ariaLabel}
        className={cn(
          'flex items-end gap-0.5 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2 pt-2',
          onSelectRange && 'cursor-crosshair',
        )}
        style={{ height }}
      >
        {data.map((bucket, idx) => {
          const warn = bucket.warning ?? 0;
          const err = bucket.error ?? 0;
          const total = bucket.success + warn + err;
          const okPct = (bucket.success / meta.max) * 100;
          const warnPct = (warn / meta.max) * 100;
          const errPct = (err / meta.max) * 100;
          const inSelection =
            selLow !== null && selHigh !== null && idx >= selLow && idx <= selHigh;
          const tip = `${FMT_FULL.format(new Date(bucket.timestamp))}: ${bucket.success} ok, ${warn} warn, ${err} err`;
          return (
            <div
              key={`${bucket.timestamp}-${idx}`}
              role="listitem"
              aria-label={tip}
              title={tip}
              data-selected={inSelection ? '' : undefined}
              onPointerDown={
                onSelectRange
                  ? () => {
                      setDragStart(idx);
                      setDragEnd(idx);
                    }
                  : undefined
              }
              onPointerEnter={
                onSelectRange
                  ? () => {
                      if (dragStart !== null) setDragEnd(idx);
                    }
                  : undefined
              }
              className={cn(
                'flex h-full min-w-[2px] flex-1 flex-col justify-end rounded-t-xs transition-colors',
                inSelection && 'bg-accent/15',
              )}
            >
              {total > 0 ? (
                <div className="flex h-full flex-col justify-end gap-px">
                  {err > 0 && (
                    <span
                      className="w-full rounded-t-xs bg-bad"
                      style={{ height: `${Math.max(4, errPct)}%` }}
                    />
                  )}
                  {warn > 0 && (
                    <span
                      className="w-full bg-warn"
                      style={{ height: `${Math.max(4, warnPct)}%` }}
                    />
                  )}
                  {bucket.success > 0 && (
                    <span
                      className="w-full bg-good/80"
                      style={{ height: `${Math.max(4, okPct)}%` }}
                    />
                  )}
                </div>
              ) : (
                <span className="h-px w-full bg-border-default" />
              )}
            </div>
          );
        })}
      </div>
      <div
        aria-hidden="true"
        className={cn(chromeText.tight, 'mt-1 flex justify-between text-ink3 tabular-nums')}
      >
        <span>{formatTick(meta.start, meta.period)}</span>
        <span>{formatTick(meta.end, meta.period)}</span>
      </div>
      {onSelectRange && <TimelineRangePicker data={data} onSelectRange={onSelectRange} />}
    </div>
  );
}
