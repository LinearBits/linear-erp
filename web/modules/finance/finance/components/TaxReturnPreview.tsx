import { FileSpreadsheetIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { isIsoDay } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { rangeTitle } from '../lib/periods';
import { num } from '../lib/statements';
import { PanelSkeleton } from './ReportParts';
import { statementPayload } from './useStatement';

/** `getTaxSummary`: the ledger's tax for a window, broken down by source document. */
interface TaxSummary {
  readonly output_tax_collected?: number;
  readonly input_tax_paid?: number;
  readonly net_tax_liability?: number;
  readonly effective_tax_rate?: string;
  readonly invoice_tax_collected?: number;
  readonly invoice_tax_paid?: number;
  readonly credit_note_tax?: number;
  readonly deposit_tax?: number;
  readonly other_output_tax?: number;
  readonly other_input_tax?: number;
  readonly taxable_sales?: number;
  readonly exempt_sales?: number;
  readonly taxable_purchases?: number;
  readonly exempt_purchases?: number;
  readonly sales_invoice_count?: number;
  readonly purchase_invoice_count?: number;
  readonly credit_note_count?: number;
}

type Row = readonly [
  label: string,
  value: number,
  detail?: string | undefined,
  strong?: boolean | undefined,
];

/**
 * What a return for a period will hold, read live from the ledger before it is
 * generated: output tax by source, input tax, what is due, and the sales and
 * purchases behind them. It renders bare, for a panel or an inspector to frame.
 */
export function TaxReturnPreview({ from, to }: { readonly from: string; readonly to: string }) {
  const valid = isIsoDay(from) && isIsoDay(to) && from <= to;
  const summary = useReviewResource<TaxSummary>(
    valid ? `fn:getTaxSummary:${from}:${to}` : null,
    (signal) => callErpFunction<TaxSummary>('getTaxSummary', statementPayload(from, to), signal),
  );
  const currency = useErpCurrency();
  const s = summary.error ? undefined : summary.data;
  const money = (value: number) => formatMoney(value, currency);
  const net = num(s?.net_tax_liability);

  const sections: readonly { readonly title: string; readonly rows: readonly Row[] }[] = s
    ? [
        {
          title: 'Output tax',
          rows: [
            [
              'On sales and invoices',
              num(s.invoice_tax_collected),
              countOf(num(s.sales_invoice_count), 'invoice'),
            ],
            [
              'Given back on credit notes',
              -num(s.credit_note_tax) || 0,
              countOf(num(s.credit_note_count), 'credit note'),
            ],
            ...(num(s.deposit_tax)
              ? ([['On deposits not invoiced yet', num(s.deposit_tax)]] as const)
              : []),
            ['Other journals', num(s.other_output_tax)],
            ['Output tax', num(s.output_tax_collected), undefined, true],
          ],
        },
        {
          title: 'Input tax',
          rows: [
            [
              'On bills and expenses',
              num(s.invoice_tax_paid),
              countOf(num(s.purchase_invoice_count), 'bill'),
            ],
            ['Other journals', num(s.other_input_tax)],
            ['Input tax', num(s.input_tax_paid), undefined, true],
          ],
        },
        {
          title: 'Sales and purchases',
          rows: [
            ['Taxable sales', num(s.taxable_sales)],
            ['Exempt sales', num(s.exempt_sales)],
            ['Taxable purchases', num(s.taxable_purchases)],
            ['Exempt purchases', num(s.exempt_purchases)],
          ],
        },
      ]
    : [];

  if (valid && !s && !summary.error) {
    return <PanelSkeleton label="Reading the ledger" lines={6} />;
  }
  return (
    <div className="p-[var(--erp-panel-pad,0.75rem)]">
      {!valid ? (
        <EmptyState
          className="py-4"
          icon={<FileSpreadsheetIcon />}
          title="Pick a period to preview its return."
          hint="Choose a start date on or before the end date."
        />
      ) : summary.error && !s ? (
        <LoadFailed
          bare
          title="Could not preview the return"
          error={summary.error}
          onRetry={summary.reload}
        />
      ) : !s ? null : (
        <ErpStack tight aria-live="polite">
          <div className="rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] px-3 py-2">
            <p className={cn(chromeText.xs, 'text-ink3')}>{rangeTitle(from, to)}</p>
            <p
              className={cn(
                'text-[length:var(--fs-xl)] font-semibold tabular-nums',
                net < 0 ? 'text-good' : 'text-ink',
              )}
            >
              {money(Math.abs(net))}
            </p>
            <p className={cn(chromeText.xs, 'text-ink2')}>
              {net < 0
                ? 'to reclaim: input tax is more than output tax'
                : 'due to the tax authority'}
              {num(s.effective_tax_rate) > 0 ? ` · effective rate ${s.effective_tax_rate}%` : ''}
            </p>
          </div>
          {sections.map((section) => (
            <section key={section.title} aria-label={section.title}>
              <h3
                className={cn(
                  chromeText.xs,
                  'm-0 mb-0.5 font-semibold uppercase tracking-wide text-ink3',
                )}
              >
                {section.title}
              </h3>
              <dl className={cn(chromeText.sm, 'm-0 flex flex-col gap-0.5')}>
                {section.rows.map(([label, value, detail, strong]) => (
                  <div
                    key={label}
                    className={cn(
                      'flex items-baseline justify-between gap-2',
                      strong && 'border-t border-edge pt-0.5 font-semibold',
                    )}
                  >
                    <dt className="min-w-0 truncate text-ink2">
                      {label}
                      {detail && (
                        <span className={cn(chromeText.xs, 'ms-1.5 text-ink3')}>{detail}</span>
                      )}
                    </dt>
                    <dd className="erp-num m-0 text-ink">{money(value)}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </ErpStack>
      )}
    </div>
  );
}
