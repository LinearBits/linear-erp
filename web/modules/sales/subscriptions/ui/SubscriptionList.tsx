import { useRef, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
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
  amount,
  actions,
  onAction,
  running,
}: {
  readonly row: ErpRecord;
  readonly meta: ReactNode;
  readonly amount: string;
  readonly actions: readonly ErpEntityAction[];
  readonly onAction: (row: ErpRecord, action: ErpEntityAction) => void;
  readonly running: string | null;
}) {
  return (
    <li
      data-row-key={String(row.id)}
      className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded px-1.5 py-1.5 hover:bg-panel2"
    >
      <Link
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
      </Link>
      <span className="ms-auto flex shrink-0 items-center gap-2">
        <span className={cn(chromeText.xs, 'whitespace-nowrap text-ink3 tabular-nums')}>
          {meta}
        </span>
        <span className={cn(chromeText.sm, 'erp-num min-w-24 text-ink')}>{amount}</span>
        {actions.length > 0 && (
          <span data-print="hide" className="flex items-center gap-2">
            {actions.map((action) => {
              const key = stepKey(row, action);
              return (
                <Btn
                  key={action.id}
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
  total,
  loading,
  empty,
  metaOf,
  amountOf,
  actionsOf,
  onAction,
  running,
}: {
  readonly label: string;
  readonly rows: readonly ErpRecord[];
  /** Every subscription the list stands for, beyond the rows shown. */
  readonly total?: number | undefined;
  readonly loading: boolean;
  readonly empty: ReactNode;
  readonly metaOf: (row: ErpRecord) => ReactNode;
  readonly amountOf: (row: ErpRecord) => string;
  readonly actionsOf: (row: ErpRecord) => readonly ErpEntityAction[];
  readonly onAction: (row: ErpRecord, action: ErpEntityAction) => void;
  readonly running: string | null;
}) {
  const wrapRef = useRef<HTMLDivElement>(null);
  useFocusRescue(wrapRef, { control: 'a' });

  if (loading)
    return <Skeleton className="m-1.5 h-24" ariaLabel={`Loading ${label.toLowerCase()}`} />;
  return (
    <div ref={wrapRef} tabIndex={-1} className="outline-none">
      {rows.length === 0 ? (
        empty
      ) : (
        <ul aria-label={label} className="flex flex-col">
          {rows.map((row) => (
            <SubRow
              key={String(row.id)}
              row={row}
              meta={metaOf(row)}
              amount={amountOf(row)}
              actions={actionsOf(row)}
              onAction={onAction}
              running={running}
            />
          ))}
        </ul>
      )}
      {total !== undefined && total > rows.length && rows.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1 text-ink3 tabular-nums')}>
          {showingOf(rows.length, total, 'subscription')}
        </p>
      )}
    </div>
  );
}
