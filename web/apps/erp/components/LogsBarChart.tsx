import { chromeText, cn } from '@linearbits/sdk/ui';

export interface LogVolumeBucket {
  readonly label: string;
  readonly count: number;
  readonly errorCount?: number | undefined;
}

const BUCKET_TIME = new Intl.DateTimeFormat(undefined, {
  month: 'short',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
});

/** Groups timestamped log entries into evenly spaced buckets for `LogsBarChart`. */
export function bucketLogVolume<T>(
  items: readonly T[],
  getTime: (item: T) => string | number | Date | null | undefined,
  isError: (item: T) => boolean,
  bucketCount = 16,
): readonly LogVolumeBucket[] {
  const stamped: { readonly ms: number; readonly error: boolean }[] = [];
  for (const item of items) {
    const raw = getTime(item);
    if (raw == null || raw === '') continue;
    const ms = raw instanceof Date ? raw.getTime() : new Date(raw).getTime();
    if (Number.isFinite(ms)) stamped.push({ ms, error: isError(item) });
  }
  if (stamped.length === 0) return [];
  let min = stamped[0]!.ms;
  let max = min;
  for (const s of stamped) {
    if (s.ms < min) min = s.ms;
    if (s.ms > max) max = s.ms;
  }
  const n = Math.max(2, Math.min(bucketCount, Math.max(stamped.length, 4)));
  const span = Math.max(max - min, 60_000);
  const step = span / n;
  const counts = Array.from({ length: n }, () => ({ count: 0, errorCount: 0 }));
  for (const s of stamped) {
    const idx = Math.min(n - 1, Math.floor(((s.ms - min) / span) * n));
    const slot = counts[idx]!;
    slot.count += 1;
    if (s.error) slot.errorCount += 1;
  }
  return counts.map((slot, i) => ({
    label: BUCKET_TIME.format(new Date(min + i * step)),
    count: slot.count,
    errorCount: slot.errorCount,
  }));
}

/**
 * Compact log-volume mini bar chart with Y-axis max label, X-axis range labels,
 * error highlighting, and hover tooltips (ported from Supabase `LogsBarChart`, O01-O05).
 */
export function LogsBarChart({
  data,
  title = 'Activity volume',
  maxHeight = 48,
  className,
}: {
  readonly data: readonly LogVolumeBucket[];
  readonly title?: string | undefined;
  readonly maxHeight?: number | undefined;
  readonly className?: string | undefined;
}) {
  const allZero = data.length === 0 || data.every((d) => d.count === 0);

  if (allZero) {
    return (
      <div
        data-testid="logs-bar-chart"
        className={cn(
          chromeText.xs,
          'flex items-center justify-center rounded-[var(--radius)] border border-edge/70 bg-panel2/40 text-ink3',
          className,
        )}
        style={{ height: maxHeight }}
      >
        No log activity
      </div>
    );
  }

  const max = Math.max(...data.map((d) => d.count), 1);

  return (
    <figure
      data-testid="logs-bar-chart"
      aria-label={title}
      className={cn(
        'm-0 rounded-[var(--radius)] border border-edge/70 bg-panel2/40 px-3 py-2',
        className,
      )}
    >
      <div className="mb-1 flex items-center justify-between gap-2 text-[11px] text-ink3">
        <span className="font-medium text-ink2">{title}</span>
        <span className="font-mono tabular-nums">max {max.toLocaleString()}</span>
      </div>
      <div
        role="list"
        aria-label={`${title} buckets`}
        className="flex items-end gap-0.5"
        style={{ height: maxHeight }}
      >
        {data.map((bucket, idx) => {
          const pct = bucket.count > 0 ? Math.max(10, (bucket.count / max) * 100) : 0;
          const errors = bucket.errorCount ?? 0;
          const tip =
            errors > 0
              ? `${bucket.label}: ${bucket.count} (${errors} failed)`
              : `${bucket.label}: ${bucket.count}`;
          return (
            <div
              key={`${bucket.label}-${idx}`}
              role="listitem"
              title={tip}
              aria-label={tip}
              className="flex h-full flex-1 items-end"
            >
              <div
                className={cn(
                  'w-full min-w-[3px] rounded-t-xs transition-opacity hover:opacity-100',
                  bucket.count === 0
                    ? 'h-[2px] bg-edge/60'
                    : errors > 0
                      ? 'bg-bad/80 opacity-85'
                      : 'bg-[var(--eh)] opacity-75',
                )}
                style={bucket.count > 0 ? { height: `${pct}%` } : undefined}
              />
            </div>
          );
        })}
      </div>
      {data.length >= 2 && (
        <div
          className="mt-1 flex justify-between gap-2 text-[10px] text-ink3 tabular-nums"
          aria-hidden="true"
        >
          <span className="truncate">{data[0]?.label}</span>
          <span className="truncate text-end">{data[data.length - 1]?.label}</span>
        </div>
      )}
    </figure>
  );
}
