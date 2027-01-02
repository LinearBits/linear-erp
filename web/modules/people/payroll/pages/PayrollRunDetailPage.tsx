import { useMemo, useRef, useState } from 'react';
import {
  BanknoteIcon,
  Building2Icon,
  CalculatorIcon,
  CircleDollarSignIcon,
  LandmarkIcon,
  ReceiptTextIcon,
  ScaleIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDate, formatMoney } from '@erp/kit/format';
import { collectPages } from '@erp/kit/collectPages';
import { callErpFunction, getEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { erpModulePath } from '@erp/erpPaths';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import type { DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton, SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { loadFailureKind } from '../lib/failure';
import { dayLabel, firstDay, periodLabel } from '../lib/labels';
import { REGISTER_PATH, RUN_PAYROLL_PATH, runDetailPath, RUNS_PATH } from '../lib/paths';
import { paymentLabel } from '../lib/payments';
import { readPayrollRegister } from '../lib/payrollRegister';
import { readBankFile, runEmployerCost, visibleRunPayslips } from '../lib/payslip';
import { num, text } from '../lib/values';
import { PAYROLL_RUN_ACTIONS, PAYROLL_RUN_TYPE, payrollRunStatusOption } from '../lib/runLifecycle';
import { MissingNumbers } from '../components/MissingNumbers';
import { BankFileSection } from '../components/BankFileSection';
import { DayStamp } from '../components/DayStamp';
import { PayRunSheet } from '../components/PayRunSheet';
import { RecordPicker } from '../components/RecordPicker';
import { RunPayments } from '../components/RunPayments';
import { RunPayslips } from '../components/RunPayslips';
import { RunSteps } from '../components/RunSteps';
import { SectionLoadFailed } from '../components/SectionLoadFailed';

const SLIP_FIELDS = [
  'id',
  'employee_id',
  'employee_name',
  'gross_pay',
  'total_deductions',
  'tax_amount',
  'net_pay',
  'status',
  'currency',
];
const PICK_FIELDS = [
  'id',
  'run_number',
  'period_start',
  'period_end',
  'employee_count',
  'total_net',
  'status',
  'currency',
];

/** No `?id=`: the latest runs to open. */
function PickRun() {
  const canRun = useErpCan()('payroll_runs:create');
  const currency = useErpCurrency();
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'run',
      header: 'Run',
      render: (r) => (
        <span className="font-medium text-ink">{String(r['run_number'] ?? '') || 'Run'}</span>
      ),
    },
    { key: 'period', header: 'Period', render: periodLabel },
    {
      key: 'employees',
      header: 'Employees',
      align: 'right',
      render: (r) => formatCount(num(r['employee_count'])),
    },
    {
      key: 'net',
      header: 'Net pay',
      align: 'right',
      render: (r) => formatMoney(num(r['total_net']), String(r['currency'] ?? '') || currency),
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={payrollRunStatusOption(r['status'])} />,
    },
  ];
  return (
    <RecordPicker
      icon={BanknoteIcon}
      title="Payroll run"
      description="One run in full: what it pays and withholds, its payslips, its bank file, and its next step."
      heading="Open a run"
      seeAll={{ to: RUNS_PATH, label: 'All runs' }}
      what="the runs"
      noun="run"
      tableLabel="Recent payroll runs"
      columns={columns}
      query={{ entity: 'PayrollRun', size: 12, sort: '-period_start', fields: PICK_FIELDS }}
      recordPath={runDetailPath}
      empty={{
        icon: <CalculatorIcon />,
        title: 'No payroll runs yet',
        hint: 'Calculate a pay period on Run payroll first.',
      }}
      firstVisit={
        canRun
          ? {
              title: 'Run your first payroll',
              description:
                'Calculate a pay period, then open its run here to see what it pays and withholds.',
              action: (
                <ButtonLink to={RUN_PAYROLL_PATH} variant="primary">
                  Run payroll
                </ButtonLink>
              ),
            }
          : undefined
      }
    />
  );
}

/**
 * `/erp/payroll/run-detail?id=…` (linear-erp `PayrollRunDetail`): a run's
 * totals, notes, payslips, payments and bank file, with its next lifecycle step.
 */
export default function PayrollRunDetailPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) return <PickRun />;
  return <RunDetail key={id} id={id} />;
}

function RunDetail({ id }: { readonly id: string }) {
  const can = useErpCan();
  const fallbackCurrency = useErpCurrency();
  const [showBank, setShowBank] = useState(false);
  const [bankFor, setBankFor] = useState('');
  /** The payment being recorded: its id, or null. */
  const [paying, setPaying] = useState<string | null>(null);

  const run = useReviewResource(`entity:PayrollRun:payroll-record:${id}`, (signal) =>
    getEntity('PayrollRun', id, signal),
  );
  const canSlips = can('payslips:view');
  const slips = useReviewResource(canSlips ? `entity:Payslip:payroll-run:${id}` : null, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Payslip', {
          filter: { payroll_run_id: id },
          fields: SLIP_FIELDS,
          page,
          size,
          signal,
        }),
      { maxPages: 10 },
    ),
  );

  const record = run.data;
  const status = text(record?.['status']);
  const runError = run.lastError ?? run.error;
  const current = !run.loading && !runError;
  // A run sent for approval is decided in the Approvals inbox: approving it here is refused.
  const chain = useReviewResource(
    status === 'calculated' ? `entity:ApprovalWorkflow:payroll-run:${id}` : null,
    async (signal) => {
      const page = await listEntities('ApprovalWorkflow', {
        size: 1,
        filter: { entity_type: 'payroll_run', entity_id: id, status: 'pending' },
        fields: ['id'],
        signal,
      });
      return page.items.length > 0;
    },
  );
  const chained = chain.data === true;
  const chainError = chain.lastError ?? chain.error;
  const steps = useMemo(
    () =>
      // Paying opens its own sheet here: who, how, and from which account.
      PAYROLL_RUN_ACTIONS.filter(
        (a) =>
          a.id !== 'pay' &&
          !((chained || chainError || chain.loading) && (a.id === 'submit' || a.id === 'approve')),
      ),
    [chained, chainError, chain.loading],
  );
  const currency = text(record?.['currency']) || fallbackCurrency;
  const money = (value: unknown) => formatMoney(num(value), currency);
  const payable =
    (status === 'approved' || status === 'partially_paid') && can('payroll_runs:edit');
  const bankable = payable || (status === 'paid' && can('payroll_runs:edit'));
  const bankFile = async (payment: string, signal: AbortSignal) =>
    readBankFile(
      await callErpFunction<unknown>(
        'getPayrollBankFile',
        { payroll_run_id: id, ...(payment ? { payment_id: payment } : {}) },
        signal,
      ),
    );
  const bank = useReviewResource(
    showBank && bankable ? `payroll:bank-file:${id}:${bankFor}` : null,
    (signal) => bankFile(bankFor, signal),
  );
  const unpaid = useReviewResource(
    paying && payable ? `payroll:bank-file:${id}:` : null,
    (signal) => bankFile('', signal),
  );
  const paidOut = status === 'partially_paid' || status === 'paid';
  const payments = useReviewResource(
    paidOut ? `entity:PayrollPayment:payroll-run:${id}` : null,
    (signal) =>
      listEntities('PayrollPayment', {
        filter: { payroll_run_id: id },
        sort: '-created_at',
        size: 100,
        signal,
      }),
  );

  // Who the returns will be missing a number for, said while it can be fixed.
  const register = useReviewResource(
    record &&
      can('employeecompensation:view') &&
      !['processing', 'error', 'cancelled'].includes(status)
      ? `payroll:register:run:${id}`
      : null,
    async (signal) =>
      readPayrollRegister(
        await callErpFunction<unknown>('getPayrollRegister', { payroll_run_id: id }, signal),
      ),
  );

  const live = useMemo(
    () => visibleRunPayslips(slips.data?.items ?? [], status),
    [slips.data, status],
  );
  const names = useMemo(
    () => new Map(live.map((slip) => [String(slip.id ?? ''), text(slip['employee_name'])])),
    [live],
  );
  const bankChoices = [
    { value: '', label: status === 'paid' ? 'Everyone paid by bank transfer' : 'Not paid yet' },
    ...(payments.data?.items ?? [])
      .filter((p) => p['kind'] === 'payment' && p['method'] === 'bank')
      .map((p) => ({ value: String(p.id ?? ''), label: paymentLabel(p, money) })),
  ];
  const notes = text(record?.['notes']);
  const approvedAt = record?.['approved_at'];
  const name = (record && String(record['run_number'] ?? '')) || 'Payroll run';
  // The month's regular run needs no label.
  const runType = PAYROLL_RUN_TYPE.find(
    (option) => option.value !== 'regular' && option.value === record?.['run_type'],
  );

  const refresh = () => {
    run.reload();
    chain.reload();
    slips.reload();
    bank.reload();
    if (paying && (!showBank || bankFor)) unpaid.reload();
    payments.reload();
    register.reload();
  };
  const bandRef = useRef<HTMLElement>(null);
  const landOnBand = useFocusRescue(bandRef);
  const afterStep = () => {
    landOnBand(bandRef);
    invalidateErpResources('entity:PayrollRun:');
    invalidateErpResources('entity:Payslip:');
    invalidateErpResources('entity:PayrollLiability:');
    invalidateErpResources('entity:PayrollPayItem:');
    invalidateErpResources('entity:PayrollPayment:');
    invalidateErpResources('entity:ApprovalWorkflow:');
    invalidateErpResources('payroll:');
  };
  usePageKeys({ r: { run: refresh, label: 'Refresh payroll run' } }, Boolean(record));

  return (
    <ErpPage
      icon={BanknoteIcon}
      eyebrow="Payroll run"
      title={record ? name : 'Payroll run'}
      description={
        record ? `${periodLabel(record)} · pays ${dayLabel(record['pay_date'])}` : undefined
      }
      actions={
        <>
          {payable && current && (
            <Btn size="sm" variant="primary" onClick={() => setPaying(crypto.randomUUID())}>
              {status === 'approved' ? 'Pay employees' : 'Pay the rest'}
            </Btn>
          )}
          {record && current && (
            <RunSteps
              record={record}
              actions={steps}
              resource="payroll_runs"
              onDone={afterStep}
              title={name}
            />
          )}
          <RefreshButton
            loading={
              run.loading ||
              slips.loading ||
              bank.loading ||
              unpaid.loading ||
              register.loading ||
              payments.loading ||
              chain.loading
            }
            onClick={refresh}
            updatedAt={canSlips ? [run.updatedAt, slips.updatedAt] : run.updatedAt}
          />
        </>
      }
    >
      {run.error && !record ? (
        <RecordLoadFailed noun="run" record={run} back={{ to: RUNS_PATH, label: 'All runs' }} />
      ) : !record ? (
        <ErpStack role="status" aria-label="Loading the run">
          <Skeleton className="h-14 w-full" />
          <KpiStripSkeleton essential count={6} />
          <Skeleton className="h-48 w-full" />
        </ErpStack>
      ) : (
        <ErpStack>
          <ArchivedRibbon record={record} />
          <SectionLoadFailed
            kind={loadFailureKind([{ data: run.data, error: runError }])}
            what="the latest run; the last one read is shown"
            error={runError}
            onRetry={run.reload}
          />
          {chainError && (
            <SectionLoadFailed
              kind="line"
              what="the approval status"
              error={chainError}
              onRetry={chain.reload}
            />
          )}
          <RecordAutomationBar entity="PayrollRun" recordLabel={name} record={record} />
          <section
            ref={bandRef}
            aria-label="Run"
            tabIndex={-1}
            className={cn(
              focusRing,
              'erp-band flex flex-wrap items-center gap-3 rounded-[var(--radius)] border px-3 py-2.5',
            )}
          >
            <span aria-hidden="true" className="erp-chip erp-chip--solid size-10">
              <BanknoteIcon className="size-5" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="flex flex-wrap items-center gap-2">
                <span className={cn(chromeText.title, 'truncate text-ink')}>{name}</span>
                <StatusChip option={payrollRunStatusOption(status)} />
                {runType && <StatusChip option={runType} />}
              </p>
              <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                {`Period ${periodLabel(record)} · pay date `}
                <DayStamp day={firstDay(record['pay_date'])} />
                {record['accrual_date']
                  ? ` · cost booked on ${dayLabel(record['accrual_date'])}`
                  : ''}
                {formatDate(approvedAt) && (
                  <>
                    {' · approved '}
                    <Timestamp value={approvedAt} show="date" />
                  </>
                )}
              </p>
            </div>
            {chained && (
              <SeeAll to={erpModulePath('operations', 'approvals')} data-print="hide">
                Waiting for approval: decide it in Approvals
              </SeeAll>
            )}
            {register.data && (
              <SeeAll to={`${REGISTER_PATH}?run=${encodeURIComponent(id)}`} data-print="hide">
                Register
              </SeeAll>
            )}
            <SeeAll to={`${RUNS_PATH}?record=${encodeURIComponent(id)}`} data-print="hide">
              In Payroll runs
            </SeeAll>
          </section>

          {notes && (
            <p
              role="note"
              className={cn(
                chromeText.sm,
                'rounded-[var(--radius)] border px-3 py-2 whitespace-pre-line',
                status === 'error'
                  ? 'border-bad bg-badbg text-bad'
                  : 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-ink2',
              )}
            >
              {notes}
            </p>
          )}

          {register.data && <MissingNumbers register={register.data} />}

          <KpiStrip label="Run totals" essential>
            <StatTile
              label="Net pay"
              value={money(record['total_net'])}
              icon={CircleDollarSignIcon}
              tone="good"
            />
            <StatTile label="Gross pay" value={money(record['total_gross'])} icon={BanknoteIcon} />
            <StatTile label="Income tax" value={money(record['total_tax'])} icon={LandmarkIcon} />
            <StatTile
              label="Deductions"
              value={money(record['total_deductions'])}
              icon={ScaleIcon}
            />
            <StatTile
              label="Employer cost"
              value={money(runEmployerCost(record))}
              hint="On top of gross pay"
              icon={Building2Icon}
            />
            <StatTile
              label="Employees"
              value={formatCount(num(record['employee_count']))}
              hint={canSlips && slips.data ? countOf(live.length, 'payslip') : undefined}
              icon={UsersIcon}
            />
          </KpiStrip>

          {canSlips && (
            <RunPayslips
              run={record}
              currency={currency}
              current={current}
              runName={name}
              runStatus={status}
              slips={slips}
              live={live}
              money={money}
            />
          )}

          {paidOut && <RunPayments payments={payments} names={names} money={money} />}

          {bankable && (
            <BankFileSection
              current={current}
              runName={name}
              prepared={showBank}
              onPrepare={() => setShowBank(true)}
              bank={bank}
              money={money}
              choices={bankChoices}
              choice={bankFor}
              onChoose={setBankFor}
            />
          )}

          {!canSlips && (
            <EmptyState
              icon={<ReceiptTextIcon />}
              title="Payslips are hidden"
              hint="Viewing payslips needs payslip access."
            />
          )}
        </ErpStack>
      )}
      {paying && payable && (
        <PayRunSheet
          current={current}
          key={paying}
          runId={id}
          runName={name}
          paymentId={paying}
          unpaid={unpaid}
          money={money}
          onClose={() => setPaying(null)}
          onPaid={afterStep}
        />
      )}
    </ErpPage>
  );
}
