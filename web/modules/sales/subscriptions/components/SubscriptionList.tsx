import { useId, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing, Pager, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import './subscriptionList.css';
import { formatCount, showingOf } from '@erp/kit/format';
import { useFocusRescue } from '@erp/components/focusRescue';

const recordPath = (row: ErpRecord) =>
  `${erpModulePath('subscriptions', 'customers')}?record=${encodeURIComponent(String(row.id ?? ''))}`;

/** Names one quick step on one subscription, as `running` gives it. */
export const stepKey = (row: ErpRecord, action: ErpEntityAction) =>
  `${String(row.id ?? '')}:${action.id}`;

/** One subscription: customer and plan, a short note, the amount, and its quick steps. */
function SubRow({
  row,
  meta,
  note,
  amount,
  actions,
  onAction,
  running,
  showInvoices,
}: {
  readonly row: ErpRecord;
  readonly meta: ReactNode;
  readonly note: string;
  readonly amount: string;
  readonly actions: readonly ErpEntityAction[];
  readonly onAction: (row: ErpRecord, action: ErpEntityAction) => void;
  readonly running: string | null;
  readonly showInvoices: boolean;
}) {
  const detailsId = useId();
  const invoice = row['last_invoice_id'];
  return (
    <li
      data-row-key={String(row.id)}
      className="erp-sub-row flex flex-wrap items-center gap-x-2 gap-y-1 px-2 py-2 hover:bg-panel2"
    >
      <Link
        id={detailsId}
        to={recordPath(row)}
        className={cn(focusRing, 'min-w-[min(11rem,100%)] flex-1 rounded')}
      >
        <span className={cn(chromeText.sm, 'block truncate text-ink')}>
          {String(row['customer_name'] ?? '') || 'Customer'}
        </span>
        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
          {[String(row['plan_name'] ?? ''), String(row['subscription_number'] ?? '')]
            .filter(Boolean)
            .join(' · ')}
        </span>
        {note && <span className={cn(chromeText.xs, 'block text-ink2')}>{note}</span>}
      </Link>
      <span className="erp-sub-row-values ms-auto flex min-w-0 flex-wrap items-center gap-2">
        {showInvoices && typeof invoice === 'string' && invoice && (
          <Link
            to={`${erpModulePath('sales', 'invoices')}?record=${encodeURIComponent(invoice)}`}
            aria-describedby={detailsId}
            className={cn(chromeText.xs, focusRing, 'rounded text-accent hover:underline')}
          >
            Last invoice
          </Link>
        )}
        <span className={cn(chromeText.xs, 'whitespace-nowrap text-ink3 tabular-nums')}>
          {meta}
        </span>
        <span className={cn(chromeText.sm, 'erp-num min-w-24 text-ink')}>
          <bdi>{amount}</bdi>
        </span>
        {actions.length > 0 && (
          <span data-print="hide" className="flex items-center gap-2">
            {actions.map((action) => {
              const key = stepKey(row, action);
              return (
                <Btn
                  key={action.id}
                  aria-describedby={detailsId}
                  size="xs"
                  variant={action.danger ? 'danger' : 'ghost'}
                  disabled={running !== null && running !== key}
                  loading={running === key}
                  onClick={() => onAction(row, action)}
                >
                  {action.label}
                </Btn>
              );
            })}
          </span>
        )}
      </span>
    </li>
  );
}

/**
 * A short list of subscriptions in a hub section: a skeleton on the first
 * load, the given empty state when there is nothing, otherwise one row each,
 * and how many of `total` it shows when it is cut. While a step runs (its
 * `stepKey` in `running`), its button keeps focus with a spinner and every
 * other step waits. When a step moves the focused row out of the list, focus
 * goes to the row now in its place (or to the empty state), never to the
 * page body.
 */
export function SubList({
  label,
  rows,
  pageSize = 8,
  total,
  loading,
  empty,
  metaOf,
  noteOf,
  amountOf,
  actionsOf,
  onAction,
  running,
  showInvoices = false,
}: {
  readonly label: string;
  readonly rows: readonly ErpRecord[];
  readonly pageSize?: number;
  /** Every subscription the list stands for, beyond the rows shown. */
  readonly total?: number | undefined;
  readonly loading: boolean;
  readonly empty: ReactNode;
  readonly metaOf: (row: ErpRecord) => ReactNode;
  /** A sentence about one subscription, such as why it is paused. */
  readonly noteOf?: ((row: ErpRecord) => string) | undefined;
  readonly amountOf: (row: ErpRecord) => string;
  readonly actionsOf: (row: ErpRecord) => readonly ErpEntityAction[];
  readonly onAction: (row: ErpRecord, action: ErpEntityAction) => void;
  readonly running: string | null;
  readonly showInvoices?: boolean;
}) {
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(0);
  const search = query.trim().toLowerCase();
  const filtered = search
    ? rows.filter((row) =>
        ['customer_name', 'plan_name', 'subscription_number'].some((key) =>
          String(row[key] ?? '')
            .toLowerCase()
            .includes(search),
        ),
      )
    : rows;
  const pageCount = Math.ceil(filtered.length / pageSize);
  const current = Math.min(page, Math.max(0, pageCount - 1));
  const start = current * pageSize;
  const visible = filtered.slice(start, start + pageSize);
  const setFilter = (value: string) => {
    setQuery(value);
    setPage(0);
  };
  const count = search ? filtered.length : Math.max(total ?? 0, rows.length);
  const wrapRef = useRef<HTMLDivElement>(null);
  useFocusRescue(wrapRef, { control: 'a' });

  if (loading)
    return <Skeleton className="m-1.5 h-24" ariaLabel={`Loading ${label.toLowerCase()}`} />;
  return (
    <div ref={wrapRef} tabIndex={-1} className="erp-sub-list outline-none">
      {(rows.length > pageSize || query) && (
        <div data-print="hide" className="border-b border-edge p-1.5">
          <TextInput
            type="search"
            aria-label={`Search ${label.toLowerCase()}`}
            value={query}
            placeholder="Customer, plan or subscription…"
            onChange={(event) => setFilter(event.target.value)}
          />
          {total !== undefined && total > rows.length && (
            <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
              Searching {formatCount(rows.length)} loaded subscriptions
            </p>
          )}
        </div>
      )}
      {search && !visible.length ? (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-2 p-3 text-sm text-ink2"
        >
          No matching subscriptions
          <Btn size="xs" variant="quiet" onClick={() => setFilter('')}>
            Clear search
          </Btn>
        </div>
      ) : rows.length === 0 ? (
        empty
      ) : (
        <ul aria-label={label} className="flex flex-col divide-y divide-edge">
          {visible.map((row) => (
            <SubRow
              key={String(row.id)}
              row={row}
              meta={metaOf(row)}
              note={noteOf?.(row) ?? ''}
              amount={amountOf(row)}
              actions={actionsOf(row)}
              onAction={onAction}
              running={running}
              showInvoices={showInvoices}
            />
          ))}
        </ul>
      )}
      {visible.length > 0 && (count > visible.length || search) && (
        <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-2 pt-2">
          <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
            {current === 0
              ? showingOf(visible.length, count, 'subscription')
              : `${formatCount(start + 1)}–${formatCount(start + visible.length)} of ${formatCount(count)} subscriptions`}
          </span>
          {pageCount > 1 && (
            <Pager
              label={`${label} pages`}
              page={current}
              pageCount={pageCount}
              onPageChange={setPage}
              data-print="hide"
            />
          )}
        </footer>
      )}
    </div>
  );
}
