import { chromeText, cn } from '@linearbits/sdk/ui';

export function formatCountdownDuration(totalSeconds: number): {
  hours: string;
  minutes: string;
  seconds: string;
} {
  const safe = Math.max(0, Math.floor(Number.isFinite(totalSeconds) ? totalSeconds : 0));
  const hours = Math.floor(safe / 3600);
  const minutes = Math.floor((safe % 3600) / 60);
  const seconds = safe % 60;
  return {
    hours: String(hours).padStart(2, '0'),
    minutes: String(minutes).padStart(2, '0'),
    seconds: String(seconds).padStart(2, '0'),
  };
}

export interface CountdownTimerSpanProps {
  readonly seconds: number;
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * CountdownTimerSpan — inline tabular monospace `HHhr MMm SS` countdown badge.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/CountdownTimer/CountdownTimerSpan.tsx`
 * (Apache-2.0).
 */
export function CountdownTimerSpan({
  seconds,
  label = 'Time remaining:',
  className,
}: CountdownTimerSpanProps) {
  const parts = formatCountdownDuration(seconds);
  return (
    <span className={cn('inline-flex items-baseline gap-1.5', className)}>
      {label && <span className={cn(chromeText.sm, 'text-ink3')}>{label}</span>}
      <time
        className={cn(chromeText.sm, 'font-mono font-medium text-ink tabular-nums')}
        aria-label={`${parts.hours} hours, ${parts.minutes} minutes, ${parts.seconds} seconds`}
      >
        {parts.hours}
        <span className="text-ink3">hr </span>
        {parts.minutes}
        <span className="text-ink3">m </span>
        {parts.seconds}
        <span className="text-ink3">s</span>
      </time>
    </span>
  );
}
