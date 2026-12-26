import { useState } from 'react';
import {
  AwardIcon,
  CircleCheckIcon,
  HourglassIcon,
  ShieldAlertIcon,
  WalletIcon,
} from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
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
  windowLabel,
  type ScoreWindow,
  type VendorScorecard,
} from '../lib/vendorScorecards';

const cardKey = (card: VendorScorecard) => card.supplier_id;
const nameOf = (card: VendorScorecard) => card.name || 'Unnamed supplier';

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
  const resource = useErpResource(`entity:PurchaseOrder:scorecards:${days}`, (signal) =>
    fetchVendorScorecards(Number(days), signal),
  );
  const scorecards = resource.data;
  const summary = scorecards?.summary;
  const openCard = scorecards?.suppliers.find((card) => card.supplier_id === open);
  const money = (value: number) => formatMoney(value, currency);

  const columns: readonly DataTableColumn<VendorScorecard>[] = [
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
      header: 'At ordered price',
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
              onChange={setDays}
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
        {resource.error !== null && scorecards && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not refresh ({resource.error}). These are the figures from before.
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
            <DataTable
              label="Suppliers, the lowest score first"
              columns={columns}
              rows={scorecards.suppliers}
              rowKey={cardKey}
              onRowActivate={(card) => setOpen(card.supplier_id)}
              activeKey={open ?? undefined}
              empty={{
                icon: <CircleCheckIcon />,
                title: 'No supplier to score',
                hint: 'No purchase order was sent, and nothing was received, in this window.',
              }}
            />
            <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
              {scorecards.truncated ? 'Showing the suppliers that most need a look. ' : ''}
              {weightsNote(scorecards.weights)}
            </p>
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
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
              <Fact label="Received by the promised day" value={rateText(openCard.on_time_rate)} />
              <Fact label="Received in full" value={rateText(openCard.in_full_rate)} />
              <Fact label="Order to receipt" value={daysText(openCard.lead_time_days)} />
              <Fact
                label="Still owed on overdue orders"
                value={
                  openCard.overdue_orders ? formatQuantity(openCard.overdue_quantity) : 'Nothing'
                }
              />
              <Fact label="Billed at the ordered price" value={rateText(openCard.price_rate)} />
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
