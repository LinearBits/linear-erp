import type { ComponentProps } from 'react';
import {
  AlarmClockIcon,
  FileTextIcon,
  KanbanSquareIcon,
  ReceiptTextIcon,
  TargetIcon,
  WalletIcon,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import type { ErpResource } from '@erp-platform/api/useErpResource';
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

type FigureRead = Pick<ErpResource<unknown>, 'data' | 'error'>;

function SalesFigure({
  reads,
  ...tile
}: ComponentProps<typeof StatTile> & { reads: readonly (FigureRead | false)[] }) {
  if (reads.some((read) => read && read.data === undefined && read.error)) {
    return <StatTile label={tile.label} icon={tile.icon} to={tile.to} value="Unavailable" />;
  }
  if (reads.some((read) => read && read.data === undefined)) return <StatTileSkeleton />;
  return <StatTile {...tile} />;
}

export function SalesKpis({
  figures: f,
  reads,
  windowLabel,
  money,
  quotesOn,
  ordersOn,
  invoicesOn,
  busy,
}: {
  readonly figures: SalesFigures;
  readonly reads: Record<'quotes' | 'orders' | 'billed' | 'unpaid', FigureRead>;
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
        <SalesFigure
          reads={[quotesOn && reads.quotes, ordersOn && reads.orders]}
          label="Open pipeline"
          value={money(f.pipelineValue)}
          hint={[
            quotesOn && `${countOf(f.openQuotes, 'quote')} open`,
            ordersOn && `${countOf(f.openOrders, 'order')} open`,
            f.sampledPipeline && 'Latest 200 each',
          ]
            .filter(Boolean)
            .join(' · ')}
          icon={KanbanSquareIcon}
          to={erpModulePath('sales', quotesOn ? 'pipeline' : 'orders')}
        />
      )}
      {invoicesOn && (
        <SalesFigure
          reads={[reads.billed]}
          label="Invoiced"
          value={money(f.billedTotal)}
          hint={`${countOf(f.billedInvoices, 'invoice')} · ${windowLabel}`}
          icon={ReceiptTextIcon}
          tone="good"
          spark={f.billedSpark}
          to={invoices}
        />
      )}
      {invoicesOn && (
        <SalesFigure
          reads={[reads.unpaid]}
          label="Still owed"
          value={money(f.outstanding)}
          hint={`${countOf(f.unpaidInvoices, 'unpaid invoice')}${f.unpaidSampled ? ' · oldest 200' : ''}`}
          icon={WalletIcon}
          tone={f.outstanding > 0 ? 'warn' : 'neutral'}
          to={`${invoices}?status=sent`}
        />
      )}
      {invoicesOn && (
        <SalesFigure
          reads={[reads.unpaid]}
          label="Past due"
          value={money(f.overdueTotal)}
          hint={`${countOf(f.overdueCount, 'invoice')} late`}
          icon={AlarmClockIcon}
          tone={f.overdueTotal > 0 ? 'bad' : 'good'}
          to={erpModulePath('finance', 'ar-aging')}
        />
      )}
      {quotesOn && (
        <SalesFigure
          reads={[reads.quotes]}
          label="Win rate"
          value={percent(f.win)}
          hint={`${formatCount(f.won)} won · ${formatCount(f.lost)} lost`}
          icon={TargetIcon}
          to={`${erpModulePath('sales', 'quotations')}?status=accepted`}
        />
      )}
      {invoicesOn && (
        <SalesFigure
          reads={[reads.billed]}
          label="Average invoice"
          value={f.billedRead ? money(f.billedTotal / f.billedRead) : '—'}
          hint={windowLabel}
          icon={FileTextIcon}
        />
      )}
    </KpiStrip>
  );
}
