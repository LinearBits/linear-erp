import { XIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { tenderLines, type TenderEntry, type TenderSummary } from '../lib/tender';
import { METHOD_ICON } from './PaymentParts';

/** What is paid so far, and what is left or due back. */
export function PaymentFigures({
  shown,
  money,
}: {
  readonly shown: TenderSummary;
  readonly money: (n: number) => string;
}) {
  return (
    <dl className="m-0 grid grid-cols-2 gap-2">
      {[
        ['Paid', money(shown.paid), 'pos-money--change'],
        shown.change > 0
          ? ['Change due', money(shown.change), 'pos-money--change']
          : [
              'Left to pay',
              money(shown.outstanding),
              shown.outstanding > 0 ? 'pos-money--due' : 'pos-money--change',
            ],
      ].map(([label, value, tone]) => (
        <div
          key={label}
          className="pos-elev-1 min-w-0 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5"
        >
          <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
          <dd
            className={cn(
              'm-0 mt-0.5 text-lg leading-tight font-bold tracking-tight tabular-nums break-words',
              tone,
            )}
          >
            {value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** The payments added to the sale, each with a way to take it off. */
export function PaymentList({
  entries,
  busy,
  money,
  fixed = '',
  onRemove,
}: {
  readonly entries: readonly TenderEntry[];
  /** The payment that cannot be taken off: the guest made it already. */
  readonly fixed?: string | undefined;
  readonly busy: boolean;
  readonly money: (n: number) => string;
  readonly onRemove: (id: string) => void;
}) {
  if (entries.length === 0) return null;
  const labels = tenderLines(entries);
  return (
    <ul
      aria-label="Payments"
      className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge"
    >
      {entries.map((entry, i) => {
        const label = labels[i]?.label ?? '';
        return (
          <li key={entry.id} className="flex items-center gap-2 px-2.5 py-1.5">
            <span aria-hidden="true" className="text-[var(--eh-ink)]">
              {METHOD_ICON[entry.method]}
            </span>
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>{label}</span>
            <span className={cn(chromeText.sm, 'erp-num text-ink')}>{money(entry.amount)}</span>
            {entry.id !== fixed && (
              <Btn
                size="xs"
                variant="quiet"
                aria-label={`Remove ${label}`}
                icon={<XIcon className="size-3" />}
                disabled={busy}
                onClick={() => onRemove(entry.id)}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
