import { useState } from 'react';
import {
  AwardIcon,
  CircleCheckIcon,
  HourglassIcon,
  ShieldAlertIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatCount, formatDecimal, formatMoney } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  cardNotes,
  daysText,
  fetchVendorScorecards,
  gradeCopy,
  rateText,
  rateTone,
  SCORE_WINDOWS,
  supplierPath,
  weightsNote,
  weightedMeasures,
  windowLabel,
  type ScoreWindow,
  type ScoreWeights,
  type VendorScorecard,
} from '../lib/vendorScorecards';

const cardKey = (card: VendorScorecard) => card.supplier_id;
const nameOf = (card: VendorScorecard) => card.name || 'Unnamed supplier';
const displayName = (card: VendorScorecard) =>
  [nameOf(card), card.code].filter(Boolean).join(' · ');

function Comparison({
  cards,
  weights,
  money,
}: {
  readonly cards: readonly VendorScorecard[];
  readonly weights: ScoreWeights;
  readonly money: (value: number) => string;
}) {
  const measures = cards.map((card) => weightedMeasures(card, weights));
  const rows = [
    {
      label: 'Grade and score',
      values: cards.map((card) =>
        card.score === null ? 'Not scored' : `${card.grade} · ${card.score}`,
      ),
    },
    ...measures[0]!.map(({ label }, index) => ({
      label,
      values: measures.map((parts) => {
        const part = parts[index]!;
        return part.share === null
          ? '—'
          : `${rateText(part.rate)} · ${rateText(part.share)} weight`;
      }),
    })),
    { label: 'Orders due', values: cards.map((card) => formatCount(card.orders_due)) },
    { label: 'Overdue orders', values: cards.map((card) => formatCount(card.overdue_orders)) },
    { label: 'Compared bill lines', values: cards.map((card) => formatCount(card.billed_lines)) },
    { label: 'Receipts', values: cards.map((card) => formatCount(card.receipts)) },
    { label: 'Order to receipt', values: cards.map((card) => daysText(card.lead_time_days)) },
    { label: 'Ordered', values: cards.map((card) => money(card.spend)) },
  ];
  return (
    <div className="overflow-x-auto p-4">
      <table
        className={cn(chromeText.sm, 'w-full min-w-96 text-ink')}
        aria-label="Supplier comparison"
      >
        <thead>
          <tr>
            <th scope="col" className="text-start">
              Measure
            </th>
            {cards.map((card) => (
              <th key={card.supplier_id} scope="col" className="text-end">
                {displayName(card)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.label} className="border-t border-edge">
              <th scope="row" className="py-2 pe-2 text-start font-medium text-ink2">
                {row.label}
              </th>
              {cards.map((card, index) => (
                <td key={card.supplier_id} className="erp-num py-2 text-end">
                  {row.values[index]}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <p className={cn(chromeText.xs, 'mt-3 text-ink3')}>
        Each weight is the share of the score after excluding missing measures. Price includes bills
        at or below the ordered price and a 1% allowance above it.
      </p>
    </div>
  );
}

const RATE_TEXT: Readonly<Record<ReturnType<typeof rateTone>, string>> = {
  good: 'text-ink',
  accent: 'text-ink',
  warn: 'text-warn',
  bad: 'text-bad',
  muted: 'text-ink3',
};

function Rate({ value }: { readonly value: number | null }) {
  return <span className={cn('erp-num', RATE_TEXT[rateTone(value)])}>{rateText(value)}</span>;
}

function Fact({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-edge py-1.5 last:border-b-0">
      <dt className={cn(chromeText.sm, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>{value}</dd>
    </div>
  );
}

/**
 * Supplier scorecards (`getVendorScorecards`): every supplier with an order or
 * a receipt in the window, the worst score first. Delivery is judged on the
 * orders promised for a day that has passed; price on bills against receipts;
 * quality on what receiving recorded. Nothing is changed from here.
 */
export default function VendorScorecardsPage() {
  const currency = useErpCurrency();
  const can = useErpCan();
  const [days, setDays] = useScreenPref<ScoreWindow>('scoreWindow', '180', {
    allowed: SCORE_WINDOWS,
  });
  const [open, setOpen] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [grade, setGrade] = useState('');
  const [risk, setRisk] = useState('');
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [comparing, setComparing] = useState(false);
  const resource = useReviewResource(`entity:PurchaseOrder:scorecards:${days}`, (signal) =>
    fetchVendorScorecards(Number(days), signal),
  );
  const scorecards = resource.data;
  const summary = scorecards?.summary;
  const refreshError = resource.lastError ?? resource.error;
  const matches = matchTerms(query);
  const visible = (scorecards?.suppliers ?? []).filter(
    (card) =>
      matches(card.name, card.code) &&
      (!grade || (grade === 'none' ? !card.grade : card.grade === grade)) &&
      (!risk || (risk === 'overdue' ? card.overdue_orders > 0 : card.thin)),
  );
  const openCard = visible.find((card) => card.supplier_id === open);
  const selected = (scorecards?.suppliers ?? []).filter((card) =>
    picked.includes(card.supplier_id),
  );
  const money = (value: number) => formatMoney(value, currency);

  const columns: readonly DataTableColumn<VendorScorecard>[] = [
    {
      key: 'compare',
      header: 'Compare',
      render: (card) => (
        <input
          type="checkbox"
          className="erp-check accent-[var(--eh)]"
          aria-label={`Compare ${displayName(card)}`}
          checked={picked.includes(card.supplier_id)}
          disabled={selected.length >= 2 && !picked.includes(card.supplier_id)}
          onClick={(event) => event.stopPropagation()}
          onKeyDown={(event) => event.stopPropagation()}
          onChange={(event) =>
            setPicked(
              event.target.checked
                ? [...selected.map(cardKey), card.supplier_id]
                : picked.filter((id) => id !== card.supplier_id),
            )
          }
        />
      ),
    },
    {
      key: 'supplier',
      header: 'Supplier',
      render: (card) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">{nameOf(card)}</span>
          <span className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[card.code, `${formatCount(card.orders)} ${card.orders === 1 ? 'order' : 'orders'}`]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
      ),
    },
    {
      key: 'score',
      header: 'Score',
      render: (card) => {
        const copy = gradeCopy(card);
        return (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            <Chip tone={copy.tone} icon={null}>
              {copy.label}
            </Chip>
            {card.thin && <span className={cn(chromeText.xs, 'text-ink3')}>Few orders due</span>}
          </span>
        );
      },
    },
    {
      key: 'on_time',
      header: 'On time',
      align: 'right',
      render: (card) => <Rate value={card.on_time_rate} />,
    },
    {
      key: 'in_full',
      header: 'In full',
      align: 'right',
      render: (card) => <Rate value={card.in_full_rate} />,
    },
    {
      key: 'price',
      header: 'Price within tolerance',
      align: 'right',
      render: (card) => <Rate value={card.price_rate} />,
    },
    {
      key: 'quality',
      header: 'Quality',
      align: 'right',
      render: (card) => <Rate value={card.quality_rate} />,
    },
    {
      key: 'spend',
      header: 'Ordered',
      align: 'right',
      render: (card) => <span className="erp-num">{money(card.spend)}</span>,
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={AwardIcon}
      eyebrow="Purchasing"
      title="Supplier scorecards"
      description="How each supplier delivered, billed and passed inspection."
      actions={<RefreshButton loading={resource.loading} onClick={resource.reload} />}
    >
      <ErpStack>
        <ErpToolbar
          label="Window"
          start={
            <Segments
              label="Look back over"
              value={days}
              onChange={(value) => {
                setDays(value);
                setOpen(null);
                setPicked([]);
                setComparing(false);
              }}
              options={SCORE_WINDOWS.map((value) => ({ value, label: windowLabel(value) }))}
            />
          }
        />
        {resource.error !== null && !scorecards && (
          <LoadFailed
            title="Could not score the suppliers"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {refreshError && scorecards && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not refresh ({refreshError}). These are the figures from before.
          </p>
        )}
        {(scorecards || resource.loading) && (
          <KpiRow label="Scorecard summary">
            {summary ? (
              <>
                <StatTile
                  label="Suppliers scored"
                  value={formatCount(summary.scored)}
                  hint={`Of ${formatCount(summary.suppliers)} with an order or a receipt`}
                  icon={AwardIcon}
                />
                <StatTile
                  label="Grade D"
                  value={formatCount(summary.grades.D ?? 0)}
                  hint="Scoring under 60"
                  tone={summary.grades.D ? 'bad' : 'good'}
                  icon={ShieldAlertIcon}
                />
                <StatTile
                  label="Orders overdue"
                  value={formatCount(summary.overdue_orders)}
                  hint="Past the promised day, still short"
                  tone={summary.overdue_orders ? 'warn' : 'neutral'}
                  icon={HourglassIcon}
                />
                <StatTile
                  label="Ordered"
                  value={money(summary.spend)}
                  hint={scorecards ? `Since ${dayLongLabel(scorecards.from)}` : undefined}
                  icon={WalletIcon}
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
        {scorecards && (
          <ErpPanel title="Suppliers" collapsible={false}>
            <ErpToolbar
              label="Filter suppliers"
              start={
                <>
                  <SearchField
                    label="Search suppliers"
                    placeholder="Supplier name or code"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-full max-w-xs"
                    slashFocus
                  />
                  <select
                    aria-label="Grade"
                    value={grade}
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    onChange={(event) => setGrade(event.target.value)}
                  >
                    <option value="">All grades</option>
                    {['A', 'B', 'C', 'D'].map((value) => (
                      <option key={value} value={value}>
                        Grade {value}
                      </option>
                    ))}
                    <option value="none">Unscored</option>
                  </select>
                  <select
                    aria-label="Supplier risk"
                    value={risk}
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    onChange={(event) => setRisk(event.target.value)}
                  >
                    <option value="">All suppliers</option>
                    <option value="overdue">Overdue orders</option>
                    <option value="thin">Few orders due</option>
                  </select>
                  <span className={cn(chromeText.sm, 'text-ink3')}>
                    {visible.length} of {scorecards.suppliers.length} loaded
                  </span>
                </>
              }
              end={
                <>
                  {selected.length > 0 && (
                    <Btn size="sm" variant="quiet" onClick={() => setPicked([])}>
                      Clear selection
                    </Btn>
                  )}
                  <Btn
                    size="sm"
                    variant="quiet"
                    disabled={selected.length !== 2}
                    onClick={() => setComparing(true)}
                  >
                    Compare suppliers ({selected.length}/2)
                  </Btn>
                </>
              }
            />
            <DataTable
              label="Suppliers, the lowest score first"
              columns={columns}
              rows={visible}
              rowKey={cardKey}
              onRowActivate={(card) => setOpen(card.supplier_id)}
              activeKey={open ?? undefined}
              empty={
                scorecards.suppliers.length > 0
                  ? noMatchesEmpty({
                      title: 'No matching suppliers',
                      hint: 'Try another supplier, grade or risk filter.',
                      onClear: () => {
                        setQuery('');
                        setGrade('');
                        setRisk('');
                      },
                    })
                  : {
                      icon: <CircleCheckIcon />,
                      title: 'No supplier to score',
                      hint: 'No purchase order was sent, and nothing was received, in this window.',
                    }
              }
            />
            <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
              {scorecards.truncated ? 'Showing the suppliers that most need a look. ' : ''}
              {weightsNote(scorecards.weights)} Price includes a 1% allowance above the ordered
              price.
            </p>
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
        size="xl"
        open={comparing && selected.length === 2}
        onClose={() => setComparing(false)}
        title="Compare suppliers"
      >
        {scorecards && selected.length === 2 && (
          <Comparison cards={selected} weights={scorecards.weights} money={money} />
        )}
      </Sheet>
      <Sheet
        size="lg"
        open={openCard !== undefined}
        onClose={() => setOpen(null)}
        title={openCard ? nameOf(openCard) : ''}
        subtitle={openCard ? gradeCopy(openCard).label : undefined}
      >
        {openCard && (
          <div className="flex flex-col gap-3 p-4">
            {cardNotes(openCard).map((note) => (
              <p key={note} className={cn(chromeText.sm, 'm-0 text-ink')}>
                {note}
              </p>
            ))}
            <dl className="m-0">
              <Fact label="Orders placed" value={formatCount(openCard.orders)} />
              <Fact label="Ordered" value={money(openCard.spend)} />
              <Fact label="Orders due in the window" value={formatCount(openCard.orders_due)} />
              <Fact
                label="Units received by the promised day"
                value={rateText(openCard.on_time_rate)}
              />
              <Fact label="Units received in full" value={rateText(openCard.in_full_rate)} />
              <Fact label="Order to receipt" value={daysText(openCard.lead_time_days)} />
              <Fact
                label="Still owed on overdue orders"
                value={
                  openCard.overdue_orders ? formatDecimal(openCard.overdue_quantity, 4) : 'Nothing'
                }
              />
              <Fact label="Bill lines compared" value={formatCount(openCard.billed_lines)} />
              <Fact label="Price within tolerance" value={rateText(openCard.price_rate)} />
              <Fact label="Receipts" value={formatCount(openCard.receipts)} />
              <Fact label="Receipts without a problem" value={rateText(openCard.quality_rate)} />
            </dl>
            {openCard.name && can('vendor:view') && (
              <ButtonLink variant="quiet" to={supplierPath(openCard.supplier_id)}>
                Open the supplier
              </ButtonLink>
            )}
          </div>
        )}
      </Sheet>
    </ErpPage>
  );
}
