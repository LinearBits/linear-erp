import { useEffect, useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CrownIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { addDays } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Monogram } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import {
  BILLED_INVOICE_STATUSES,
  COUNTED_SALE_STATUSES,
  rankCustomers,
  type RankBy,
  type RankedCustomer,
} from '../lib/customer360';
import { profilePath } from '../lib/format';
import { formatMoneyMix } from '../lib/money';
import { ROW_LINK, RowsSkeleton } from './ListParts';

type Window = '30' | '90' | '365';
const WINDOWS: readonly { value: Window; label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '12 months' },
];
const WINDOW_VALUES = WINDOWS.map((w) => w.value);
const RANKS: readonly { value: RankBy; label: string }[] = [
  { value: 'revenue', label: 'Revenue' },
  { value: 'documents', label: 'Purchases' },
];
const RANK_VALUES = RANKS.map((r) => r.value);
/** Documents read per kind for the ranking; the panel says when a window holds more. */
const SAMPLE = 200;
const TOP_SIZE = 8;

const salesLabel = (documents: number) => countOf(documents, 'sale');

/**
 * The hub's ranking of who bought the most in a recent window, by revenue or
 * by how often they bought; the window and the measure are remembered.
 * `onReadAt` hears when the ranking was last read, for the hub's "Updated …".
 */
export function TopCustomers({
  today,
  onReadAt,
}: {
  readonly today: string;
  readonly onReadAt?: ((at: number | null) => void) | undefined;
}) {
  const can = useErpCan();
  const on = useBackendModuleOn();
  const currency = useErpCurrency();
  const [span, setSpan] = useScreenPref<Window>('top-window', '90', { allowed: WINDOW_VALUES });
  const [rankBy, setRankBy] = useScreenPref<RankBy>('top-rank', 'revenue', {
    allowed: RANK_VALUES,
  });
  const from = addDays(today, -(Number(span) - 1));
  const invoicesOn = can('invoices:view');
  const salesOn = on('pos') && can('sales:view');
  const sample = useErpResource(`customers:hub:top:${from}`, async (signal) => {
    const errors: unknown[] = [];
    const read = (entity: string, params: Parameters<typeof listEntities>[1]) =>
      listEntities(entity, { ...params, signal }).catch((err: unknown) => {
        errors.push(err);
        return null;
      });
    const [invoices, sales] = await Promise.all([
      invoicesOn
        ? read('Invoice', {
            filter: {
              invoice_type: 'sales',
              status: { $in: [...BILLED_INVOICE_STATUSES] },
              invoice_date: { $gte: from },
            },
            sort: '-invoice_date',
            size: SAMPLE,
            fields: [
              'id',
              'customer_id',
              'customer_name',
              'total',
              'currency',
              'exchange_rate',
              'sale_id',
            ],
          })
        : Promise.resolve(null),
      salesOn
        ? read('Sale', {
            filter: { status: { $in: [...COUNTED_SALE_STATUSES] }, sale_date: { $gte: from } },
            sort: '-sale_date',
            size: SAMPLE,
            fields: ['id', 'customer_id', 'customer_name', 'total'],
          })
        : Promise.resolve(null),
    ]);
    if (!invoices && !sales && errors.length) throw errors[0];
    const capped = [invoices, sales].some(
      (page: EntityPage | null) => page !== null && page.total > page.items.length,
    );
    return {
      invoices: invoices?.items ?? [],
      sales: sales?.items ?? [],
      capped,
      partial: errors.length > 0,
    };
  });
  const readAt = sample.updatedAt ?? null;
  useEffect(() => {
    onReadAt?.(readAt);
  }, [onReadAt, readAt]);
  const rows = useMemo(
    () =>
      sample.data
        ? rankCustomers(sample.data.invoices, sample.data.sales, TOP_SIZE, rankBy, currency)
        : [],
    [sample.data, rankBy, currency],
  );
  const metric = (row: RankedCustomer) => (rankBy === 'documents' ? row.documents : row.revenue);
  const top = rows[0] ? metric(rows[0]) : 0;
  const windowLabel = WINDOWS.find((w) => w.value === span)?.label ?? '';

  return (
    <ErpSection
      id="top-customers"
      title="Top customers"
      icon={CrownIcon}
      description={
        rankBy === 'documents'
          ? `Who bought most often in the last ${windowLabel}, from invoices and till sales.`
          : `Who spent the most in the last ${windowLabel}, from invoices and till sales.`
      }
      padded
      stack="tight"
      landmark
      resetKeys={[span, rankBy]}
    >
      {(invoicesOn || salesOn) && (
        <ErpToolbar
          label="Ranking"
          start={
            <Segments<RankBy>
              label="Rank by"
              value={rankBy}
              onChange={setRankBy}
              options={RANKS}
            />
          }
          end={
            <select
              aria-label="Time window"
              value={span}
              onChange={(event) => setSpan(event.target.value as Window)}
              className={cn(INPUT_CLS, 'erp-select h-8 w-auto shrink-0 text-[12px]')}
            >
              {WINDOWS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          }
        />
      )}
      {!invoicesOn && !salesOn ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>
          Ranking customers needs access to invoices or till sales.
        </p>
      ) : sample.error ? (
        <LoadFailed
          bare
          title="Could not load top customers."
          error={sample.error}
          onRetry={sample.reload}
        />
      ) : sample.loading && !sample.data ? (
        <RowsSkeleton count={4} label="Loading top customers" />
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<CrownIcon />}
          title="No named customers bought in this window"
          hint="Sales to walk-in customers are not ranked."
        />
      ) : (
        <ol
          className="flex flex-col gap-1"
          aria-label={
            rankBy === 'documents' ? 'Top customers by purchases' : 'Top customers by revenue'
          }
        >
          {rows.map((row, i) => {
            const mix = { base: row.revenue, other: row.other };
            const money = formatMoneyMix(mix, currency);
            const primary = rankBy === 'documents' ? salesLabel(row.documents) : money;
            return (
              <li key={row.id}>
                <Link to={profilePath(row.id)} className={ROW_LINK}>
                  <span className={cn(chromeText.xs, 'erp-num w-4 text-ink3')}>{i + 1}</span>
                  <Monogram name={row.name} size="sm" />
                  <span className="flex min-w-0 flex-1 flex-col gap-1">
                    <span className="flex min-w-0 items-baseline gap-2">
                      <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                        {row.name}
                      </span>
                      <span className={cn(chromeText.sm, 'erp-num shrink-0 font-medium text-ink')}>
                        {primary}
                      </span>
                    </span>
                    <Meter
                      value={top > 0 ? metric(row) / top : 0}
                      max={1}
                      tone="accent"
                      height={3}
                      label={`${row.name}: ${primary}`}
                    />
                  </span>
                  <span className={cn(chromeText.xs, 'erp-num hidden w-20 text-ink3 sm:block')}>
                    {rankBy === 'documents'
                      ? formatMoneyMix(mix, currency, true)
                      : salesLabel(row.documents)}
                  </span>
                </Link>
              </li>
            );
          })}
        </ol>
      )}
      {sample.data && (sample.data.capped || sample.data.partial) && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {sample.data.capped
            ? `Ranked from the latest ${SAMPLE} invoices and ${SAMPLE} till sales in this window.`
            : 'Some sales could not be read; the ranking leaves them out.'}
        </p>
      )}
    </ErpSection>
  );
}
