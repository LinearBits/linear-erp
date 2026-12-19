import { cn } from '@linearbits/sdk/ui';

export interface CountdownTimerRadialProps {
  /** Remaining percentage from 0 (expired) to 100 (full). */
  readonly progress: number;
  readonly size?: number | undefined;
  readonly strokeClassName?: string | undefined;
  readonly ariaLabel?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * CountdownTimerRadial — pure SVG radial countdown ring for quote expiries,
 * checkout holds, reservation locks, and verification windows (no Recharts dep).
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/CountdownTimer/CountdownTimerRadial.tsx`
 * (Apache-2.0).
 */
export function CountdownTimerRadial({
  progress,
  size = 44,
  strokeClassName = 'text-warn',
  ariaLabel = 'Time remaining',
  className,
}: CountdownTimerRadialProps) {
  const clamped = Number.isFinite(progress) ? Math.max(0, Math.min(100, progress)) : 0;
  const radius = 17;
  const circumference = 2 * Math.PI * radius;
  const dashOffset = circumference * (1 - clamped / 100);
  const angleRad = ((clamped / 100) * 360 - 90) * (Math.PI / 180);
  const handX = 24 + Math.cos(angleRad) * 10;
  const handY = 24 + Math.sin(angleRad) * 10;

  return (
    <svg
      role="progressbar"
      aria-label={ariaLabel}
      aria-valuenow={Math.round(clamped)}
      aria-valuemin={0}
      aria-valuemax={100}
      width={size}
      height={size}
      viewBox="0 0 48 48"
      className={cn('shrink-0', strokeClassName, className)}
    >
      <circle
        cx={24}
        cy={24}
        r={radius}
        fill="none"
        stroke="currentColor"
        strokeOpacity={0.2}
        strokeWidth={5}
      />
      <circle
        cx={24}
        cy={24}
        r={radius}
        fill="none"
        stroke="currentColor"
        strokeWidth={5}
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={dashOffset}
        transform="rotate(-90 24 24)"
        className="transition-[stroke-dashoffset] duration-300 ease-linear motion-reduce:transition-none"
      />
      <line
        x1={24}
        y1={24}
        x2={handX}
        y2={handY}
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
      />
      <circle cx={24} cy={24} r={2} fill="currentColor" />
    </svg>
  );
}
