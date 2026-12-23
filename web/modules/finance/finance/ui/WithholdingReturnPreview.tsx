import { FileSpreadsheetIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { isIsoDay } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { rangeTitle } from '../lib/periods';
import type { WithholdingReport } from '../lib/withholding';
import { PanelSkeleton } from './ReportParts';
import { statementPayload } from './useStatement';

/** The tax deducted from suppliers in the period of a withholding return, before it is generated. */
export function WithholdingReturnPreview({
  from,
  to,
}: {
  readonly from: string;
  readonly to: string;
}) {
  const valid = isIsoDay(from) && isIsoDay(to) && from <= to;
  const currency = useErpCurrency();
  const report = useErpResource<WithholdingReport>(
    valid ? `fn:getWithholdingReport:supplier:${from}:${to}` : null,
    (signal) =>
      callErpFunction<WithholdingReport>(
        'getWithholdingReport',
        { side: 'supplier', ...statementPayload(from, to) },
        signal,
      ),
  );
  if (!valid) {
    return (
      <EmptyState
        className="py-8"
        icon={<FileSpreadsheetIcon />}
        title="Pick a period"
        hint="The tax deducted in it shows here."
      />
    );
  }
  if (report.error && !report.data) {
    return (
      <LoadFailed
        bare
        title="Could not load the tax deducted"
        error={report.error}
        onRetry={report.reload}
      />
    );
  }
  if (!report.data) return <PanelSkeleton label="Loading the tax deducted" />;
  const { base, withheld, rows } = report.data;
  return (
    <div className="p-[var(--erp-panel-pad,0.75rem)]">
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{rangeTitle(from, to)}</p>
      <dl className="m-0 mt-2 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
        <dt className="text-ink2">Paid to suppliers, before VAT</dt>
        <dd className="erp-num m-0">{formatMoney(base, currency)}</dd>
        <dt className="font-medium">Tax deducted</dt>
        <dd className="erp-num m-0 font-medium">{formatMoney(withheld, currency)}</dd>
      </dl>
      <p className={cn(chromeText.xs, 'mb-0 mt-3 text-ink3')}>
        {`${countOf(rows.length, 'payment')}. Tax entered late into a period already filed is added to the return.`}
      </p>
    </div>
  );
}
