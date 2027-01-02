import { useState } from 'react';
import {
  CircleCheckIcon,
  FileQuestionIcon,
  HourglassIcon,
  ScaleIcon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import {
  countOf,
  currencyMinorUnits,
  formatCount,
  formatDecimal,
  formatMoney,
} from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  billPath,
  daysLabel,
  earlierBillsNote,
  fetchBillMatching,
  isCompared,
  isException,
  issueLabel,
  nextStep,
  PRICE_TOLERANCES,
  QUANTITY_TOLERANCES,
  verdictCopy,
  type BillMatch,
  type LineMatch,
  type PriceTolerance,
  type QuantityTolerance,
} from '../lib/billMatching';
import { financePath } from '../lib/links';

const billKey = (match: BillMatch) => match.bill_id;
const lineKey = (line: LineMatch, index: number) => `${line.product_id ?? ''}:${index}`;
const billName = (match: BillMatch) =>
  match.number || match.supplier_ref || (match.status === 'draft' ? 'Draft bill' : 'Bill');

/**
 * Three-way matching (`getBillMatching`): every open supplier bill held
 * against the goods receipt it is for. A bill that charges for more than was
 * received, or at another price than was ordered, is an exception to settle
 * before it is issued or paid. Nothing is changed from here.
 */
export default function BillMatchingPage() {
  const companyCurrency = useErpCurrency();
  const can = useErpCan();
  const [query, setQuery] = useState('');
  const [verdict, setVerdict] = useState('');
  const [price, setPrice] = useScreenPref<PriceTolerance>('priceTolerance', '0', {
    allowed: PRICE_TOLERANCES,
  });
  const [quantity, setQuantity] = useScreenPref<QuantityTolerance>('quantityTolerance', '0', {
    allowed: QUANTITY_TOLERANCES,
  });
  const [open, setOpen] = useState<string | null>(null);
  const resource = useReviewResource(
    `entity:Invoice:bill-matching:${price}:${quantity}`,
    (signal) =>
      fetchBillMatching(
        { price_percent: Number(price), quantity_percent: Number(quantity) },
        signal,
      ),
  );
  const matching = resource.data;
  const summary = matching?.summary;
  const refreshError = resource.lastError ?? resource.error;
  const matches = matchTerms(query);
  const visible = (matching?.bills ?? []).filter(
    (match) =>
      (!verdict || (verdict === 'exceptions' ? isException(match) : match.verdict === verdict)) &&
      matches(
        match.supplier_name,
        match.number,
        match.supplier_ref,
        match.receipt_number,
        match.purchase_order_number,
      ),
  );
  const openBill = visible.find((match) => match.bill_id === open);
  const unitPrice = (match: BillMatch, value: number) => {
    const currency = match.currency || companyCurrency;
    const digits = currencyMinorUnits(currency);
    return Number(value.toFixed(digits)) === value
      ? formatMoney(value, currency)
      : `${currency} ${formatDecimal(value, 4)}`;
  };
  const moneyOf = (match: BillMatch) => (value: number) =>
    formatMoney(value, match.currency || companyCurrency);

  const columns: readonly DataTableColumn<BillMatch>[] = [
    {
      key: 'bill',
      header: 'Bill',
      render: (match) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">{match.supplier_name || 'Unnamed supplier'}</span>
          <span className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[billName(match), match.date ? dayLongLabel(match.date) : '']
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
      ),
    },
    {
      key: 'receipt',
      header: 'Received on',
      render: (match) =>
        match.receipt_number ? (
          <span className="flex flex-col">
            <span>{match.receipt_number}</span>
            {match.purchase_order_number && (
              <span className={cn(chromeText.xs, 'text-ink3')}>{match.purchase_order_number}</span>
            )}
          </span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'verdict',
      header: 'Match',
      render: (match) => {
        const copy = verdictCopy(match.verdict);
        return (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            <Chip tone={copy.tone} icon={null}>
              {copy.label}
            </Chip>
            {match.status === 'draft' && match.days_waiting > 0 && (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                Draft for {daysLabel(match.days_waiting)}
              </span>
            )}
          </span>
        );
      },
    },
    {
      key: 'billed',
      header: 'Billed',
      align: 'right',
      render: (match) => <span className="erp-num">{moneyOf(match)(match.billed)}</span>,
    },
    {
      key: 'expected',
      header: 'Received at ordered prices',
      align: 'right',
      render: (match) =>
        isCompared(match) ? (
          <span className="erp-num">{moneyOf(match)(match.expected)}</span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'variance',
      header: 'Difference',
      align: 'right',
      render: (match) =>
        isCompared(match) && match.variance !== 0 ? (
          <span
            className={cn('erp-num font-semibold', isException(match) ? 'text-bad' : 'text-ink')}
          >
            {match.variance > 0 ? '+' : '−'}
            {moneyOf(match)(Math.abs(match.variance))}
          </span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
  ];

  // A bill in another currency than its receipt has no prices to hold against it.
  const comparable = openBill ? isCompared(openBill) : false;
  const lineColumns: readonly DataTableColumn<LineMatch>[] = [
    {
      key: 'item',
      header: 'Item',
      render: (line) => (
        <span className="flex min-w-0 flex-col gap-1">
          <span className="truncate text-ink">{line.description || 'Unnamed item'}</span>
          {comparable && line.issues.length > 0 && (
            <span className="inline-flex flex-wrap gap-1">
              {line.issues.map((issue) => (
                <Chip key={issue} tone={line.exception ? 'bad' : 'muted'} icon={null}>
                  {issueLabel(issue)}
                </Chip>
              ))}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'ordered',
      header: 'Ordered',
      align: 'right',
      render: (line) => (
        <span className="erp-num">{line.ordered ? formatDecimal(line.ordered, 4) : '—'}</span>
      ),
    },
    {
      key: 'received',
      header: 'Received',
      align: 'right',
      render: (line) => <span className="erp-num">{formatDecimal(line.received, 4)}</span>,
    },
    {
      key: 'billed',
      header: 'Billed',
      align: 'right',
      render: (line) => <span className="erp-num">{formatDecimal(line.billed, 4)}</span>,
    },
    {
      key: 'ordered_price',
      header: 'Ordered price',
      align: 'right',
      render: (line) => (
        <span className="erp-num">
          {openBill && comparable && line.received ? unitPrice(openBill, line.ordered_price) : '—'}
        </span>
      ),
    },
    {
      key: 'billed_price',
      header: 'Billed price',
      align: 'right',
      render: (line) => (
        <span className="erp-num">
          {openBill && line.billed ? unitPrice(openBill, line.billed_price) : '—'}
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      icon={ScaleIcon}
      eyebrow="Finance"
      title="Bill matching"
      description="Supplier bills held against what was ordered and received."
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={financePath('bills')}>
            Supplier bills
          </ButtonLink>
          {can('invoice:create') && (
            <ButtonLink size="sm" variant="quiet" to={financePath('read-bill')}>
              Read a bill
            </ButtonLink>
          )}
          <ReportCsvButton
            title={`Bill matching ${matching?.as_of ?? ''}`}
            accessibleLabel="Download visible bills as CSV"
            disabled={!visible.length}
            header={[
              'Supplier',
              'Bill',
              'Supplier reference',
              'Date',
              'Status',
              'Receipt',
              'Purchase order',
              'Verdict',
              'Currency',
              'Billed before tax',
              'Expected before tax',
              'Difference before tax',
              'Price tolerance (%)',
              'Quantity tolerance (%)',
            ]}
            rows={() =>
              visible.map((match) => {
                const currency = match.currency || companyCurrency;
                const digits = currencyMinorUnits(currency);
                const compared = isCompared(match);
                return [
                  match.supplier_name,
                  match.number,
                  match.supplier_ref,
                  match.date,
                  match.status,
                  match.receipt_number,
                  match.purchase_order_number,
                  verdictCopy(match.verdict).label,
                  currency,
                  match.billed.toFixed(digits),
                  compared ? match.expected.toFixed(digits) : '',
                  compared ? match.variance.toFixed(digits) : '',
                  price,
                  quantity,
                ];
              })
            }
          />
          <RefreshButton loading={resource.loading} onClick={resource.reload} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Tolerances"
          start={
            <>
              <Segments
                label="Price may differ by"
                value={price}
                onChange={setPrice}
                options={PRICE_TOLERANCES.map((value) => ({
                  value,
                  label: value === '0' ? 'Exact price' : `Price ±${value}%`,
                }))}
              />
              <Segments
                label="Quantity may exceed the receipt by"
                value={quantity}
                onChange={setQuantity}
                options={QUANTITY_TOLERANCES.map((value) => ({
                  value,
                  label: value === '0' ? 'No over-billing' : `Up to ${value}% over`,
                }))}
              />
            </>
          }
        />
        {resource.error !== null && !matching && (
          <LoadFailed
            title="Could not match the bills"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {refreshError && matching && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not refresh ({refreshError}). These are the figures from before.
          </p>
        )}
        {(matching || resource.loading) && (
          <KpiRow label="Matching summary">
            {summary ? (
              <>
                <StatTile
                  label="Exceptions"
                  value={formatCount(summary.exceptions)}
                  hint={`Of ${countOf(summary.bills, 'open supplier bill')}`}
                  tone={summary.exceptions ? 'bad' : 'good'}
                  icon={TriangleAlertIcon}
                />
                <StatTile
                  label="No goods receipt"
                  value={formatCount(summary.no_receipt)}
                  hint="Entered by hand or read from a document"
                  tone={summary.no_receipt ? 'warn' : 'neutral'}
                  icon={FileQuestionIcon}
                />
                <StatTile
                  label="Received, not invoiced"
                  value={formatCount(summary.awaiting_bill)}
                  hint="Receipts whose bill is still a draft"
                  icon={HourglassIcon}
                />
                <StatTile
                  label="Match"
                  value={formatCount(summary.matched)}
                  hint="Inside the tolerance, or billed for less than was received"
                  tone="good"
                  icon={CircleCheckIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {matching && (
          <ErpPanel title="Open supplier bills" collapsible={false}>
            <ErpToolbar
              label="Filter supplier bills"
              start={
                <>
                  <SearchField
                    label="Search bills"
                    placeholder="Supplier, bill, receipt or order"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-full max-w-xs"
                    slashFocus
                  />
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Matching result"
                    value={verdict}
                    onChange={(event) => setVerdict(event.target.value)}
                  >
                    <option value="">All results</option>
                    <option value="exceptions">Exceptions only</option>
                    <option value="no_receipt">Missing receipt</option>
                    <option value="matched">Matched</option>
                  </select>
                  <span className={cn(chromeText.sm, 'text-ink3')}>
                    {formatCount(visible.length)} of {formatCount(matching.bills.length)} loaded
                  </span>
                </>
              }
            />
            <DataTable
              label="Open supplier bills, exceptions first"
              columns={columns}
              rows={visible}
              rowKey={billKey}
              onRowActivate={(match) => setOpen(match.bill_id)}
              activeKey={open ?? undefined}
              empty={
                matching.bills.length
                  ? noMatchesEmpty({
                      title: 'No matching bills',
                      hint: 'Try another reference or matching result.',
                      clearLabel: 'Clear filters',
                      onClear: () => {
                        setQuery('');
                        setVerdict('');
                      },
                    })
                  : {
                      icon: <CircleCheckIcon />,
                      title: 'No open supplier bills',
                      hint: 'Every bill is paid or cancelled.',
                    }
              }
            />
            <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
              {matching.truncated ? 'Showing the bills that most need a look. ' : ''}
              Lines are compared before tax, in the bill’s currency. Nothing is changed from here.
            </p>
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
        size="lg"
        open={openBill !== undefined}
        onClose={() => setOpen(null)}
        title={openBill ? `${openBill.supplier_name || 'Supplier'} · ${billName(openBill)}` : ''}
        subtitle={
          openBill
            ? [openBill.receipt_number, openBill.purchase_order_number]
                .filter(Boolean)
                .join(' · ') || undefined
            : undefined
        }
      >
        {openBill && (
          <div className="flex flex-col gap-3 p-4">
            <p className={cn(chromeText.sm, 'm-0 text-ink')}>
              <Chip tone={verdictCopy(openBill.verdict).tone} icon={null}>
                {verdictCopy(openBill.verdict).label}
              </Chip>{' '}
              {nextStep(openBill, moneyOf(openBill))}
            </p>
            {earlierBillsNote(openBill) && (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>{earlierBillsNote(openBill)}</p>
            )}
            <DataTable
              label="Bill lines against the receipt"
              columns={lineColumns}
              rows={openBill.lines}
              rowKey={lineKey}
              empty={{ icon: <FileQuestionIcon />, title: 'The bill has no lines' }}
            />
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              Bill total with tax: {moneyOf(openBill)(openBill.total)}.
            </p>
            <ButtonLink variant="quiet" to={billPath(openBill.bill_id)}>
              Open the bill
            </ButtonLink>
          </div>
        )}
      </Sheet>
    </ErpPage>
  );
}
