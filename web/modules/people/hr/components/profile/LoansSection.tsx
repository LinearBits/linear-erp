import { useNavigate } from 'react-router-dom';
import { HandCoinsIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { LoadFailed, SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { employeeListLink } from '../../lib/links';
import { num } from '../../lib/raw';
import { LOAN_STATUS, optionOf } from '../../lib/statuses';
import { useEmployeeRecords } from '../../lib/profileData';
import { ShowingNote } from './ShowingNote';

const LOAN_FIELDS = [
  'id',
  'kind',
  'principal',
  'outstanding',
  'installment_amount',
  'first_deduction_date',
  'status',
];
const LOAN_READ = 20;

/** The Pay tab's advances and loans; absent for an employee who never had one. */
export function LoansSection({
  employeeId,
  currency,
}: {
  readonly employeeId: string;
  readonly currency: string | undefined;
}) {
  const navigate = useNavigate();
  const loans = useEmployeeRecords(
    'EmployeeLoan',
    employeeId,
    LOAN_FIELDS,
    '-first_deduction_date',
    true,
    LOAN_READ,
  );
  const rows = loans.data?.items ?? [];
  if (!loans.error && rows.length === 0) return null;
  const money = (value: unknown) => formatMoney(num(value), currency);
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'kind',
      header: 'Type',
      render: (r) => (r['kind'] === 'loan' ? 'Loan' : 'Salary advance'),
    },
    {
      key: 'first',
      header: 'First deduction',
      render: (r) => dayMediumLabel(isoDayOf(r['first_deduction_date']) ?? '') || '—',
    },
    { key: 'amount', header: 'Amount', align: 'right', render: (r) => money(r['principal']) },
    {
      key: 'owed',
      header: 'Still owed',
      align: 'right',
      render: (r) => <span className="font-semibold text-ink">{money(r['outstanding'])}</span>,
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={optionOf(LOAN_STATUS, r['status'])} />,
    },
  ];
  return (
    <ErpSection
      title="Advances and loans"
      description="Money lent to them, and what is still owed."
      count={loans.data?.total}
      stack="tight"
      actions={
        <SeeAll to={employeeListLink('payroll', 'loans', employeeId)}>
          All advances and loans
        </SeeAll>
      }
    >
      {loans.error && (
        <LoadFailed
          quiet={rows.length > 0}
          what="advances and loans"
          error={loans.error}
          onRetry={loans.reload}
          className="m-[var(--erp-panel-pad,0.75rem)]"
        />
      )}
      {rows.length > 0 && (
        <DataTable
          label="Advances and loans"
          rows={rows}
          rowKey={(r, i) => String(r.id ?? i)}
          columns={columns}
          empty={{ icon: <HandCoinsIcon />, title: 'No advances or loans' }}
          onRowActivate={(r) =>
            void navigate(
              `${erpModulePath('payroll', 'loan')}?id=${encodeURIComponent(String(r.id ?? ''))}`,
            )
          }
        />
      )}
      {loans.data && (
        <ShowingNote
          shown={rows.length}
          total={loans.data.total}
          one="loan"
          className="px-[var(--erp-panel-pad,0.75rem)] pb-2"
        />
      )}
    </ErpSection>
  );
}
