import { cn } from '@linearbits/sdk/ui';
import type { ErpTone } from '@erp/kit/entity';

/**
 * The status stripe's colour on the inline-start side (left, right in RTL),
 * for calendar and floor cards; pair it with `border-s-[3px]`. Important, so
 * a later border colour on the same element (`border-edge`, a hover border)
 * never replaces it, in tailwind-merge or in the cascade.
 */
export const TONE_RULE: Readonly<Record<ErpTone, string>> = {
  neutral: '!border-s-ink3',
  accent: '!border-s-accent',
  good: '!border-s-good',
  warn: '!border-s-warn',
  bad: '!border-s-bad',
};

/** A small status dot; decorative, the status is always also written out. */
export function ToneDot({
  tone,
  className,
}: {
  readonly tone: ErpTone;
  readonly className?: string | undefined;
}) {
  return (
    <span
      aria-hidden="true"
      data-tone={tone}
      className={cn('erp-dot inline-block size-2 shrink-0 rounded-full', className)}
    />
  );
}
