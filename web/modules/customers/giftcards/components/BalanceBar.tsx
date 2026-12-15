import { cn } from '@linearbits/sdk/ui';
import { balanceMeter, balanceShare } from '../lib/giftCards';

/** What is left of a card's first value, as a hued bar (phrasing content, so it fits in a button). */
export function BalanceBar({
  balance,
  initial,
  className,
}: {
  readonly balance: number;
  readonly initial: number;
  readonly className?: string | undefined;
}) {
  const meter = balanceMeter(balance, initial);
  return (
    <span
      className={cn('block h-1.5 overflow-hidden rounded-full bg-panel2', className)}
      role="meter"
      aria-label="Balance left of the first value"
      aria-valuemin={0}
      aria-valuemax={meter.max}
      aria-valuenow={meter.now}
    >
      <span
        className="block h-full rounded-full bg-[linear-gradient(90deg,var(--eh),var(--eh-2))] rtl:-scale-x-100"
        style={{ width: `${balanceShare(balance, initial) * 100}%` }}
      />
    </span>
  );
}
