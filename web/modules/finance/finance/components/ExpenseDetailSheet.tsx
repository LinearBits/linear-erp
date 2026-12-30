import { Link } from 'react-router-dom';
import { FileTextIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, SkeletonText } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { AttachmentsPanel } from '@erp/components/AttachmentsPanel';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { Sheet } from '@erp/components/Sheet';
import { budgetWarnings } from '../lib/budgetWarnings';
import { isImageUrl, receiptUrls, type ExpenseRow } from '../lib/expenses';
import { financePath, recordPath } from '../lib/links';
import { expenseCategoryLabel } from '../lib/paymentOptions';
import { Notice } from './Notice';

type StatusTone = 'good' | 'bad' | 'warn' | 'default';

const STATUS_TONES: Readonly<Record<string, StatusTone>> = {
  paid: 'good',
  rejected: 'bad',
  pending: 'warn',
};

/**
 * One expense from the approval board, read in full: its category, status,
 * why it was rejected, and every receipt attached to it.
 */
export function ExpenseDetailSheet({
  expenseId,
  row,
  review,
  statusLabel,
  money,
  onClose,
}: {
  /** The open expense; empty when the sheet is closed. */
  readonly expenseId: string;
  readonly review?:
    | {
        readonly index: number;
        readonly pending: readonly ExpenseRow[];
        readonly onOpen: (id: string) => void;
      }
    | undefined;
  /** The board's copy of it, for the title while the record loads. */
  readonly row: ExpenseRow | undefined;
  readonly statusLabel: (status: string) => string;
  readonly money: (value: number) => string;
  readonly onClose: () => void;
}) {
  const detail = useErpResource<ErpRecord>(
    expenseId ? `entity:Expense:record:${expenseId}` : null,
    (signal) => getEntity('Expense', expenseId, signal),
  );
  const record = detail.data?.id === expenseId ? detail.data : undefined;
  const previous = review?.pending[review.index - 1];
  const next = review?.pending[review.index + 1];
  const receipts = receiptUrls(record);
  const status = String(record?.['status'] ?? '');
  const rejection = record?.['rejection_reason'];
  const supplierName = typeof record?.['supplier_name'] === 'string' ? record['supplier_name'] : '';
  const tax = Number(record?.['tax_amount'] ?? 0);
  const overBudget = budgetWarnings(record);

  return (
    <Sheet
      open={expenseId !== ''}
      onClose={onClose}
      title={row?.description || (row ? expenseCategoryLabel(row.category) : 'Expense')}
      subtitle={row ? `${money(row.amount)} · ${dayMediumLabel(row.date) || 'No date'}` : undefined}
      footer={
        <ButtonLink size="sm" variant="ghost" to={recordPath('finance', 'expenses', expenseId)}>
          Open the expense
        </ButtonLink>
      }
    >
      {review && (
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            variant="quiet"
            disabled={!previous}
            onClick={() => previous && review.onOpen(previous.id)}
          >
            Previous expense
          </Btn>
          <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
            {review.index + 1} of {review.pending.length} pending
          </span>
          <Btn variant="quiet" disabled={!next} onClick={() => next && review.onOpen(next.id)}>
            Next expense
          </Btn>
        </div>
      )}
      {detail.error && !record ? (
        <LoadFailed what="the expense" error={detail.error} onRetry={detail.reload} />
      ) : !record ? (
        <div role="status" aria-label="Loading the expense">
          <SkeletonText lines={4} />
        </div>
      ) : (
        <ErpStack tight>
          {detail.lastError && (
            <LoadFailed what="the expense" error={detail.lastError} onRetry={detail.reload} />
          )}
          <RecordAutomationBar
            entity="Expense"
            recordId={expenseId}
            recordLabel={row?.description}
            record={record}
          />
          <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-2 gap-2')}>
            <div>
              <dt className={cn(chromeText.xs, 'text-ink3')}>Category</dt>
              <dd className="m-0 text-ink">
                {expenseCategoryLabel(String(record['category'] ?? 'other'))}
              </dd>
            </div>
            <div>
              <dt className={cn(chromeText.xs, 'text-ink3')}>Status</dt>
              <dd className="m-0">
                <Chip tone={STATUS_TONES[status] ?? 'default'} icon={null}>
                  {statusLabel(status)}
                </Chip>
              </dd>
            </div>
            {supplierName && (
              <div>
                <dt className={cn(chromeText.xs, 'text-ink3')}>Bought from</dt>
                <dd className="m-0 text-ink">{supplierName}</dd>
              </div>
            )}
            {tax > 0 && (
              <div>
                <dt className={cn(chromeText.xs, 'text-ink3')}>Tax included</dt>
                <dd className="erp-num m-0 text-ink">{money(tax)}</dd>
              </div>
            )}
            {typeof rejection === 'string' && rejection && (
              <div className="col-span-2">
                <dt className={cn(chromeText.xs, 'text-ink3')}>Why it was rejected</dt>
                <dd className="m-0 text-ink">{rejection}</dd>
              </div>
            )}
          </dl>
          {overBudget.map((warning) => (
            <Notice key={warning} tone="warn" size="xs">
              {warning}
            </Notice>
          ))}
          <AttachmentsPanel
            entity="Expense"
            recordId={expenseId}
            title="Receipts"
            kind="receipt"
            addLabel="Add receipt"
            emptyText={
              receipts.length > 0
                ? 'Receipts sent in by link are below.'
                : 'No receipt is kept with this expense.'
            }
            always
          />
          {receipts.length > 0 && (
            <ErpStack as="section" tight aria-label="Receipts sent in by link">
              <h3 className={cn(chromeText.xs, 'font-semibold uppercase tracking-wide text-ink3')}>
                Sent in by link ({formatCount(receipts.length)})
              </h3>
              <ErpGrid as="ul" min="9rem">
                {receipts.map((url, i) => (
                  <li key={url}>
                    <a
                      href={url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={cn(
                        focusRing,
                        'flex flex-col gap-1 rounded-[var(--radius)] border border-edge bg-panel2 p-1.5 hover:border-[var(--eh-line)]',
                      )}
                    >
                      {isImageUrl(url) ? (
                        <img
                          src={url}
                          alt={`Receipt ${i + 1}`}
                          loading="lazy"
                          className="h-36 w-full rounded object-contain"
                        />
                      ) : (
                        <span className="grid h-36 place-items-center text-ink3">
                          <FileTextIcon aria-hidden="true" className="size-8" />
                        </span>
                      )}
                      <span className={cn(chromeText.xs, 'truncate text-ink2')}>
                        Receipt {i + 1}
                        <span className="sr-only"> (opens in a new tab)</span>
                      </span>
                    </a>
                  </li>
                ))}
              </ErpGrid>
            </ErpStack>
          )}
          <Link
            to={financePath('expenses', { record: expenseId })}
            className={cn(
              focusRing,
              chromeText.xs,
              'rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            Edit or cancel it on the expenses screen
          </Link>
        </ErpStack>
      )}
    </Sheet>
  );
}
