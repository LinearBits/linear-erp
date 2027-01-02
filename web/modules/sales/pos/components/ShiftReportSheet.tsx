import { useMemo, useState } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDateTime, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { PrintHtmlPreview } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { currencyDecimals } from '../lib/checkout';
import { ledgerStanding } from '../lib/endOfDay';
import { errorText } from '../lib/errors';
import { EscPosBuilder } from '../lib/hardware/escpos';
import { printerManager } from '../lib/hardware/printerManager';
import { loadPages } from '../lib/loadPages';
import { fetchTillSummary } from '../lib/posApi';
import { paymentLabel } from '../lib/tender';
import { tillLabel } from './TillSheetParts';

/** A recorded amount, or null when the field is absent or unreadable (never a made-up 0). */
function amountOf(value: unknown): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value !== 'string' || value.trim() === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

/** What a blind close keeps from this closer reads as this, never as a zero amount. */
const HIDDEN = 'Hidden';

function escHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) =>
    c === '&' ? '&amp;' : c === '<' ? '&lt;' : c === '>' ? '&gt;' : c === '"' ? '&quot;' : '&#39;',
  );
}

function Row({
  label,
  value,
  strong = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly strong?: boolean;
}) {
  return (
    <div className="contents">
      <dt className={strong ? 'font-semibold text-ink' : 'text-ink3'}>{label}</dt>
      <dd className={cn('erp-num m-0', strong ? 'font-semibold text-ink' : 'text-ink')}>{value}</dd>
    </div>
  );
}

function saleTipAmount(row: Record<string, unknown>): number {
  const direct = Number(row['tip_amount']);
  if (Number.isFinite(direct) && direct !== 0) return direct;
  const details =
    (row['payment_details'] as Record<string, unknown> | undefined) ??
    ((row['raw_payload'] as Record<string, unknown> | undefined)?.['payment_details'] as
      | Record<string, unknown>
      | undefined);
  const nested = Number(details?.['tip_amount']);
  return Number.isFinite(nested) ? nested : 0;
}

interface Taking {
  readonly label: string;
  readonly amount: number;
}

const largestFirst = (rows: readonly Taking[]) =>
  rows
    .filter((row) => row.amount !== 0)
    .toSorted((a, b) => b.amount - a.amount || a.label.localeCompare(b.label));

/**
 * Mid-shift X-Report or closing Z-Report for one cashier session, supporting
 * browser printing and direct 58/80mm ESC/POS thermal printing.
 */
export function ShiftReportSheet({
  session,
  mode,
  currency,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly mode: 'x' | 'z';
  readonly currency?: string | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [printing, setPrinting] = useState(false);
  const sessionId = typeof session.id === 'string' ? session.id : '';
  const money = (n: number) => formatMoney(n, currency || undefined);
  const minus = (n: number) => (n > 0 ? `−${money(n)}` : money(0));
  const shown = (n: number | null) => (n === null ? HIDDEN : money(n));

  const report = useErpResource(
    sessionId ? `pos:shift-report:${sessionId}` : null,
    async (signal) => {
      const [summaryRes, salesRes, movesRes] = await Promise.allSettled([
        fetchTillSummary(sessionId, signal),
        loadPages(
          'Sale',
          {
            filter: { session_id: sessionId },
            fields: [
              'id',
              'status',
              'subtotal',
              'discount',
              'tax',
              'raw_payload',
              'total',
              'payment_method',
            ],
          },
          signal,
        ),
        listEntities('CashMovement', {
          filter: { session_id: sessionId },
          size: 200,
          fields: ['id', 'movement_type', 'amount', 'reason'],
          signal,
        }),
      ]);
      return {
        summary: summaryRes.status === 'fulfilled' ? summaryRes.value : null,
        sales: salesRes.status === 'fulfilled' ? salesRes.value.rows : [],
        movements: movesRes.status === 'fulfilled' ? movesRes.value.items : [],
        // A read that failed or stopped short would print its figures as if complete.
        incomplete:
          summaryRes.status === 'rejected' ||
          salesRes.status === 'rejected' ||
          (salesRes.status === 'fulfilled' && salesRes.value.capped),
      };
    },
  );

  const stats = useMemo(() => {
    const sales = report.data?.sales ?? [];
    const summary = report.data?.summary ?? null;
    let activeCount = 0;
    let voidCount = 0;
    let refundCount = 0;
    let grossSales = 0;
    let discounts = 0;
    let tax = 0;
    let tips = 0;
    let refunds = 0;
    const byMethod: Record<string, number> = {};
    for (const row of sales) {
      const standing = ledgerStanding(row);
      if (standing === 'voided') voidCount += 1;
      if (standing !== 'counted') continue;
      const status = String(row['status'] ?? '').toLowerCase();
      const total = Number(row['total']) || 0;
      if (status === 'refunded') {
        refundCount += 1;
        refunds += total;
      } else if (status === 'partially_refunded') {
        refundCount += 1;
      }
      activeCount += 1;
      grossSales += total;
      discounts += Number(row['discount']) || 0;
      tax += Number(row['tax']) || 0;
      tips += saleTipAmount(row);
      const m = String(row['payment_method'] ?? 'other').toLowerCase();
      byMethod[m] = (byMethod[m] ?? 0) + total;
    }
    const sessionRefunds = Number(session['total_refunds']);
    if (summary && summary.totalRefunds !== null) {
      refunds = summary.totalRefunds;
    } else if (Number.isFinite(sessionRefunds) && sessionRefunds > refunds) {
      refunds = sessionRefunds;
    }
    // A blind close keeps the takings from this closer: they are unknown here, not zero. With no
    // summary to say so, a session row read without its running totals is one read blind.
    const blind = summary
      ? summary.totalSales === null
      : !('total_sales' in session) && !('expected_balance' in session);
    const totalSales = summary?.totalSales ?? grossSales;
    const opening = summary?.openingBalance ?? (Number(session['opening_balance']) || 0);
    const cashIn = summary?.cashIn ?? 0;
    const cashOut = summary?.cashOut ?? 0;
    const expected = summary?.expectedCash ?? amountOf(session['expected_balance']);
    const counted = amountOf(session['closing_balance']);
    const variance =
      counted !== null && expected !== null
        ? counted - expected
        : typeof session['variance'] === 'number'
          ? session['variance']
          : null;
    return {
      blind,
      txCount: summary?.transactions ?? activeCount,
      voidCount,
      refundCount,
      grossSales: blind ? null : totalSales + discounts,
      discounts,
      tax: blind ? null : (summary?.totalTax ?? tax),
      tips,
      refunds: blind ? null : refunds,
      netSales: blind ? null : Math.max(0, totalSales - refunds),
      cashSales: blind ? null : (summary?.totalCash ?? byMethod['cash'] ?? 0),
      cardSales: blind ? null : (summary?.totalCard ?? byMethod['card'] ?? 0),
      /** The ways other than cash and card, each with what it took. */
      otherSales: [
        ...largestFirst(
          Object.entries((blind ? null : summary?.byTender) ?? {})
            .filter(([key]) => key !== 'cash' && key !== 'card')
            .map(([key, amount]) => ({ label: `${paymentLabel(key)} sales`, amount })),
        ),
        // Deposits and payments on account: the card machine counted them too.
        ...largestFirst(
          Object.entries((blind ? null : summary?.otherPayments) ?? {}).map(([key, amount]) => ({
            label: `${paymentLabel(key)} besides sales`,
            amount,
          })),
        ),
      ],
      opening,
      cashIn,
      cashOut,
      expected,
      counted,
      variance,
      lateSales: summary?.lateSales ?? null,
      lateReturns: summary?.lateReturns ?? null,
    };
  }, [report.data, session]);
  const afterClose: readonly (readonly [string, string])[] = [
    ...(stats.lateSales?.count
      ? ([
          [`Sales after the close (${stats.lateSales.count})`, money(stats.lateSales.total)],
        ] as const)
      : []),
    ...(stats.lateReturns?.count
      ? ([
          [
            `Returns after the close (${stats.lateReturns.count})`,
            `−${money(stats.lateReturns.total)}`,
          ],
        ] as const)
      : []),
  ];

  const incomplete = report.data?.incomplete === true || (!report.data && !!report.error);
  const title = mode === 'z' ? 'Z-Report · End of shift' : 'X-Report · Mid-shift snapshot';
  const [generatedAt] = useState(() => formatDateTime(new Date().toISOString()));
  const tillName = tillLabel(session) || sessionId;

  const printRowItems: readonly (readonly [string, string])[] = [
    ['Transactions', String(stats.txCount)],
    ['Gross sales', shown(stats.grossSales)],
    ['Discounts', money(stats.discounts)],
    ['Tax collected', shown(stats.tax)],
    ['Tips', money(stats.tips)],
    ['Refunds', shown(stats.refunds)],
    ['Net sales', shown(stats.netSales)],
    ['Opening float', money(stats.opening)],
    ['Cash sales', shown(stats.cashSales)],
    ['Card sales', shown(stats.cardSales)],
    ...stats.otherSales.map((sale) => [sale.label, money(sale.amount)] as const),
    ['Paid in', money(stats.cashIn)],
    ['Paid out', money(stats.cashOut)],
    ...(stats.expected !== null || stats.blind
      ? ([['Expected drawer', shown(stats.expected)]] as const)
      : []),
    ...(mode === 'z' && stats.counted !== null
      ? ([['Counted drawer', money(stats.counted)]] as const)
      : []),
    ...(mode === 'z' && stats.variance !== null
      ? ([['Variance', money(stats.variance)]] as const)
      : []),
    ...afterClose,
  ];
  const reportHtml =
    `<!doctype html><html><body style="font-family:system-ui,sans-serif;padding:20px;max-width:340px;margin:0 auto;color:#111;background:#fff">` +
    `<h2 style="margin:0 0 4px">${escHtml(title)}</h2>` +
    `<p style="margin:0 0 12px;color:#555;font-size:12px">${escHtml(tillName)} · ${escHtml(generatedAt)}</p>` +
    `<table style="width:100%;border-collapse:collapse;font-size:13px;border-top:1px solid #ccc;border-bottom:1px solid #ccc">${printRowItems
      .map(
        ([k, v]) =>
          `<tr><td style="padding:3px 0;color:#444">${escHtml(k)}</td><td style="padding:3px 0;text-align:right;font-variant-numeric:tabular-nums"><strong>${escHtml(v)}</strong></td></tr>`,
      )
      .join('')}</table>` +
    `</body></html>`;

  // ESC/POS prints one byte a character: the no-break space and currency
  // symbols Intl writes come out as stray glyphs and push the columns over.
  const plainMoney = (n: number | null) => {
    if (n === null) return HIDDEN;
    const text = money(n).replace(/[\u00a0\u202f]/g, ' ');
    return /^[\x20-\x7e]*$/.test(text)
      ? text
      : `${currency ?? ''} ${n.toFixed(currencyDecimals(currency))}`.trim();
  };

  const printThermal = async () => {
    setPrinting(true);
    try {
      const width = printerManager.paperColumns();
      const b = new EscPosBuilder({ dots: printerManager.paperDots() });
      b.align('center')
        .bold(true)
        .size('double')
        .line(mode === 'z' ? 'Z-REPORT' : 'X-REPORT')
        .size('normal')
        .bold(false)
        .line(tillLabel(session) || sessionId)
        .line(generatedAt)
        .align('left')
        .separator('-', width)
        .twoColumns('Transactions', String(stats.txCount), width)
        .twoColumns('Gross sales', plainMoney(stats.grossSales), width)
        .twoColumns('Discounts', plainMoney(stats.discounts), width)
        .twoColumns('Tax collected', plainMoney(stats.tax), width)
        .twoColumns('Tips', plainMoney(stats.tips), width)
        .twoColumns('Refunds', plainMoney(stats.refunds), width)
        .bold(true)
        .twoColumns('Net sales', plainMoney(stats.netSales), width)
        .bold(false)
        .separator('-', width)
        .twoColumns('Opening float', plainMoney(stats.opening), width)
        .twoColumns('Cash sales', plainMoney(stats.cashSales), width)
        .twoColumns('Card sales', plainMoney(stats.cardSales), width);
      for (const sale of stats.otherSales) b.twoColumns(sale.label, plainMoney(sale.amount), width);
      b.twoColumns('Paid in', plainMoney(stats.cashIn), width).twoColumns(
        'Paid out',
        plainMoney(stats.cashOut),
        width,
      );
      if (stats.expected !== null || stats.blind) {
        b.twoColumns('Expected drawer', plainMoney(stats.expected), width);
      }
      if (mode === 'z' && stats.counted !== null) {
        b.twoColumns('Counted drawer', plainMoney(stats.counted), width);
        if (stats.variance !== null) b.twoColumns('Variance', plainMoney(stats.variance), width);
      }
      if (afterClose.length > 0) {
        b.separator('-', width).line('Synced after the close (not above):');
        if (stats.lateSales?.count) {
          b.twoColumns(
            `Sales (${stats.lateSales.count})`,
            plainMoney(stats.lateSales.total),
            width,
          );
        }
        if (stats.lateReturns?.count) {
          b.twoColumns(
            `Returns (${stats.lateReturns.count})`,
            plainMoney(-stats.lateReturns.total),
            width,
          );
        }
      }
      b.separator('-', width).cut();
      await printerManager.sendRaw(b.build());
      toast.push(`${mode.toUpperCase()}-Report printed to thermal printer`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Thermal print failed.'), 'error');
    } finally {
      setPrinting(false);
    }
  };

  const printBrowser = () => {
    const win = window.open('', '_blank', 'width=440,height=680');
    if (!win) {
      toast.push('Allow pop-ups to print the shift report.', 'warn');
      return;
    }
    win.document.write(reportHtml);
    win.document.close();
    win.focus();
    win.print();
  };

  return (
    <Sheet
      open
      size="xl"
      onClose={onClose}
      title={title}
      subtitle={tillName}
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          <Btn
            variant="ghost"
            icon={<PrinterIcon className="size-3.5" />}
            disabled={incomplete}
            onClick={printBrowser}
          >
            Print
          </Btn>
          {printerManager.isConnected() && (
            <Btn
              variant="primary"
              icon={<PrinterIcon className="size-3.5" />}
              disabled={incomplete}
              loading={printing}
              onClick={() => void printThermal()}
            >
              Print thermal
            </Btn>
          )}
        </>
      }
    >
      {report.loading && !report.data ? (
        <Skeleton className="h-48 w-full" ariaLabel="Loading shift report" />
      ) : (
        <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div className="flex flex-col gap-4">
            {incomplete && (
              <ErpFormError>
                Part of this shift could not be read, so these figures are incomplete and the report
                cannot be printed.{' '}
                <Btn variant="quiet" onClick={report.reload}>
                  Read it again
                </Btn>
              </ErpFormError>
            )}
            <p className={cn(chromeText.xs, 'text-ink3')}>Generated {generatedAt}</p>
            <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5')}>
              <Row label="Completed sales" value={String(stats.txCount)} />
              {stats.voidCount > 0 && <Row label="Voided sales" value={String(stats.voidCount)} />}
              {stats.refundCount > 0 && (
                <Row label="Returns / refunds" value={String(stats.refundCount)} />
              )}
              <Row label="Gross sales" value={shown(stats.grossSales)} />
              <Row label="Discounts" value={minus(stats.discounts)} />
              <Row label="Tax collected" value={shown(stats.tax)} />
              {stats.tips > 0 && <Row label="Tips collected" value={money(stats.tips)} />}
              <Row label="Refunds" value={stats.refunds === null ? HIDDEN : minus(stats.refunds)} />
              <Row label="Net sales" value={shown(stats.netSales)} strong />
            </dl>
            <dl
              className={cn(
                chromeText.sm,
                'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 border-t border-edge pt-3',
              )}
            >
              <Row label="Opening float" value={money(stats.opening)} />
              <Row label="Cash sales" value={shown(stats.cashSales)} />
              <Row label="Card sales" value={shown(stats.cardSales)} />
              {stats.otherSales.map((sale) => (
                <Row key={sale.label} label={sale.label} value={money(sale.amount)} />
              ))}
              <Row label="Paid in" value={money(stats.cashIn)} />
              <Row label="Paid out" value={money(stats.cashOut)} />
              <Row
                label="Expected cash in drawer"
                value={stats.expected === null ? 'Blind close' : money(stats.expected)}
                strong
              />
              {mode === 'z' && stats.counted !== null && (
                <Row label="Counted cash" value={money(stats.counted)} strong />
              )}
              {mode === 'z' && stats.variance !== null && (
                <Row label="Variance" value={money(stats.variance)} strong />
              )}
            </dl>
            {afterClose.length > 0 && (
              <div className="flex flex-col gap-1.5 border-t border-edge pt-3">
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Offline sales and returns rung before the till was force-closed and synced after
                  it. They are not in the figures above or the drawer the close counted.
                </p>
                <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5')}>
                  {afterClose.map(([label, value]) => (
                    <Row key={label} label={label} value={value} />
                  ))}
                </dl>
              </div>
            )}
          </div>
          <PrintHtmlPreview
            title={`${mode.toUpperCase()}-Report print preview`}
            badge={printerManager.isConnected() ? 'Thermal / Browser' : 'Receipt copy'}
            html={reportHtml}
            maxWidth="24rem"
            hint={
              incomplete
                ? 'Printing is disabled until all figures load.'
                : 'Matches the printed shift report.'
            }
          />
        </div>
      )}
    </Sheet>
  );
}
