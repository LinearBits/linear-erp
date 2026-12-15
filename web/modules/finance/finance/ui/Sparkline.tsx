import { cn } from '@linearbits/sdk/ui';

/** A tiny line of values (oldest first) for a table cell; decoration, so hidden from screen readers. */
export function Sparkline({
  values,
  className,
}: {
  readonly values: readonly number[];
  readonly className?: string | undefined;
}) {
  if (values.length < 2)
    return <span aria-hidden="true" className={cn('inline-block h-5 w-20', className)} />;
  const max = Math.max(...values);
  const min = Math.min(...values);
  const span = max - min || 1;
  const step = 100 / (values.length - 1);
  const line = values
    .map(
      (v, i) =>
        `${i ? 'L' : 'M'}${(i * step).toFixed(2)},${(18 - ((v - min) / span) * 16).toFixed(2)}`,
    )
    .join('');
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 100 20"
      preserveAspectRatio="none"
      className={cn('inline-block h-5 w-20 text-[var(--eh,var(--accent))]', className)}
    >
      <path
        d={line}
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
