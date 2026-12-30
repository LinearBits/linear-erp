import { useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  CalendarRangeIcon,
  DoorOpenIcon,
  HandCoinsIcon,
  PencilIcon,
  PercentIcon,
  PlayCircleIcon,
  PrinterIcon,
  ScaleIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Notice, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, isoDayOf, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDateTime, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  KpiStrip,
  KpiStripSkeleton,
  StatusChip,
  LoadFailed as RefreshFailed,
} from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { downloadHtml, printHtml } from '@erp/components/printFrame';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import {
  buildSettlementHtml,
  LEAVING_AS,
  readSettlement,
  serviceLabel,
  SETTLEMENT_STATUS,
  settlementNet,
  settlementProgress,
  type Settlement,
  type SettlementLine,
} from '../lib/finalSettlement';
import {
  finalPayPath,
  payslipPath,
  runDetailPath,
  SETTLEMENTS_PATH,
  settlementPath,
} from '../lib/paths';
import { payrollRunStatusOption } from '../lib/runLifecycle';
import { text } from '../lib/values';
import { SETTLEMENT_ACTIONS } from '../surfaces/settlementsSurface';
import { RecordPicker } from '../components/RecordPicker';
import { RunSteps } from '../components/RunSteps';
import { SettlementSheet } from '../components/SettlementSheet';

const LINK = cn(focusRing, 'rounded font-medium text-accent hover:underline');
const day = (iso: string) => (iso ? dayMediumLabel(iso.slice(0, 10)) : '—');
const optionIn = (options: typeof SETTLEMENT_STATUS, value: string) =>
  options.find((o) => o.value === value) ?? { value, label: value };

/** Nobody named: the people who have a last day. */
function PickLeaver() {
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'employee',
      header: 'Employee',
      render: (r) => <span className="font-medium text-ink">{text(r['full_name'])}</span>,
    },
    { key: 'job', header: 'Job', render: (r) => text(r['job_title']) || '—' },
    { key: 'last', header: 'Last day', render: (r) => day(isoDayOf(r['termination_date']) ?? '') },
  ];
  return (
    <RecordPicker
      icon={DoorOpenIcon}
      title="Final settlement"
      description="What somebody who leaves is owed besides their last salary."
      heading="Who is leaving"
      seeAll={{ to: SETTLEMENTS_PATH, label: 'All settlements' }}
      what="who is leaving"
      noun="person"
      tableLabel="People with a last working day"
      columns={columns}
      query={{
        entity: 'Employee',
        size: 15,
        sort: '-termination_date',
        fields: ['id', 'full_name', 'job_title', 'termination_date'],
        filter: { termination_date: { $gte: '1900-01-01' }, include_archived: true },
      }}
      recordPath={settlementPath}
      empty={{
        icon: <DoorOpenIcon />,
        title: 'Nobody is leaving',
        hint: 'Set the last working day on an employee, then settle them here.',
      }}
    />
  );
}

/**
 * `/erp/payroll/final-settlement?employee=…` (or `?id=…` from the list): what a
 * leaver is owed, prepared by one person, approved by another, and paid by the
 * final pay run.
 */
export default function FinalSettlementPage() {
  const can = useErpCan();
  const [employee] = useQueryParam('employee', '');
  const [id] = useQueryParam('id', '');
  if (
    !can('payroll_runs:view') ||
    !can('employeecompensation:view') ||
    (!id.trim() && !employee.trim() && !can('employees:view'))
  ) {
    return (
      <ErpPage title="Final settlement" icon={DoorOpenIcon}>
        <EmptyState
          icon={<DoorOpenIcon />}
          title="Settlement access required"
          hint="Viewing settlements requires payroll and employee compensation access. The employee picker also needs employee access."
        />
      </ErpPage>
    );
  }
  if (!employee.trim() && !id.trim()) return <PickLeaver />;
  return (
    <SettlementView
      key={id.trim() ? `settlement:${id.trim()}` : `employee:${employee.trim()}`}
      ask={id.trim() ? { id: id.trim() } : { employee_id: employee.trim() }}
    />
  );
}

type Ask = { readonly id: string } | { readonly employee_id: string };

function SettlementView({ ask }: { readonly ask: Ask }) {
  const can = useErpCan();
  const company = useErpCompany();
  const viewer = useErpViewer();
  const [preparing, setPreparing] = useState(false);
  const key = 'id' in ask ? ask.id : `employee:${ask.employee_id}`;
  const resource = useReviewResource(`entity:FinalSettlement:page:${key}`, async (signal) => {
    const answer = await callErpFunction<{
      readonly settlement?: unknown;
      readonly blocked?: string;
    }>('getFinalSettlement', { ...ask }, signal);
    return { settlement: readSettlement(answer.settlement), blocked: text(answer.blocked) };
  });
  const settlement = resource.data?.settlement ?? null;
  const blocked = resource.data?.blocked ?? '';
  const employeeId = settlement?.employeeId ?? ('id' in ask ? '' : ask.employee_id);
  const current = Boolean(
    resource.data && !resource.loading && !resource.error && !resource.lastError,
  );
  const own = (viewer.employeeIds ?? []).includes(employeeId);
  const currency = settlement?.currency || company?.currency;
  const money = (value: number) => formatMoney(value, currency);
  const reload = () => {
    invalidateErpResources('entity:FinalSettlement:');
    invalidateErpResources('entity:PayrollPayItem:');
    resource.reload();
  };
  const canPrepare =
    current &&
    can('payroll_runs:create') &&
    !own &&
    employeeId !== '' &&
    !blocked &&
    (settlement === null || settlement.status === 'draft');
  const canAct = current && !own && Boolean(employeeId);
  const actions = SETTLEMENT_ACTIONS.filter((action) => {
    if (action.id === 'approve')
      return !blocked && !settlement?.changed && Boolean(settlement?.lines.length);
    if (action.id === 'cancel') return can('payroll_runs:create') && !settlement?.runs.length;
    return true;
  });

  const print = () => {
    if (!settlement || !current) return;
    const html = buildSettlementHtml(settlement, {
      company: company?.name ?? '',
      money,
      day,
      status: optionIn(SETTLEMENT_STATUS, settlement.status).label,
      issued: `Printed ${dayMediumLabel(localIsoDay())}`,
    });
    if (!printHtml(html))
      downloadHtml(html, `settlement-${settlement.employee.replace(/[^\w-]+/g, '-')}.html`);
  };

  return (
    <ErpPage
      icon={DoorOpenIcon}
      eyebrow="Final settlement"
      title={settlement?.employee ?? 'Final settlement'}
      description="What somebody who leaves is owed besides their last salary, worked out from their record and your settings."
      actions={
        <>
          {canPrepare && (
            <Btn
              size="sm"
              variant={settlement ? 'ghost' : 'primary'}
              icon={settlement ? <PencilIcon className="size-3.5" /> : undefined}
              onClick={() => setPreparing(true)}
            >
              {settlement ? 'Prepare again' : 'Prepare the settlement'}
            </Btn>
          )}
          {canAct &&
            settlement?.status === 'approved' &&
            settlement.waiting > 0 &&
            !settlement.changed &&
            !blocked &&
            can('employees:view') &&
            can('payroll_runs:create') && (
              <ButtonLink
                to={finalPayPath(settlement.employeeId, settlement.lastDay)}
                icon={<PlayCircleIcon className="size-3.5" />}
              >
                Calculate the final pay
              </ButtonLink>
            )}
          {settlement && canAct && (
            <RunSteps
              record={{
                id: settlement.id,
                status: settlement.status,
                employee_id: settlement.employeeId,
                prepared_by: settlement.preparedBy,
              }}
              actions={actions}
              resource="payroll_runs"
              onDone={reload}
              title={settlement.employee}
            />
          )}
          {settlement && (
            <Btn
              size="sm"
              variant="ghost"
              icon={<PrinterIcon className="size-3.5" />}
              disabled={!current}
              onClick={print}
            >
              Print or save as PDF
            </Btn>
          )}
          <RefreshButton
            loading={resource.loading}
            onClick={reload}
            updatedAt={resource.updatedAt ?? null}
          />
        </>
      }
    >
      {resource.data && (resource.lastError ?? resource.error) && (
        <RefreshFailed
          quiet
          what="the settlement"
          error={resource.lastError ?? resource.error}
          onRetry={resource.reload}
        />
      )}
      {resource.error && !resource.data ? (
        <LoadFailed
          title="Could not load the settlement."
          error={resource.error}
          onRetry={resource.reload}
        />
      ) : !resource.data ? (
        <ErpStack role="status" aria-label="Loading the settlement">
          <KpiStripSkeleton count={4} />
          <Skeleton className="h-64 w-full" />
        </ErpStack>
      ) : settlement ? (
        <ErpStack>
          <RecordAutomationBar
            entity="FinalSettlement"
            recordId={settlement.id}
            recordLabel={settlement.employee}
          />
          {blocked && <Notice title="Employee details need attention" description={blocked} />}
          <SettlementBody
            settlement={settlement}
            money={money}
            canOpenPayslips={can('payslips:view')}
          />
        </ErpStack>
      ) : (
        <EmptyState
          icon={<DoorOpenIcon />}
          title={blocked ? 'Not ready to settle' : 'Not settled yet'}
          hint={
            blocked ||
            (own
              ? 'Someone else must prepare your own settlement.'
              : 'Prepare it to see the unused leave and end of service, and add what else is paid or taken off.')
          }
          action={
            blocked && can('employees:view') ? (
              <Link
                className={LINK}
                to={`${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(employeeId)}`}
              >
                Open the employee
              </Link>
            ) : undefined
          }
        />
      )}
      {preparing && (
        <SettlementSheet
          employeeId={employeeId}
          current={canPrepare}
          settlement={settlement}
          currency={currency}
          onClose={() => setPreparing(false)}
          onDone={reload}
        />
      )}
    </ErpPage>
  );
}

function SettlementBody({
  settlement,
  money,
  canOpenPayslips,
}: {
  readonly settlement: Settlement;
  readonly money: (value: number) => string;
  readonly canOpenPayslips: boolean;
}) {
  const columns: DataTableColumn<SettlementLine>[] = [
    {
      key: 'name',
      header: 'Line',
      render: (l) => (
        <span>
          <span className="font-medium text-ink">{l.name}</span>
          {l.detail && <span className={cn(chromeText.xs, 'block text-ink3')}>{l.detail}</span>}
        </span>
      ),
    },
    {
      key: 'tax',
      header: 'Tax',
      render: (l) =>
        l.deduction
          ? l.taxable
            ? 'Taken off before tax'
            : 'Taken off after tax'
          : l.taxable
            ? 'Taxed'
            : 'Not taxed',
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (l) => money(l.deduction ? -l.amount : l.amount),
    },
  ];
  const facts: readonly { readonly label: string; readonly value: ReactNode }[] = [
    { label: 'Employee code', value: settlement.employeeNumber },
    { label: 'Job', value: settlement.jobTitle },
    { label: 'Hired', value: day(settlement.serviceStart) },
    { label: 'Last day', value: day(settlement.lastDay) },
    { label: 'Left', value: optionIn(LEAVING_AS, settlement.leavingAs).label },
    { label: 'A month of pay', value: money(settlement.monthPay) },
    { label: 'A day of pay', value: settlement.dayPay > 0 ? money(settlement.dayPay) : 'Not set' },
    {
      label: 'Prepared',
      value: settlement.preparedAt ? formatDateTime(settlement.preparedAt) : '',
    },
    {
      label: 'Approved',
      value: settlement.approvedAt ? formatDateTime(settlement.approvedAt) : '',
    },
    {
      label: 'Cancelled',
      value: settlement.cancelledAt ? formatDateTime(settlement.cancelledAt) : '',
    },
    { label: 'Notes', value: settlement.notes },
    { label: 'Why it was cancelled', value: settlement.cancelReason },
  ];
  const progress = settlementProgress(settlement);
  return (
    <ErpStack>
      {settlement.changed && (
        <Notice
          compact
          badge="Check"
          badgeTone="warning"
          title="The employee’s dates changed since"
          description={
            settlement.status === 'draft'
              ? 'Prepare it again before it is approved.'
              : 'It pays what was worked out for the dates below. Cancel it and prepare another if they were wrong.'
          }
        />
      )}
      {settlement.status === 'draft' && !settlement.lines.length && (
        <Notice
          title="Nothing to approve"
          description="Prepare the settlement again to add any other pay or deductions."
        />
      )}
      {settlement.status === 'approved' && settlement.runs.length > 0 && (
        <Notice
          title="Already on a payroll run"
          description="Cancel or reverse the linked run before cancelling this settlement."
        />
      )}
      <KpiStrip label="The settlement">
        <StatTile
          label="Before tax and loans"
          value={money(settlementNet(settlement))}
          icon={WalletIcon}
        />
        <StatTile label="Pay" value={money(settlement.totalPay)} icon={WalletIcon} />
        <StatTile label="Taken off" value={money(settlement.totalDeductions)} icon={ScaleIcon} />
        <StatTile
          label="Loans still owed"
          value={money(settlement.loansOwed)}
          hint={settlement.loansOwed > 0 ? 'The final pay takes it off too' : undefined}
          tone={settlement.loansOwed > 0 ? 'warn' : undefined}
          icon={HandCoinsIcon}
        />
        {settlement.commissionOwed !== 0 && (
          <StatTile
            label="Commission still owed"
            value={money(settlement.commissionOwed)}
            hint={
              settlement.commissionOwed < 0
                ? 'More was taken back than earned'
                : settlement.commissionWithPayroll
                  ? 'The final pay adds what was earned by the end of its period'
                  : 'Pay it from the Commissions page'
            }
            tone="warn"
            icon={PercentIcon}
          />
        )}
        <StatTile
          label="Service"
          value={serviceLabel(settlement.serviceYears)}
          icon={CalendarRangeIcon}
        />
      </KpiStrip>
      <ErpSection
        title="What it is made of"
        landmark
        padded
        stack="tight"
        actions={<StatusChip option={optionIn(SETTLEMENT_STATUS, settlement.status)} />}
        description="Before tax. The last salary and the rest of a loan are added by the final pay run."
      >
        <DataTable
          label="Lines of the settlement"
          columns={columns}
          rows={settlement.lines}
          rowKey={(_, index) => String(index)}
          loading={false}
          failed={false}
          empty={{
            icon: <DoorOpenIcon />,
            title: 'Nothing is owed besides the last salary',
            hint: 'Leave types that pay unused days and end-of-service steps are set in HR settings. You can add lines by hand.',
          }}
        />
        {progress && (
          <p role="status" className={cn(chromeText.sm, 'flex flex-wrap gap-2 text-ink2')}>
            {progress}
            {settlement.runs.map((run) => (
              <span key={run.id} className="inline-flex flex-wrap items-center gap-2">
                <Link className={LINK} to={runDetailPath(run.id)}>
                  {run.number || 'Open the run'}
                </Link>
                {run.status && <StatusChip option={payrollRunStatusOption(run.status)} />}
                {canOpenPayslips && run.payslipId && (
                  <Link className={LINK} to={payslipPath(run.payslipId)}>
                    Open payslip
                  </Link>
                )}
              </span>
            ))}
          </p>
        )}
      </ErpSection>
      <ErpSection title="Worked out from" landmark padded>
        <dl className={cn(chromeText.sm, 'm-0 grid gap-x-6 gap-y-1.5 sm:grid-cols-2')}>
          {facts
            .filter(({ value }) => value !== '')
            .map(({ label, value }) => (
              <div key={label} className="flex justify-between gap-3 border-b border-edge py-1">
                <dt className="text-ink3">{label}</dt>
                <dd className="m-0 text-end text-ink [overflow-wrap:anywhere]">{value}</dd>
              </div>
            ))}
        </dl>
      </ErpSection>
    </ErpStack>
  );
}
