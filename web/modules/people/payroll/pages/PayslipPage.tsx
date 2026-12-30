import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Building2Icon,
  CalendarMinusIcon,
  CircleDollarSignIcon,
  LandmarkIcon,
  PrinterIcon,
  ReceiptTextIcon,
  ScaleIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney, formatQuantity } from '@erp/kit/format';
import { collectPages } from '@erp/kit/collectPages';
import { plural } from '@/lib/utils/plural';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { ButtonLink } from '@erp/components/ButtonLink';
import type { DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton, LoadFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { downloadHtml, printHtml } from '@erp/components/printFrame';
import { dayLabel, periodLabel } from '../lib/labels';
import { PAYSLIPS_PATH, payslipPath, RUN_PAYROLL_PATH, runDetailPath } from '../lib/paths';
import {
  PAYSLIP_LINE_FIELDS,
  PAYSLIP_SECTION_TITLES,
  payslipDifference,
  payslipRows,
  payslipStatusOption,
  payslipSummaryRows,
  toPayslipLine,
} from '../lib/payslip';
import { buildPayslipHtml } from '../lib/payslipPrint';
import { num, text } from '../lib/values';
import { PAYSLIP_ACTIONS } from '../lib/payslipActions';
import { PayDetails } from '../components/PayDetails';
import { RecordPicker } from '../components/RecordPicker';
import { RunSteps } from '../components/RunSteps';
import { StatementTable } from '../components/StatementTable';

const PICK_FIELDS = [
  'id',
  'employee_name',
  'period_start',
  'period_end',
  'net_pay',
  'status',
  'currency',
];

/** No `?id=`: the latest payslips to open. */
function PickPayslip() {
  const company = useErpCompany();
  const canRun = useErpCan()('payroll_runs:create');
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'employee',
      header: 'Employee',
      render: (r) => (
        <span className="font-medium text-ink">{String(r['employee_name'] ?? '')}</span>
      ),
    },
    { key: 'period', header: 'Period', render: periodLabel },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      render: (r) =>
        formatMoney(num(r['net_pay']), String(r['currency'] ?? '') || company?.currency),
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={payslipStatusOption(r['status'])} />,
    },
  ];
  return (
    <RecordPicker
      icon={ReceiptTextIcon}
      title="Payslip"
      description="A payslip as the employee reads it, ready to print or save as a PDF."
      heading="Open a payslip"
      seeAll={{ to: PAYSLIPS_PATH, label: 'All payslips' }}
      what="the payslips"
      noun="payslip"
      tableLabel="Recent payslips"
      columns={columns}
      query={{ entity: 'Payslip', size: 15, sort: '-period_end', fields: PICK_FIELDS }}
      recordPath={payslipPath}
      empty={{
        icon: <ReceiptTextIcon />,
        title: 'No payslips yet',
        hint: 'Payslips are written when a payroll run is calculated.',
      }}
      firstVisit={
        canRun
          ? {
              title: 'Run payroll to write the first payslips',
              description:
                'Payslips are written when a payroll run is calculated; each one opens here as the employee reads it.',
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
 * `/erp/payroll/payslip?id=…` (linear-erp `PayslipDetail` + the printed
 * payslip): every line up to the gross, what comes off down to the net, and
 * what the employer pays on top.
 */
export default function PayslipPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) return <PickPayslip />;
  return <Payslip key={id} id={id} />;
}

function Payslip({ id }: { readonly id: string }) {
  const [summary, setSummary] = useState(false);
  const company = useErpCompany();
  const canOpenRun = useErpCan()('payroll_runs:view');
  const slip = useReviewResource(`entity:Payslip:payroll-record:${id}`, (signal) =>
    getEntity('Payslip', id, signal),
  );
  const lines = useReviewResource(`entity:PayslipLine:payroll-lines:${id}`, async (signal) => {
    const result = await collectPages((page, size) =>
      listEntities('PayslipLine', {
        filter: { payslip_id: id },
        sort: 'sort_order',
        fields: PAYSLIP_LINE_FIELDS,
        page,
        size,
        signal,
      }),
    );
    if (
      result.truncated ||
      new Set(result.items.map((item) => item.id)).size !== result.items.length
    ) {
      throw new Error('The payslip lines are incomplete. Refresh the statement.');
    }
    return result.items.map(toPayslipLine);
  });

  const record = slip.data;
  const currency = text(record?.['currency']) || company?.currency;
  const money = (value: number) => formatMoney(value, currency);
  const rows = useMemo(() => {
    if (!record) return [];
    // Lines are what the payslip is made of; without them its own totals still tell the story.
    if (lines.data && lines.data.length > 0)
      return payslipRows(
        { gross: num(record['gross_pay']), net: num(record['net_pay']) },
        lines.data,
      );
    return lines.data || lines.error ? payslipSummaryRows(record) : [];
  }, [record, lines.data, lines.error]);

  const employee = record ? String(record['employee_name'] ?? '') || 'Employee' : 'Payslip';
  const runId = canOpenRun ? text(record?.['payroll_run_id']) : '';
  const run = useReviewResource(
    runId ? `entity:PayrollRun:payroll-label:${runId}` : null,
    async (signal) => {
      const row = await getEntity('PayrollRun', runId, signal);
      return { number: String(row['run_number'] ?? ''), payDate: row['pay_date'] };
    },
  );
  const runInfo = runId ? run.data : undefined;
  const status = payslipStatusOption(record?.['status']);
  const employerCost =
    num(record?.['employer_contributions']) + num(record?.['employer_benefit_contribution']);
  const notes = text(record?.['notes']);
  const leaveDays = num(record?.['unpaid_leave_days']);
  const difference = record ? payslipDifference(record, currency) : null;
  const ready = Boolean(
    record &&
    lines.data &&
    !slip.loading &&
    !lines.loading &&
    !slip.error &&
    !slip.lastError &&
    !lines.error &&
    !lines.lastError &&
    (!runId || (runInfo && !run.loading && !run.error && !run.lastError)),
  );
  const canExport = ready && difference === 0;
  const visibleRows = summary ? rows.filter((row) => row.total) : rows;

  const statementHtml = () =>
    buildPayslipHtml({
      company: company?.name ?? 'Payslip',
      employee,
      period: record ? periodLabel(record) : '—',
      payDate: dayLabel(runInfo?.payDate),
      status: status.label,
      runNumber: runInfo?.number ?? '',
      rows,
      money,
      issued: `Printed ${dayMediumLabel(localIsoDay())}`,
    });
  const print = () => {
    if (!canExport) return;
    const html = statementHtml();
    if (!printHtml(html)) {
      const slug = employee.replace(/[^\w-]+/g, '-');
      downloadHtml(
        html,
        `payslip-${slug}-${String(record?.['period_end'] ?? '').slice(0, 7)}.html`,
      );
    }
  };
  const refresh = () => {
    slip.reload();
    lines.reload();
    if (runId) run.reload();
  };
  usePageKeys(
    {
      p: { run: print, label: 'Print payslip' },
      r: { run: refresh, label: 'Refresh payslip' },
    },
    Boolean(record),
  );

  return (
    <ErpPage
      icon={ReceiptTextIcon}
      eyebrow="Payslip"
      title={record ? employee : 'Payslip'}
      description={record ? `Pay period ${periodLabel(record)}` : undefined}
      actions={
        <>
          <Btn
            variant="primary"
            size="sm"
            icon={<PrinterIcon className="size-3.5" />}
            disabled={!canExport}
            onClick={print}
          >
            Print or save as PDF
          </Btn>
          {record && (
            <ReportCsvButton
              title={`Payslip ${employee} ${periodLabel(record)}`}
              disabled={!canExport}
              header={['Employee', 'Pay period', 'Currency', 'Section', 'Item', 'Amount']}
              rows={() =>
                rows.map((row) => [
                  employee,
                  periodLabel(record),
                  currency,
                  PAYSLIP_SECTION_TITLES[row.section],
                  row.label,
                  row.amount.toFixed(currencyMinorUnits(currency)),
                ])
              }
            />
          )}
          {record && ready && difference === 0 && (
            <RunSteps
              record={record}
              actions={PAYSLIP_ACTIONS}
              resource="payslips"
              onDone={refresh}
              title={employee}
            />
          )}
          <RefreshButton
            loading={slip.loading || lines.loading || (Boolean(runId) && run.loading)}
            onClick={refresh}
            updatedAt={[slip.updatedAt, lines.updatedAt]}
          />
        </>
      }
    >
      {slip.error && !record ? (
        <RecordLoadFailed
          noun="payslip"
          record={slip}
          back={{ to: PAYSLIPS_PATH, label: 'All payslips' }}
        />
      ) : !record ? (
        <ErpStack role="status" aria-label="Loading the payslip">
          <KpiStripSkeleton count={5} />
          <Skeleton className="h-72 w-full" />
        </ErpStack>
      ) : (
        <ErpStack>
          {slip.error && (
            <LoadFailed
              quiet
              what="the latest payslip; the last one read is shown"
              error={slip.error}
              onRetry={slip.reload}
            />
          )}
          <ArchivedRibbon record={record} />
          {runId && (run.lastError || run.error) && (
            <LoadFailed
              what="the payroll run"
              error={run.lastError ?? run.error}
              onRetry={run.reload}
            />
          )}
          {difference !== 0 && (
            <p role="alert" className={cn(chromeText.sm, 'text-bad')}>
              {difference === null
                ? 'Pay totals are incomplete. Check the payroll run before issuing this payslip.'
                : `Net pay differs from gross pay less deductions and tax by ${money(difference)}. Check the payroll run before issuing this payslip.`}
            </p>
          )}
          <RecordAutomationBar
            entity="Payslip"
            recordLabel={`${employee}, ${periodLabel(record)}`}
            record={record}
          />
          <KpiStrip label="Payslip totals">
            <StatTile
              label="Net pay"
              value={money(num(record['net_pay']))}
              tone="good"
              icon={CircleDollarSignIcon}
            />
            <StatTile
              label="Gross pay"
              value={money(num(record['gross_pay']))}
              icon={ReceiptTextIcon}
            />
            <StatTile
              label="Income tax"
              value={money(num(record['tax_amount']))}
              icon={LandmarkIcon}
            />
            <StatTile
              label="Deductions"
              value={money(num(record['total_deductions']))}
              icon={ScaleIcon}
            />
            <StatTile
              label="Employer cost"
              value={money(employerCost)}
              hint="On top of gross pay"
              icon={Building2Icon}
            />
            {leaveDays > 0 && (
              <StatTile
                label="Unpaid days"
                value={`${formatQuantity(leaveDays)} ${plural(leaveDays, 'day')}`}
                hint={money(num(record['unpaid_leave_deduction']))}
                tone="warn"
                icon={CalendarMinusIcon}
              />
            )}
          </KpiStrip>

          <SplitView
            inspectorTitle="Pay details"
            width="18rem"
            inspector={<PayDetails record={record} payDate={runInfo?.payDate} money={money} />}
          >
            <ErpSection
              title="Statement"
              icon={ReceiptTextIcon}
              landmark
              padded
              description="What the payslip pays up to the gross, what comes off down to the net, and what the employer adds."
              actions={
                runId ? (
                  <Link
                    to={runDetailPath(runId)}
                    className={cn(
                      chromeText.xs,
                      focusRing,
                      'font-medium text-[var(--eh-ink)] hover:underline',
                    )}
                  >
                    {runInfo?.number ? `Run ${runInfo.number}` : 'Payroll run'}
                  </Link>
                ) : undefined
              }
            >
              <ErpStack as="article" aria-label={`Payslip of ${employee}`}>
                <div className="flex flex-wrap items-center justify-between gap-3">
                  {difference === 0 && (
                    <p className={cn(chromeText.sm, 'text-ink2')}>
                      {money(num(record['gross_pay']))} gross −{' '}
                      {money(num(record['total_deductions']))} deductions −{' '}
                      {money(num(record['tax_amount']))} tax = {money(num(record['net_pay']))} net
                    </p>
                  )}
                  <ErpSwitch label="Gross and net only" checked={summary} onChange={setSummary} />
                </div>
                <header className="flex flex-wrap items-start justify-between gap-[var(--erp-section-gap,0.75rem)] [overflow-wrap:anywhere]">
                  <div className="min-w-0">
                    <p className={cn(chromeText.title, 'text-ink')}>{company?.name ?? 'Payslip'}</p>
                    <p className={cn(chromeText.xs, 'text-ink3')}>
                      Payslip · {periodLabel(record)}
                    </p>
                  </div>
                  <dl
                    className={cn(
                      chromeText.xs,
                      'm-0 grid min-w-0 max-w-full grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1',
                    )}
                  >
                    <dt className="text-ink3">Employee</dt>
                    <dd className="m-0 text-end text-ink">
                      <bdi>{employee}</bdi>
                    </dd>
                    <dt className="text-ink3">Pay period</dt>
                    <dd className="m-0 text-end text-ink tabular-nums">{periodLabel(record)}</dd>
                    <dt className="text-ink3">Status</dt>
                    <dd className="m-0 text-end">
                      <StatusChip option={status} />
                    </dd>
                  </dl>
                </header>
                {(lines.lastError || lines.error) && (
                  <LoadFailed
                    quiet={lines.data !== undefined}
                    what={
                      lines.data
                        ? 'the latest lines; the last ones read are shown'
                        : 'the payslip’s lines; its totals are below'
                    }
                    error={lines.lastError ?? lines.error}
                    onRetry={lines.reload}
                  />
                )}
                {lines.loading && !lines.data ? (
                  <Skeleton ariaLabel="Loading the payslip lines" className="h-48 w-full" />
                ) : (
                  <StatementTable rows={visibleRows} money={money} />
                )}
                {notes && (
                  <p className={cn(chromeText.xs, 'whitespace-pre-line text-ink3')}>{notes}</p>
                )}
              </ErpStack>
            </ErpSection>
          </SplitView>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Approved and paid payslips are final. A correction goes into the next run.
          </p>
        </ErpStack>
      )}
    </ErpPage>
  );
}
