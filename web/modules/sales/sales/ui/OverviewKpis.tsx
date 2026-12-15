import { AlarmClock, FileText, KanbanSquare, ReceiptText, Target, Wallet } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip } from '@erp/components/CommerceBlocks';
import { percent } from '../lib/format';

/** The overview's headline figures, read by the page from its loads. */
interface SalesFigures {
  readonly pipelineValue: number;
  readonly openQuotes: number;
  readonly openOrders: number;
  /** More open documents exist than were read. */
  readonly sampledPipeline: boolean;
  readonly billedTotal: number;
  readonly billedInvoices: number;
  /** Invoices read for the window (the average's divisor). */
  readonly billedRead: number;
  readonly billedSpark: readonly number[] | undefined;
  readonly outstanding: number;
  readonly unpaidInvoices: number;
  readonly unpaidSampled: boolean;
  readonly overdueTotal: number;
  readonly overdueCount: number;
  readonly win: number | null;
  readonly won: number;
  readonly lost: number;
}

/** The tiles on top of the sales overview, each shown only to those who may open its list. */
export function SalesKpis({
  figures: f,
  windowLabel,
  money,
  quotesOn,
  ordersOn,
  invoicesOn,
  busy,
}: {
  readonly figures: SalesFigures;
  readonly windowLabel: string;
  readonly money: (value: number) => string;
  readonly quotesOn: boolean;
  readonly ordersOn: boolean;
  readonly invoicesOn: boolean;
  readonly busy: boolean;
}) {
  const invoices = erpModulePath('sales', 'invoices');
  return (
    <KpiStrip label="Sales figures" busy={busy}>
      {(quotesOn || ordersOn) && (
        <StatTile
          label="Open pipeline"
          value={money(f.pipelineValue)}
          hint={`${countOf(f.openQuotes, 'quote')} · ${countOf(f.openOrders, 'order')} open${f.sampledPipeline ? ' · latest 200 each' : ''}`}
          icon={KanbanSquare}
          to={erpModulePath('sales', 'pipeline')}
        />
      )}
      {invoicesOn && (
        <StatTile
          label="Invoiced"
          value={money(f.billedTotal)}
          hint={`${countOf(f.billedInvoices, 'invoice')} · ${windowLabel}`}
          icon={ReceiptText}
          tone="good"
          spark={f.billedSpark}
          to={invoices}
        />
      )}
      {invoicesOn && (
        <StatTile
          label="Still owed"
          value={money(f.outstanding)}
          hint={`${countOf(f.unpaidInvoices, 'unpaid invoice')}${f.unpaidSampled ? ' · oldest 200' : ''}`}
          icon={Wallet}
          tone={f.outstanding > 0 ? 'warn' : 'neutral'}
          to={`${invoices}?status=sent`}
        />
      )}
      {invoicesOn && (
        <StatTile
          label="Past due"
          value={money(f.overdueTotal)}
          hint={`${countOf(f.overdueCount, 'invoice')} late`}
          icon={AlarmClock}
          tone={f.overdueTotal > 0 ? 'bad' : 'good'}
          to={erpModulePath('finance', 'ar-aging')}
        />
      )}
      {quotesOn && (
        <StatTile
          label="Win rate"
          value={percent(f.win)}
          hint={`${formatCount(f.won)} won · ${formatCount(f.lost)} lost`}
          icon={Target}
          to={`${erpModulePath('sales', 'quotations')}?status=accepted`}
        />
      )}
      {invoicesOn && (
        <StatTile
          label="Average invoice"
          value={money(f.billedRead ? f.billedTotal / f.billedRead : 0)}
          hint={windowLabel}
          icon={FileText}
        />
      )}
    </KpiStrip>
  );
}
