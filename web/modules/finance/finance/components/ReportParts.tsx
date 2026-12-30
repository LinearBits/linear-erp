import { Chip, cn, SkeletonText } from '@linearbits/sdk/ui';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { currencyMinorUnits } from '@erp/kit/format';
import type { SchedulableReport } from '@erp/kit/reportSchedules';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { statementCsv, type StatementLine } from '../lib/statementLines';

/** Cell padding for the finance screens' own tables; it follows the view density. */
export const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
/** A column heading of those tables. */
export const HEAD_CELL = 'px-[var(--erp-cell-x,0.625rem)] py-1.5 font-medium';
/** A heading over a figures column, aligned with its figures. */
export const NUM_HEAD = cn(HEAD_CELL, 'erp-num');

/**
 * Whether a statement's two sides agree: "Balanced", or how far out it is when
 * the difference is given ("Out by …"), else "Out of balance".
 */
export function BalanceChip({
  balanced,
  outBy,
}: {
  readonly balanced: boolean;
  /** The formatted difference, when the screen shows it. */
  readonly outBy?: string | undefined;
}) {
  return balanced ? (
    <Chip tone="good" icon={null}>
      Balanced
    </Chip>
  ) : (
    <Chip tone="bad" icon={null}>
      {outBy ? `Out by ${outBy}` : 'Out of balance'}
    </Chip>
  );
}

/** A panel's placeholder lines while its data loads (announced as `label`). */
export function PanelSkeleton({
  label,
  lines = 3,
  className,
}: {
  readonly label: string;
  readonly lines?: number | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <div
      role="status"
      aria-label={label}
      className={cn('p-[var(--erp-panel-pad,0.75rem)]', className)}
    >
      <SkeletonText lines={lines} />
    </div>
  );
}

/** A statement's header actions: its lines as CSV, sending it by email, and a reload of both periods. */
export function StatementActions({
  report,
  title,
  lines,
  currentHeader,
  previousHeader,
  showAmountChange,
  loading,
  onReload,
  updatedAt,
}: {
  readonly report: SchedulableReport;
  readonly title: string;
  readonly lines: readonly StatementLine[];
  readonly currentHeader: string;
  readonly previousHeader?: string | undefined;
  readonly showAmountChange?: boolean | undefined;
  readonly loading: boolean;
  readonly onReload: () => void;
  /** When each read on screen last succeeded (epoch ms): "Updated" shows the oldest. */
  readonly updatedAt: readonly (number | null | undefined)[];
}) {
  const decimals = currencyMinorUnits(useErpCurrency());
  const csv = () =>
    statementCsv(
      lines,
      { current: currentHeader, previous: previousHeader, showAmountChange },
      decimals,
    );
  return (
    <>
      <ReportCsvButton
        title={title}
        header={csv().header}
        rows={() => csv().rows}
        disabled={lines.length === 0}
      />
      <ScheduleReportLink report={report} />
      <RefreshButton loading={loading} onClick={onReload} updatedAt={updatedAt} />
    </>
  );
}
