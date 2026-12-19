import { CheckIcon } from 'lucide-react';
import { cn } from '@linearbits/sdk/ui';

export interface SuccessCheckProps {
  readonly size?: 'sm' | 'md' | undefined;
  readonly ariaLabel?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * SuccessCheck — crisp circular emerald checkmark badge for completed wizard
 * steps, reconciled entries, and verified webhooks.
 *
 * Adapted from Supabase `packages/ui/src/components/SuccessCheck.tsx`
 * (Apache-2.0).
 */
export function SuccessCheck({ size = 'md', ariaLabel, className }: SuccessCheckProps) {
  return (
    <span
      role={ariaLabel ? 'img' : undefined}
      aria-label={ariaLabel}
      aria-hidden={ariaLabel ? undefined : true}
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-full border border-good bg-good text-[var(--good-contrast)]',
        size === 'sm' ? 'size-4' : 'size-5',
        className,
      )}
    >
      <CheckIcon className={size === 'sm' ? 'size-2.5' : 'size-3'} strokeWidth={3} />
    </span>
  );
}
