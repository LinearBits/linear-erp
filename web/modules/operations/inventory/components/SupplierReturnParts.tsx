import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { formatDate, formatMoney, formatQuantity } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import type { HeldLine, PastReturn } from '../lib/supplierReturn';

export function SerialPicks({
  serials,
  picked,
  onToggle,
}: {
  readonly serials: readonly string[];
  readonly picked: readonly string[];
  readonly onToggle: (serial: string, on: boolean) => void;
}) {
  return (
    <fieldset className="mt-1.5">
      <legend className={cn(chromeText.xs, 'text-ink3')}>
        {`Serials going back (${picked.length} picked)`}
      </legend>
      <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
        {serials.map((serial) => (
          <label
            key={serial}
            className={cn(chromeText.sm, 'flex items-center gap-1.5 font-mono text-ink2')}
          >
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={picked.includes(serial)}
              onChange={(e) => onToggle(serial, e.target.checked)}
            />
            {serial}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

export function PastReturnsSection({
  past,
  lines,
  currency,
  labelOf,
}: {
  readonly past: readonly PastReturn[];
  readonly lines: readonly HeldLine[];
  readonly currency: string | undefined;
  readonly labelOf: (line: HeldLine) => string;
}) {
  if (past.length === 0) return null;
  return (
    <ErpSection title="Earlier returns" count={past.length} padded collapsible={false}>
      <ul className="divide-y divide-edge" aria-label="Earlier returns">
        {[...past].reverse().map((r) => (
          <li key={r.id} className={cn(chromeText.sm, 'flex flex-wrap gap-x-3 py-1.5')}>
            <span className="text-ink">{formatDate(r.date)}</span>
            <span className="erp-num font-medium text-ink">{formatMoney(r.value, currency)}</span>
            <span className="text-ink2">
              {r.lines
                .map((l) => {
                  const of = lines[l.line];
                  return `${formatQuantity(l.quantity)} × ${of ? labelOf(of) : 'Item'}`;
                })
                .join(', ')}
            </span>
            {r.replace && (
              <Chip tone="accent" icon={null}>
                Replacement expected
              </Chip>
            )}
            {[
              r.creditNoteId ? 'Credit note raised' : r.billId ? 'Taken off the draft bill' : '',
              r.reason,
            ]
              .filter(Boolean)
              .map((note) => (
                <span key={note} className="text-ink3">
                  {note}
                </span>
              ))}
          </li>
        ))}
      </ul>
    </ErpSection>
  );
}
