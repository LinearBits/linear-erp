import { useEffect, useState } from 'react';
import { cn } from '@linearbits/sdk/ui';

export function formatCounterValue(
  current: number,
  target: number,
  isPercentage: boolean,
  prefix = '',
): string {
  if (isPercentage) {
    const sign = prefix && current > 0 ? prefix : '';
    const targetStr = target.toFixed(1);
    const currentStr = current.toFixed(1).padStart(targetStr.length, '0');
    return `${sign}${currentStr}%`;
  }
  const targetDigits = Math.abs(Math.round(target)).toString().length;
  const rounded = Math.round(current);
  const raw = Math.abs(rounded).toString().padStart(targetDigits, '0');
  const grouped = raw.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return `${rounded < 0 ? '-' : prefix}${grouped}`;
}

export interface AnimatedCounterProps {
  readonly value: number;
  readonly durationMs?: number | undefined;
  readonly isPercentage?: boolean | undefined;
  readonly prefix?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * AnimatedCounter — reduced-motion-safe zero-padded tabular number counter
 * using `requestAnimationFrame` (zero `motion/react` dependency).
 *
 * Adapted from Supabase
 * `packages/ui/src/components/AnimatedCounter/AnimatedCounter.tsx` (Apache-2.0).
 */
export function AnimatedCounter({
  value,
  durationMs = 900,
  isPercentage = false,
  prefix = '',
  className,
}: AnimatedCounterProps) {
  const prefersReduced =
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  const [display, setDisplay] = useState<number>(prefersReduced || durationMs <= 0 ? value : 0);

  useEffect(() => {
    if (prefersReduced || durationMs <= 0 || typeof requestAnimationFrame === 'undefined') {
      setDisplay(value);
      return undefined;
    }
    const startVal = 0;
    let startTime: number | null = null;
    let rafId = 0;

    const step = (now: number) => {
      if (startTime === null) startTime = now;
      const t = Math.min(1, (now - startTime) / durationMs);
      const eased = 1 - (1 - t) ** 3;
      setDisplay(startVal + (value - startVal) * eased);
      if (t < 1) rafId = requestAnimationFrame(step);
    };

    rafId = requestAnimationFrame(step);
    return () => cancelAnimationFrame(rafId);
  }, [value, durationMs, prefersReduced]);

  return (
    <span className={cn('tabular-nums', className)}>
      {formatCounterValue(display, value, isPercentage, prefix)}
    </span>
  );
}
