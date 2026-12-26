import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { BanknoteIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, isoDayOf, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import {
  KpiStripSkeleton,
  LoadFailed as InlineLoadFailed,
  SeeAll,
  StatusChip,
} from '@erp/components/CommerceBlocks';
import { employeeListLink } from '../../lib/links';
import { yearPayTotals } from '../../lib/payslips';
import { num, text } from '../../lib/raw';
import { optionOf, PAYSLIP_STATUS } from '../../lib/statuses';
import { useEmployeeRecords } from '../../lib/profileData';
import { LoansSection } from './LoansSection';
import { ShowingNote } from './ShowingNote';

const PAYSLIP_FIELDS = [
  'id',
  'period_start',
  'period_end',
  'gross_pay',
  'total_deductions',
  'tax_amount',
  'net_pay',
  'status',
  'currency',
  'payroll_run_id',
];

// Enough for a year of weekly pay (53 periods) with a few re-runs beside it.
const PAYSLIP_READ = 60;

export function usePayslips(employeeId: string, enabled: boolean) {
  return useEmployeeRecords(
    'Payslip',
    employeeId,
    PAYSLIP_FIELDS,
    '-period_end',
    enabled,
    PAYSLIP_READ,
  );
}

/** The profile's Pay tab: this year's totals and every payslip. */
export function PaySection({
  employeeId,
  currency,
}: {
  readonly employeeId: string;
  readonly currency: string | undefined;
}) {
  const navigate = useNavigate();
  const can = useErpCan();
  const payslips = usePayslips(employeeId, true);
  const year = localIsoDay().slice(0, 4);
  const rows = useMemo(() => payslips.data?.items ?? [], [payslips.data]);
  const money = (r: ErpRecord, key: string) =>
    formatMoney(num(r[key]), text(r['currency']) || currency);
  const { totals, nets } = useMemo(() => {
    return {
      totals: yearPayTotals(rows, year, PAYSLIP_READ),
      nets: rows
        .filter((r) => r['status'] !== 'cancelled')
        .reverse()
        .map((r) => num(r['net_pay'])),
    };
  }, [rows, year]);

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'period',
      header: 'Period',
      render: (r) =>
        dayRangeLabel(isoDayOf(r['period_start']) ?? '', isoDayOf(r['period_end']) ?? '') || '—',
    },
    { key: 'gross', header: 'Gross', align: 'right', render: (r) => money(r, 'gross_pay') },
    { key: 'tax', header: 'Tax', align: 'right', render: (r) => money(r, 'tax_amount') },
    {
      key: 'ded',
      header: 'Deductions',
      align: 'right',
      render: (r) => money(r, 'total_deductions'),
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      render: (r) => <span className="font-semibold text-ink">{money(r, 'net_pay')}</span>,
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={optionOf(PAYSLIP_STATUS, r['status'])} />,
    },
  ];

  return (
    <ErpStack>
      {!payslips.data && !payslips.error && <KpiStripSkeleton count={3} />}
      {payslips.data && (
        <KpiRow label={`Pay in ${year}`} busy={payslips.loading}>
          <StatTile
            label={`Gross ${year}`}
            value={formatMoney(totals.gross, currency)}
            hint={
              totals.partial
                ? `From the latest ${countOf(PAYSLIP_READ, 'payslip')}`
                : countOf(totals.issued, 'issued payslip')
            }
            icon={BanknoteIcon}
          />
          <StatTile label={`Tax ${year}`} value={formatMoney(totals.tax, currency)} />
          <StatTile
            label={`Net ${year}`}
            value={formatMoney(totals.net, currency)}
            spark={nets.length > 1 ? nets : undefined}
            tone="good"
          />
        </KpiRow>
      )}
      <ErpSection
        title="Payslips"
        description="The latest payslips, newest first; open one for the full slip."
        count={payslips.data ? rows.length : undefined}
        stack="tight"
        actions={
          <>
            <SeeAll to={employeeListLink('payroll', 'salary-assignments', employeeId)}>
              Salary assignments
            </SeeAll>
            <SeeAll to={employeeListLink('payroll', 'payslips', employeeId)}>All payslips</SeeAll>
          </>
        }
      >
        {payslips.error && !payslips.data ? (
          <LoadFailed
            title="Could not load payslips."
            error={payslips.error}
            onRetry={payslips.reload}
            bare
          />
        ) : (
          <>
            {payslips.error && (
              <InlineLoadFailed
                quiet
                what="payslips"
                error={payslips.error}
                onRetry={payslips.reload}
                className="m-[var(--erp-panel-pad,0.75rem)] mb-0"
              />
            )}
            <DataTable
              label="Payslips"
              rows={rows}
              rowKey={(r, i) => String(r.id ?? i)}
              loading={payslips.loading && !payslips.data}
              failed={Boolean(payslips.error)}
              onRowActivate={(r) =>
                void navigate(
                  `${erpModulePath('payroll', 'payslip')}?id=${encodeURIComponent(String(r.id ?? ''))}`,
                )
              }
              empty={{
                icon: <BanknoteIcon />,
                title: 'No payslips yet',
                hint: 'Payslips appear once a payroll run includes this employee.',
              }}
              columns={columns}
            />
            {payslips.data && (
              <ShowingNote
                shown={rows.length}
                total={payslips.data.total}
                one="payslip"
                className="px-[var(--erp-panel-pad,0.75rem)] pb-2"
              />
            )}
          </>
        )}
      </ErpSection>
      {can('payroll_runs:view') && <LoansSection employeeId={employeeId} currency={currency} />}
    </ErpStack>
  );
}
