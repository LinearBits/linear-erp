import type { ReactNode } from 'react';
import { Check, X } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from './CopyButton';

/**
 * Compact circular check / cross indicator for boolean detail values
 * (ported from archived linear-erp Supabase Studio `DetailRow` `BooleanDot`).
 */
export function BooleanDot({
  value,
  label,
}: {
  readonly value: boolean;
  readonly label?: string | undefined;
}) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span
        aria-hidden="true"
        className={cn(
          'inline-flex size-4 shrink-0 items-center justify-center rounded-full',
          value ? 'bg-good text-good-foreground' : 'border border-edge bg-panel2 text-ink3',
        )}
      >
        {value ? (
          <Check className="size-2.5" strokeWidth={3.5} />
        ) : (
          <X className="size-2.5" strokeWidth={3} />
        )}
      </span>
      <span className={cn(chromeText.xs, value ? 'font-medium text-ink' : 'text-ink3')}>
        {label ?? (value ? 'Yes' : 'No')}
      </span>
    </span>
  );
}

/**
 * Supabase-Studio-style key/value detail row with hover/focus-revealed copy
 * action on scalar values and crisp hairline separation.
 */
export function DetailRow({
  property,
  copyValue,
  children,
  className,
}: {
  readonly property: ReactNode;
  /** Optional plain-text value copied when clicking the hover copy button. */
  readonly copyValue?: string | undefined;
  readonly children: ReactNode;
  readonly className?: string | undefined;
}) {
  const canCopy = Boolean(copyValue && copyValue.trim().length > 0);
  const propLabel = typeof property === 'string' ? property.toLowerCase() : 'value';
  return (
    <div
      className={cn(
        'erp-copyable group grid grid-cols-[minmax(6.5rem,auto)_minmax(0,1fr)] items-baseline gap-x-3 border-b border-edge/50 py-1 last:border-b-0',
        className,
      )}
    >
      <dt className="text-xs text-ink3">{property}</dt>
      <dd className="m-0 flex min-w-0 items-baseline justify-between gap-1.5 break-words text-ink">
        <span className="min-w-0 flex-1">{children}</span>
        {canCopy && copyValue && (
          <CopyButton
            value={copyValue}
            label={`Copy ${propLabel}`}
            revealOnHover
          />
        )}
      </dd>
    </div>
  );
}

/**
 * Compact monospace record ID chip with click-to-copy feedback for detail headers.
 */
export function CopyableIdPill({
  id,
  label = 'ID',
  className,
}: {
  readonly id: string;
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  const short = id.length > 14 ? `${id.slice(0, 8)}…${id.slice(-4)}` : id;
  return (
    <span
      className={cn(
        chromeText.xs,
        'inline-flex max-w-full items-center gap-1 rounded-md border border-edge/80 bg-panel2/70 ps-2 pe-0.5 py-0.5 font-mono text-ink2',
        className,
      )}
      title={`${label}: ${id}`}
    >
      <span className="text-[10px] font-sans font-semibold tracking-wide text-ink3 uppercase">
        {label}
      </span>
      <span className="truncate">{short}</span>
      <CopyButton value={id} label={`Copy ${label}`} className="min-h-5 min-w-5 p-0.5" />
    </span>
  );
}
