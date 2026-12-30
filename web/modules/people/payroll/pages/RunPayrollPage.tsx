import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowRightIcon,
  CalculatorIcon,
  CalendarDaysIcon,
  ClipboardCheckIcon,
  FileTextIcon,
  ListPlusIcon,
  PlayCircleIcon,
  UsersIcon,
  TablePropertiesIcon,
} from 'lucide-react';
import { Button, chromeText, cn, focusRing, Notice } from '@linearbits/sdk/ui';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId, useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { FieldValue, type FieldValueContext } from '@erp/components/FieldValue';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { loadFailureKind } from '../lib/failure';
import { PAY_ITEMS_PATH, REGISTER_PATH, runDetailPath, RUNS_PATH } from '../lib/paths';
import { PAYROLL_RUN_STATUS, PAYROLL_RUN_TYPE } from '../lib/runLifecycle';
import { CalculateRunForm } from '../components/CalculateRunForm';
import { SectionLoadFailed } from '../components/SectionLoadFailed';

const RECENT = 5;
const COLUMNS: readonly ErpEntityField[] = [
  { key: 'run_number', label: 'Run', type: 'text' },
  { key: 'run_type', label: 'Type', type: 'enum', options: PAYROLL_RUN_TYPE },
  { key: 'period_start', label: 'From', type: 'date' },
  { key: 'period_end', label: 'To', type: 'date' },
  { key: 'employee_count', label: 'Employees', type: 'integer' },
  { key: 'total_net', label: 'Net pay', type: 'money' },
  { key: 'status', label: 'Status', type: 'enum', options: PAYROLL_RUN_STATUS },
];
const NUMERIC = new Set(['integer', 'money']);

function runPath(record: ErpRecord): string {
  return runDetailPath(String(record.id ?? ''));
}

/**
 * Run payroll: `processPayroll` calculates a period into draft payslips. The
 * run then waits on Payroll runs, where its actions request approval, pay it,
 * or cancel it.
 */
export default function RunPayrollPage() {
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const can = useErpCan();
  const canCalculate = can('payroll_runs:create');
  const companyId = useErpCompanyId();
  const recent = useReviewResource('entity:PayrollRun:recent', (signal) =>
    listEntities('PayrollRun', {
      size: RECENT,
      sort: '-period_start',
      fields: ['id', 'currency', ...COLUMNS.map((c) => c.key)],
      signal,
    }),
  );
  const recentError = recent.lastError ?? recent.error;
  const recentFailure = loadFailureKind([{ data: recent.data, error: recentError }]);
  const context = useMemo<FieldValueContext>(
    () => ({ refLabels: new Map(), fallbackCurrency: currency }),
    [currency],
  );
  const columns = useMemo<DataTableColumn<ErpRecord>[]>(
    () =>
      COLUMNS.map((field) => ({
        key: field.key,
        header: field.label,
        align: NUMERIC.has(field.type) ? 'right' : 'left',
        render: (record: ErpRecord) =>
          field.key === 'run_number' ? (
            <Link
              to={runPath(record)}
              className={cn(
                'font-medium text-ink underline-offset-2 hover:text-accent hover:underline',
                focusRing,
              )}
            >
              <FieldValue field={field} record={record} context={context} />
            </Link>
          ) : (
            <FieldValue field={field} record={record} context={context} />
          ),
      })),
    [context],
  );

  return (
    <ErpPage
      size="default"
      icon={PlayCircleIcon}
      eyebrow="Payroll"
      title="Run payroll"
      description="Calculate a pay period, then request its approval and pay it from Payroll runs. Approval posts the payroll journal."
      actions={
        <RefreshButton
          loading={recent.loading}
          onClick={recent.reload}
          updatedAt={recent.updatedAt ?? null}
        />
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Payroll quick actions"
          actions={
            [
              { id: 'runs', label: 'All runs', icon: FileTextIcon, to: RUNS_PATH },
              { id: 'items', label: 'Pay items', icon: ListPlusIcon, to: PAY_ITEMS_PATH },
              {
                id: 'liab',
                label: 'Liabilities due',
                icon: CalendarDaysIcon,
                to: '/erp/payroll/liability-calendar',
              },
              ...(can('employeecompensation:view')
                ? [
                    {
                      id: 'register',
                      label: 'Payroll register',
                      icon: TablePropertiesIcon,
                      to: REGISTER_PATH,
                    },
                  ]
                : []),
              {
                id: 'year',
                label: 'Year summary',
                icon: CalculatorIcon,
                to: '/erp/payroll/year-summary',
              },
              ...(can('timesheets:approve')
                ? [
                    {
                      id: 'ts',
                      label: 'Timesheet approvals',
                      icon: ClipboardCheckIcon,
                      to: '/erp/timesheets/approvals',
                    },
                  ]
                : []),
              ...(can('employees:view')
                ? [
                    {
                      id: 'staff',
                      label: 'Employees',
                      icon: UsersIcon,
                      to: '/erp/hr/employees',
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        {!companyId && (
          <Notice
            badge="Company"
            badgeTone="warning"
            title="Open a company to run payroll"
            description="Payroll runs belong to one company. Pick it in the workspace switcher."
          />
        )}

        {!canCalculate && (
          <Notice
            badge="Access"
            badgeTone="default"
            title="You can view payroll runs"
            description="Calculating a pay period needs permission to create payroll runs."
          />
        )}

        {canCalculate && (
          <CalculateRunForm
            key={companyId}
            companyId={companyId}
            canPickEmployees={can('employees:view')}
            runs={recentFailure ? [] : (recent.data?.items ?? [])}
          />
        )}

        <ErpSection
          title="Recent runs"
          landmark
          description="The latest pay periods, newest first. Open one to request its approval or pay it."
          count={recent.data?.items.length}
          actions={
            <Button asChild variant="quiet" size="xs">
              <Link to={RUNS_PATH}>
                <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                Open payroll runs
              </Link>
            </Button>
          }
        >
          <SectionLoadFailed
            kind={recentFailure}
            what="the recent runs"
            error={recentError}
            onRetry={recent.reload}
            lineClassName="m-[var(--erp-panel-pad,0.75rem)]"
          />
          {recentFailure !== 'card' && (
            <DataTable
              label="Recent payroll runs"
              columns={columns}
              rows={recent.data?.items ?? []}
              rowKey={(r, i) => String(r.id ?? i)}
              loading={recent.loading}
              failed={recentError !== null}
              onRowActivate={(record) => void navigate(runPath(record))}
              empty={{
                icon: <CalculatorIcon />,
                title: 'No payroll runs yet',
                hint: canCalculate
                  ? 'Calculate the first pay period above.'
                  : 'Runs appear here once someone calculates a pay period.',
              }}
            />
          )}
          {recent.data && recent.data.total > recent.data.items.length && (
            <p className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3')}>
              {showingOf(recent.data.items.length, recent.data.total, 'run')}
            </p>
          )}
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}
