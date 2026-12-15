import { cn } from '@linearbits/sdk/ui';

export type StatusDotTone = 'good' | 'warn' | 'bad' | 'info' | 'neutral';

const TONE_DOT: Readonly<Record<StatusDotTone, string>> = {
  good: 'bg-good text-good',
  warn: 'bg-warn text-warn',
  bad: 'bg-bad text-bad',
  info: 'bg-[var(--eh)] text-[var(--eh)]',
  neutral: 'bg-ink3 text-ink3',
};

/**
 * Semantic status dot with optional reduced-motion-safe live pulse ring
 * (ported from archived linear-erp `StatusDot`).
 */
export function StatusDot({
  tone = 'neutral',
  size = 'md',
  pulse = false,
  label,
  className,
}: {
  readonly tone?: StatusDotTone | undefined;
  readonly size?: 'sm' | 'md' | undefined;
  readonly pulse?: boolean | undefined;
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <span
      role={label ? 'img' : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      className={cn(
        'relative inline-block shrink-0 rounded-full',
        size === 'sm' ? 'size-1.5' : 'size-2',
        TONE_DOT[tone],
        pulse && 'erp-pulse-ring',
        className,
      )}
    />
  );
}
