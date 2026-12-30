import { useState } from 'react';
import { PackageCheckIcon, SearchIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import {
  findTillOrders,
  ORDERS_OFFLINE,
  tillOrderStatus,
  type TillOrderRef,
  type TillOrderRow,
} from '../lib/tillOrders';
import type { TillTenders } from '../lib/posApi';
import { TillOrderSheet } from './TillOrderSheet';

const FILTERS = [
  { value: 'all', label: 'All', matches: () => true },
  { value: 'due', label: 'Balance due', matches: (row: TillOrderRow) => row.left_to_pay > 0 },
  {
    value: 'ready',
    label: 'Paid layaways',
    matches: (row: TillOrderRow) => Boolean(row.collect_by) && row.left_to_pay <= 0,
  },
  {
    value: 'late',
    label: 'Past collection date',
    matches: (row: TillOrderRow) => row.late === true,
  },
] as const;
type Filter = (typeof FILTERS)[number]['value'];

function OrderRow({ row, onPick }: { readonly row: TillOrderRow; readonly onPick: () => void }) {
  return (
    <li>
      <button
        type="button"
        tabIndex={0}
        onClick={onPick}
        className={cn(
          focusRing,
          'flex min-h-11 w-full flex-wrap items-center gap-x-3 gap-y-1 rounded-md px-3 py-2 text-start hover:bg-panel2',
        )}
      >
        <span className="min-w-0 flex-1 basis-40">
          <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
            {row.customer_name || 'No customer'}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {row.document === 'quotation' ? `Quotation ${row.number}` : row.number}
          </span>
        </span>
        <StatusChip option={tillOrderStatus(row)} />
        <span className={cn(chromeText.sm, 'erp-num min-w-24 text-end text-ink')}>
          {row.left_to_pay > 0
            ? `${formatMoney(row.left_to_pay, row.currency)} left`
            : 'Paid in full'}
        </span>
      </button>
    </li>
  );
}

/**
 * "Deposits and layaways" at the till: finds a sales order, an accepted
 * quotation or goods set aside, then takes money for it, hands the goods over
 * or cancels it. `start` opens on one of them.
 */
export function TillOrdersSheet({
  session,
  accepted,
  online,
  start,
  startPaid,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly accepted: TillTenders | null | undefined;
  readonly online: boolean;
  readonly start?: TillOrderRef | undefined;
  /** The deposit just taken for `start`, offered as a slip. */
  readonly startPaid?: string | undefined;
  readonly onClose: () => void;
}) {
  const registerId = String(session['register_id'] ?? '');
  const [text, setText] = useState('');
  const [query, setQuery] = useState('');
  const [layaways, setLayaways] = useState(false);
  const [filter, setFilter] = useState<Filter>('all');
  const [open, setOpen] = useState<TillOrderRef | null>(start ?? null);
  const found = useErpResource(
    online && !open ? `pos:till-orders:find:${registerId}:${layaways}:${query}` : null,
    (signal) => findTillOrders(registerId, query, signal, layaways),
  );
  if (open && online)
    return (
      <TillOrderSheet
        key={`${registerId}:${open.document}:${open.id}`}
        session={session}
        accepted={accepted}
        target={open}
        startPaid={
          open.id === start?.id && open.document === start.document ? startPaid : undefined
        }
        onBack={() => setOpen(null)}
        onClose={onClose}
      />
    );
  const items = found.data?.items ?? [];
  const rows = items.filter(
    FILTERS.find((option) => option.value === filter)?.matches ?? FILTERS[0].matches,
  );
  const heading = query
    ? `Orders matching “${query}”`
    : layaways
      ? 'Goods set aside'
      : 'Waiting for money or to be collected';
  const reset = () => {
    setText('');
    setQuery('');
    setFilter('all');
    setLayaways(false);
  };
  return (
    <Sheet
      open
      onClose={onClose}
      title="Deposits and layaways"
      subtitle="Take money before the sale, or hand over goods set aside"
    >
      {!online ? (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
          {ORDERS_OFFLINE}
        </p>
      ) : (
        <div className="flex flex-col gap-3">
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              const next = text.trim();
              if (query === next) found.reload();
              else {
                setQuery(next);
                setFilter('all');
              }
            }}
          >
            <Field label="Customer name, phone or order number" className="flex-1">
              <TextInput
                value={text}
                autoFocus
                autoComplete="off"
                spellCheck={false}
                data-pos-scan=""
                onChange={(e) => {
                  setText(e.target.value);
                  if (e.target.value.trim() === '') {
                    setQuery('');
                    setFilter('all');
                  }
                }}
              />
            </Field>
            <Btn
              variant="primary"
              type="submit"
              loading={found.loading}
              icon={<SearchIcon className="size-3.5" />}
            >
              Find
            </Btn>
            {(text || query || filter !== 'all' || layaways) && (
              <Btn variant="quiet" type="button" onClick={reset}>
                Clear filters
              </Btn>
            )}
          </form>
          {(found.data?.layaway_on || layaways) && (
            <ErpSwitch
              label="Layaways only"
              checked={layaways}
              onChange={(on) => {
                setLayaways(on);
                setFilter('all');
              }}
            />
          )}
          {items.length > 0 && (
            <Segments<Filter>
              label="Loaded orders"
              options={FILTERS.map(({ value, label, matches }) => ({
                value,
                label,
                count: items.filter(matches).length,
              }))}
              value={filter}
              onChange={setFilter}
            />
          )}
          <h3 className={cn(chromeText.xs, 'm-0 font-semibold tracking-wide text-ink3 uppercase')}>
            {heading}
          </h3>
          {(found.data ? found.lastError : found.error) && (
            <LoadFailed
              quiet
              what={found.data ? 'the latest orders' : 'the orders'}
              error={found.data ? found.lastError : found.error}
              onRetry={found.reload}
            />
          )}
          {found.error && !found.data ? null : !found.data ? (
            <div className="flex flex-col gap-1.5">
              {[0, 1, 2].map((i) => (
                <Skeleton
                  key={i}
                  className="h-11 w-full"
                  {...(i === 0 ? { ariaLabel: 'Looking for orders' } : {})}
                />
              ))}
            </div>
          ) : rows.length === 0 ? (
            <EmptyState
              className="py-6"
              icon={<PackageCheckIcon />}
              title={
                filter !== 'all'
                  ? 'No loaded orders match this filter'
                  : query
                    ? 'No open order matches'
                    : 'Nothing is waiting'
              }
              hint={
                filter !== 'all'
                  ? 'Show all loaded orders or narrow the search by customer or order number.'
                  : query
                    ? 'Only open sales orders and accepted quotations are listed. Check the name or the number.'
                    : found.data.layaway_on
                      ? 'Goods set aside and orders that ask for a deposit are listed here. To set goods aside, add them to an order, choose the customer and press Set aside.'
                      : 'Orders that ask for a deposit are listed here. Search for any other order by its customer or number.'
              }
            />
          ) : (
            <>
              <ul aria-label={heading} className="m-0 flex list-none flex-col p-0">
                {rows.map((row) => (
                  <OrderRow
                    key={`${row.document}:${row.id}`}
                    row={row}
                    onPick={() => setOpen({ document: row.document, id: row.id })}
                  />
                ))}
              </ul>
            </>
          )}
          {found.data?.has_more && (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              More orders match. Filters count only the orders loaded here. Search by customer or
              order number to narrow the list.
            </p>
          )}
        </div>
      )}
    </Sheet>
  );
}
