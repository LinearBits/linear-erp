import { chromeText, cn } from '@linearbits/sdk/ui';

export interface CountdownStepProps {
  readonly value: string | number;
  readonly unit: string;
  readonly showCard?: boolean | undefined;
  readonly size?: 'small' | 'large' | undefined;
}

export function CountdownStep({
  value,
  unit,
  showCard = true,
  size = 'small',
}: CountdownStepProps) {
  const text = String(value).padStart(2, '0');
  const isLarge = size === 'large';

  return (
    <div
      className={cn(
        'uppercase tabular-nums font-mono',
        showCard
          ? 'rounded-[var(--radius)] border border-border-default bg-surface-100 px-2 py-1 text-ink'
          : 'px-0.5 text-ink',
        isLarge ? 'text-lg leading-tight' : chromeText.xs,
      )}
    >
      <span>{text}</span>
      <span className="ms-0.5 text-ink3">{unit}</span>
    </div>
  );
}

export interface CountdownWidgetProps {
  readonly days?: string | number | undefined;
  readonly hours?: string | number | undefined;
  readonly minutes?: string | number | undefined;
  readonly seconds?: string | number | undefined;
  readonly showCard?: boolean | undefined;
  readonly size?: 'small' | 'large' | undefined;
  readonly className?: string | undefined;
}

/**
 * CountdownWidget — segmented `d : h : m : s` countdown clock for SLA timers,
 * flash promotions, billing cutoffs, and maintenance windows.
 *
 * Adapted from Supabase `packages/ui-patterns/src/CountdownWidget/index.tsx`
 * & `CountdownStep.tsx` (Apache-2.0).
 */
export function CountdownWidget({
  days,
  hours,
  minutes,
  seconds,
  showCard = true,
  size = 'small',
  className,
}: CountdownWidgetProps) {
  const isLarge = size === 'large';
  const showDays = days !== undefined && Number(days) !== 0;
  const showHours = hours !== undefined && Number(hours) !== 0;
  const showMinutes = minutes !== undefined && Number(minutes) !== 0;
  const showSeconds = seconds !== undefined;

  const segments: { key: string; value: string | number; unit: string }[] = [];
  if (showDays) segments.push({ key: 'd', value: days, unit: 'd' });
  if (showHours) segments.push({ key: 'h', value: hours, unit: 'h' });
  if (showMinutes) segments.push({ key: 'm', value: minutes, unit: 'm' });
  if (showSeconds) segments.push({ key: 's', value: seconds, unit: 's' });

  return (
    <div
      role="timer"
      className={cn('inline-flex items-center gap-1 text-ink3', className)}
    >
      {segments.map((seg, idx) => (
        <span key={seg.key} className="inline-flex items-center gap-1">
          {idx > 0 && (
            <span aria-hidden="true" className={cn('text-ink3', isLarge ? 'text-lg' : 'text-xs')}>
              :
            </span>
          )}
          <CountdownStep value={seg.value} unit={seg.unit} showCard={showCard} size={size} />
        </span>
      ))}
    </div>
  );
}
