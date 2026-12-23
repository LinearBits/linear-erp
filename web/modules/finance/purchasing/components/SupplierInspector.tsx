import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { FileSignatureIcon, NotebookTextIcon, ReceiptTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import type { ChipTone } from '../lib/options';
import type { ContractState } from '../lib/procurement';
import { LIST_ROW, PanelFailed, PanelLink, PanelSkeleton } from './parts';

/** One open bill, credit note or unapplied payment (finance `getOpenItems`). */
export interface OpenItem {
  readonly kind?: string;
  readonly id?: string;
  readonly type?: string;
  readonly number?: string;
  readonly date?: string;
  readonly due_date?: string;
  readonly amount?: number;
  readonly currency?: string;
  readonly foreign_amount?: number;
}

const CONTRACT_STATE: Readonly<Record<ContractState, { label: string; tone: ChipTone }>> = {
  draft: { label: 'Draft', tone: 'default' },
  upcoming: { label: 'Starts later', tone: 'accent' },
  active: { label: 'Active', tone: 'good' },
  ending: { label: 'Ending', tone: 'warn' },
  expired: { label: 'Expired', tone: 'bad' },
  terminated: { label: 'Terminated', tone: 'bad' },
};

const BILLS_SHOWN = 10;

/**
 * What you owe the supplier: open bills, credit notes and unapplied payments.
 * `action` sits in the header (the supplier's "Refund credit").
 */
export function OpenBills({
  items,
  error,
  onRetry,
  today,
  currency,
  action,
}: {
  readonly items: readonly OpenItem[] | undefined;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly today: string;
  readonly currency: string | undefined;
  readonly action?: ReactNode;
}) {
  return (
    <ErpSection
      title="Open bills and credits"
      icon={ReceiptTextIcon}
      count={items && !error ? items.length : undefined}
      level={3}
      flush
      actions={action}
    >
      {error ? (
        <PanelFailed what="what you owe" error={error} onRetry={onRetry} />
      ) : !items ? (
        <PanelSkeleton className="h-24" />
      ) : items.length === 0 ? (
        <EmptyState
          icon={<ReceiptTextIcon />}
          title="Nothing owed"
          hint="Every bill from this supplier is paid."
        />
      ) : (
        <ul
          className="m-0 list-none divide-y divide-edge p-0"
          aria-label="Open bills, credit notes and payments"
        >
          {items.slice(0, BILLS_SHOWN).map((item, i) => {
            const amount = num(item.amount);
            const due = isoDayOf(item.due_date);
            const dated = isoDayOf(item.date);
            const overdue = due !== null && due < today && amount > 0;
            return (
              <li key={item.id ?? `${item.number ?? 'item'}-${i}`} className={LIST_ROW}>
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {item.number || (item.kind === 'payment' ? 'Unapplied payment' : 'Bill')}
                  </span>
                  <span
                    className={cn(
                      chromeText.xs,
                      'block truncate',
                      overdue ? 'font-medium text-bad' : 'text-ink3',
                    )}
                  >
                    {due ? (
                      <>
                        {overdue ? 'Overdue · due ' : 'due '}
                        <Timestamp value={due} show="day" />
                      </>
                    ) : dated ? (
                      <Timestamp value={dated} show="day" />
                    ) : (
                      '—'
                    )}
                  </span>
                </span>
                <span
                  className={cn(
                    chromeText.sm,
                    'erp-num font-medium',
                    amount < 0 ? 'text-good' : 'text-ink',
                  )}
                >
                  {formatMoney(amount, currency)}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}

/** The supplier's contracts and where each stands today. */
export function SupplierContracts({
  contracts,
  states,
  error,
  onRetry,
  currency,
  canCreate,
}: {
  readonly contracts: readonly ErpRecord[] | undefined;
  readonly states: readonly { readonly state: ContractState; readonly daysLeft: number | null }[];
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly currency: string | undefined;
  readonly canCreate: boolean;
}) {
  return (
    <ErpSection
      title="Contracts"
      icon={FileSignatureIcon}
      count={contracts && !error ? contracts.length : undefined}
      level={3}
      flush
    >
      {error ? (
        <PanelFailed what="contracts" error={error} onRetry={onRetry} />
      ) : !contracts ? (
        <PanelSkeleton className="h-20" />
      ) : contracts.length === 0 ? (
        <EmptyState
          icon={<FileSignatureIcon />}
          title="No contracts"
          hint="Agreed terms with this supplier list here."
          action={
            canCreate ? (
              <PanelLink to={`${erpModulePath('purchasing', 'contracts')}?new=1`}>
                Add a contract
              </PanelLink>
            ) : undefined
          }
        />
      ) : (
        <ul className="m-0 list-none divide-y divide-edge p-0" aria-label="Contracts">
          {contracts.map((c, index) => {
            const cs = states[index];
            const shown = CONTRACT_STATE[cs?.state ?? 'draft'];
            const minimum = num(c['minimum_order_amount']);
            return (
              <li key={String(c.id)}>
                <Link
                  to={`${erpModulePath('purchasing', 'contracts')}?record=${encodeURIComponent(String(c.id))}`}
                  className={cn(focusRing, LIST_ROW, 'hover:bg-panel2')}
                >
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                      {str(c['contract_number']) || str(c['name']) || 'Contract'}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {isoDayOf(c['start_date']) ? (
                        <Timestamp value={c['start_date']} show="day" />
                      ) : (
                        '—'
                      )}
                      {' – '}
                      {isoDayOf(c['end_date']) ? (
                        <Timestamp value={c['end_date']} show="day" />
                      ) : (
                        '—'
                      )}
                      {minimum > 0 &&
                        ` · min ${formatMoney(minimum, str(c['currency']) || currency)}`}
                    </span>
                  </span>
                  <Chip tone={shown.tone} icon={null}>
                    {cs?.state === 'ending' && cs.daysLeft !== null
                      ? `Ends in ${countOf(cs.daysLeft, 'day')}`
                      : shown.label}
                  </Chip>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}

/** Free-text notes kept on the supplier. */
export function SupplierNotes({ text }: { readonly text: string }) {
  return (
    <ErpSection title="Notes" icon={NotebookTextIcon} level={3} flush padded>
      <p className={cn(chromeText.sm, 'm-0 whitespace-pre-line text-ink2')}>{text}</p>
    </ErpSection>
  );
}
