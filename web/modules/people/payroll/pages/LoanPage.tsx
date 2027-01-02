import { useMemo, useState } from 'react';
import { Navigate } from 'react-router-dom';
import {
  CalendarClockIcon,
  CircleDollarSignIcon,
  HandCoinsIcon,
  HistoryIcon,
  PencilIcon,
  ScaleIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { matchTerms } from '@erp/kit/termSearch';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton, StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpSection, ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { loadFailureKind } from '../lib/failure';
import { currencyDecimals } from '../lib/liabilities';
import {
  loanEntryKind,
  loanKind,
  loanStatus,
  monthsToRepay,
  onUnapprovedRuns,
  subtractMoney,
  undoableEntries,
} from '../lib/loans';
import { LOANS_PATH } from '../lib/paths';
import { paymentMethodLabel } from '../lib/payments';
import { num, text } from '../lib/values';
import { LOAN_ACTIONS } from '../surfaces/loansSurface';
import { LoanFacts } from '../components/LoanFacts';
import { PayOutSheet, RepaymentSheet, RescheduleSheet } from '../components/LoanSheets';
import { RunSteps } from '../components/RunSteps';
import { SectionLoadFailed } from '../components/SectionLoadFailed';
import { UndoEntrySheet } from '../components/UndoEntrySheet';

const EMPLOYEE_FIELD: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

const day = (value: unknown) => dayMediumLabel(text(value).slice(0, 10));
const entryDetails = (row: ErpRecord) =>
  [paymentMethodLabel(row['payment_method']), text(row['reference']), text(row['reason'])]
    .filter(Boolean)
    .join(' · ');

/**
 * `/erp/payroll/loan?id=…`: one salary advance or loan. What is owed, what
 * payroll takes next, and everything that was paid out and came back.
 */
export default function LoanPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) return <Navigate to={LOANS_PATH} replace />;
  return <Loan key={id} id={id} />;
}

type Open = { readonly sheet: 'pay-out' | 'repayment' | 'reschedule'; readonly key: string };

function Loan({ id }: { readonly id: string }) {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: unknown) => formatMoney(num(value), currency);
  const [open, setOpen] = useState<Open | null>(null);
  const [undoing, setUndoing] = useState<ErpRecord | null>(null);
  const [query, setQuery] = useState('');
  const [kind, setKind] = useState('');
  const [order, setOrder] = useState('newest');
  const loan = useReviewResource(`entity:EmployeeLoan:payroll-record:${id}`, (signal) =>
    getEntity('EmployeeLoan', id, signal),
  );
  const planned = useReviewResource(`entity:PayrollPayItem:loan:${id}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('PayrollPayItem', {
          filter: { source_type: 'employee_loan', source_id: id, status: 'approved' },
          sort: 'effective_date',
          fields: ['id', 'effective_date', 'amount', 'split_from_id'],
          page,
          size,
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const entries = useReviewResource(`entity:EmployeeLoanEntry:loan:${id}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('EmployeeLoanEntry', {
          filter: { loan_id: id },
          sort: '-entry_date',
          page,
          size,
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const decimals = currencyDecimals(currency);
  const record = loan.data;
  const loanError = loan.lastError ?? loan.error;
  const plannedError = planned.lastError ?? planned.error;
  const entriesError = entries.lastError ?? entries.error;
  const loanReady = Boolean(record && !loan.loading && !loanError);
  const names = useRefLabels(EMPLOYEE_FIELD, record ? [record] : []);
  const employee = names.get(text(record?.['employee_id'])) ?? loanKind(record?.['kind']).label;
  const status = text(record?.['status']);
  const instalments = useMemo(() => planned.data?.items ?? [], [planned.data]);
  const history = useMemo(() => entries.data?.items ?? [], [entries.data]);
  const undoable = useMemo(
    () =>
      entries.data?.truncated || entries.loading || entriesError
        ? new Set<string>()
        : undoableEntries(history),
    [history, entries.data?.truncated, entries.loading, entriesError],
  );
  const planComplete = Boolean(
    planned.data && !planned.data.truncated && !planned.loading && !plannedError,
  );
  const held = planComplete ? onUnapprovedRuns(record?.['outstanding'], instalments, decimals) : 0;
  const availableBalance = subtractMoney(record?.['outstanding'], held, decimals);
  const plannedTotal = instalments.reduce((sum, item) => sum + num(item['amount']), 0);
  const kinds = [...new Set(history.map((row) => text(row['entry_type'])))].filter(Boolean);
  const matches = matchTerms(query);
  const visibleHistory = history.filter(
    (row) =>
      (!kind || text(row['entry_type']) === kind) &&
      matches(loanEntryKind(row['entry_type']).label, entryDetails(row), day(row['entry_date'])),
  );
  if (order === 'oldest') visibleHistory.reverse();
  const clearHistory = () => {
    setKind('');
    setQuery('');
  };
  const next = instalments[0];

  const reload = () => {
    invalidateErpResources('entity:EmployeeLoan:');
    invalidateErpResources('entity:EmployeeLoanEntry:');
    invalidateErpResources('entity:PayrollPayItem:');
    loan.reload();
    planned.reload();
    entries.reload();
  };
  const openSheet = (sheet: Open['sheet']) => setOpen({ sheet, key: crypto.randomUUID() });

  const planColumns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'due',
      header: 'Due from',
      render: (r) => (
        <span>
          {day(r['effective_date'])}
          {text(r['split_from_id']) && (
            <span className={cn(chromeText.xs, 'block text-ink3')}>
              What an earlier pay did not cover
            </span>
          )}
        </span>
      ),
    },
    { key: 'amount', header: 'Amount', align: 'right', render: (r) => money(r['amount']) },
  ];
  const historyColumns: DataTableColumn<ErpRecord>[] = [
    { key: 'date', header: 'Date', render: (r) => day(r['entry_date']) },
    {
      key: 'what',
      header: 'What happened',
      render: (r) => <StatusChip option={loanEntryKind(r['entry_type'])} />,
    },
    {
      key: 'note',
      header: 'Details',
      render: (r) => entryDetails(r) || '—',
    },
    {
      key: 'amount',
      header: 'Change',
      align: 'right',
      render: (r) => money(r['amount']),
    },
    ...(can('payroll_runs:approve') && undoable.size > 0
      ? [
          {
            key: 'undo',
            header: 'Undo',
            align: 'right' as const,
            render: (r: ErpRecord) =>
              undoable.has(String(r.id ?? '')) && (
                <Btn
                  size="xs"
                  variant="quiet"
                  aria-label={`Undo ${loanEntryKind(r['entry_type']).label.toLowerCase()} on ${day(r['entry_date'])}`}
                  onClick={() => setUndoing(r)}
                >
                  Undo
                </Btn>
              ),
          },
        ]
      : []),
  ];
  const sheetProps = {
    loanId: id,
    employee,
    currency,
    money,
    onClose: () => setOpen(null),
    onDone: reload,
  };

  return (
    <ErpPage
      icon={HandCoinsIcon}
      eyebrow={record ? loanKind(record['kind']).label : 'Advance or loan'}
      title={record ? employee : 'Advance or loan'}
      description="Money lent to an employee, and how payroll takes it back."
      actions={
        <>
          {status === 'approved' && can('payroll_runs:edit') && (
            <Btn
              size="sm"
              variant="primary"
              disabled={!loanReady}
              onClick={() => openSheet('pay-out')}
            >
              Pay out
            </Btn>
          )}
          {status === 'active' && can('payroll_runs:edit') && (
            <Btn
              size="sm"
              variant="primary"
              disabled={!loanReady || !planComplete || instalments.length === 0}
              onClick={() => openSheet('repayment')}
            >
              Record repayment
            </Btn>
          )}
          {status === 'active' && can('payroll_runs:approve') && (
            <Btn
              size="sm"
              variant="ghost"
              disabled={!loanReady || !planComplete || instalments.length === 0}
              onClick={() => openSheet('reschedule')}
            >
              Change deductions
            </Btn>
          )}
          {status === 'requested' && can('payroll_runs:edit') && (
            <ButtonLink
              to={`${LOANS_PATH}?record=${encodeURIComponent(id)}`}
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit
            </ButtonLink>
          )}
          {record && loanReady && (
            <RunSteps
              record={record}
              actions={LOAN_ACTIONS}
              resource="payroll_runs"
              onDone={reload}
              title={employee}
            />
          )}
          <RefreshButton
            loading={loan.loading || planned.loading || entries.loading}
            onClick={reload}
            updatedAt={[loan.updatedAt, planned.updatedAt, entries.updatedAt]}
          />
        </>
      }
    >
      {loanError && !record ? (
        <RecordLoadFailed noun="loan" record={loan} back={{ to: LOANS_PATH, label: 'All loans' }} />
      ) : !record ? (
        <ErpStack role="status" aria-label="Loading the loan">
          <KpiStripSkeleton count={4} />
          <Skeleton className="h-64 w-full" />
        </ErpStack>
      ) : (
        <ErpStack>
          {loanError && (
            <SectionLoadFailed
              kind={loadFailureKind([{ data: record, error: loanError }])}
              what="the loan"
              error={loanError}
              onRetry={loan.reload}
            />
          )}
          <RecordAutomationBar entity="EmployeeLoan" recordLabel={employee} record={record} />
          <KpiStrip label="What is owed">
            <StatTile
              label="Still owed"
              value={money(record['outstanding'])}
              hint={held > 0 ? `${money(held)} is on a payroll run to approve` : undefined}
              tone={num(record['outstanding']) > 0 ? 'warn' : undefined}
              icon={ScaleIcon}
            />
            <StatTile
              label="Amount"
              value={money(record['principal'])}
              icon={CircleDollarSignIcon}
            />
            <StatTile
              label="Taken each month"
              value={money(record['installment_amount'])}
              hint={
                status === 'active' &&
                num(record['outstanding']) > 0 &&
                num(record['installment_amount']) > 0
                  ? `${monthsToRepay(num(record['outstanding']), num(record['installment_amount']))} left`
                  : monthsToRepay(num(record['principal']), num(record['installment_amount']))
              }
              icon={HandCoinsIcon}
            />
            <StatTile
              label="Next deduction"
              value={next ? day(next['effective_date']) : '—'}
              hint={next ? money(next['amount']) : undefined}
              icon={CalendarClockIcon}
            />
          </KpiStrip>
          <SplitView
            inspectorTitle="Details"
            width="18rem"
            inspector={<LoanFacts record={record} status={loanStatus(status)} />}
          >
            <ErpStack>
              {(status === 'active' || instalments.length > 0) && (
                <ErpSection
                  title="Still to come off pay"
                  icon={CalendarClockIcon}
                  landmark
                  padded
                  stack="tight"
                  count={planned.data?.total}
                  description="The first payroll run that ends on or after each day takes it. When the pay is too small, the rest waits for the next run. The last pay of someone who leaves takes everything."
                >
                  <SectionLoadFailed
                    kind={loadFailureKind([{ data: planned.data, error: plannedError }])}
                    what="the deductions"
                    error={plannedError}
                    onRetry={planned.reload}
                  />
                  {planned.data?.truncated && (
                    <p className={cn(chromeText.sm, 'text-warn')}>
                      The deduction schedule is incomplete. Refresh it before making a change.
                    </p>
                  )}
                  {loadFailureKind([{ data: planned.data, error: plannedError }]) !== 'card' && (
                    <DataTable
                      label="Deductions still to come"
                      columns={planColumns}
                      rows={instalments}
                      rowKey={(r, i) => String(r.id ?? i)}
                      loading={planned.loading}
                      failed={plannedError !== null}
                      footer={
                        instalments.length > 0 && (
                          <tr>
                            <th scope="row" className="text-start">
                              {planComplete ? 'Planned total' : 'Loaded deductions'}
                            </th>
                            <td className="erp-num font-semibold">{money(plannedTotal)}</td>
                          </tr>
                        )
                      }
                      empty={{
                        icon: <CalendarClockIcon />,
                        title: 'Nothing left to plan',
                        hint: 'The rest is on a payroll run that is waiting for approval.',
                      }}
                    />
                  )}
                </ErpSection>
              )}
              <ErpSection
                title="History"
                icon={HistoryIcon}
                landmark
                padded
                stack="tight"
                count={entries.data?.total}
                description="What was paid out, and what came back."
              >
                <SectionLoadFailed
                  kind={loadFailureKind([{ data: entries.data, error: entriesError }])}
                  what="the history"
                  error={entriesError}
                  onRetry={entries.reload}
                />
                {entries.data?.truncated && (
                  <p className={cn(chromeText.sm, 'text-warn')}>
                    The history is incomplete. Refresh it before undoing an entry.
                  </p>
                )}
                {history.length > 0 && (
                  <ErpToolbar
                    label="Loan history filters"
                    start={
                      <>
                        <SearchField
                          label="Search loan history"
                          placeholder="Reference, reason or payment method"
                          value={query}
                          onChange={setQuery}
                          onClear={() => setQuery('')}
                          className="w-56 max-w-full"
                        />
                        <select
                          aria-label="Entry type"
                          className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                          value={kind}
                          onChange={(event) => setKind(event.target.value)}
                        >
                          <option value="">All entries</option>
                          {kinds.map((value) => (
                            <option key={value} value={value}>
                              {loanEntryKind(value).label}
                            </option>
                          ))}
                        </select>
                        <select
                          aria-label="History order"
                          className={cn(INPUT_CLS, 'erp-select w-40 max-w-full')}
                          value={order}
                          onChange={(event) => setOrder(event.target.value)}
                        >
                          <option value="newest">Newest first</option>
                          <option value="oldest">Oldest first</option>
                        </select>
                      </>
                    }
                    end={
                      <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
                        {formatCount(visibleHistory.length)} of {formatCount(history.length)}{' '}
                        entries
                      </span>
                    }
                  />
                )}
                {loadFailureKind([entries]) !== 'card' && (
                  <DataTable
                    label="History of this loan"
                    columns={historyColumns}
                    rows={visibleHistory}
                    rowKey={(r, i) => String(r.id ?? i)}
                    loading={entries.loading}
                    failed={entries.error !== null}
                    empty={
                      history.length
                        ? noMatchesEmpty({ query, onClear: clearHistory })
                        : {
                            icon: <HistoryIcon />,
                            title: 'No money has moved yet',
                            hint: 'Once approved, pay it out from here.',
                          }
                    }
                  />
                )}
              </ErpSection>
            </ErpStack>
          </SplitView>
        </ErpStack>
      )}
      {open?.sheet === 'pay-out' &&
        can('payroll_runs:edit') &&
        status === 'approved' &&
        loanReady && (
          <PayOutSheet key={open.key} {...sheetProps} amount={num(record?.['principal'])} />
        )}
      {open?.sheet === 'repayment' &&
        can('payroll_runs:edit') &&
        status === 'active' &&
        loanReady &&
        planComplete && (
          <RepaymentSheet
            key={open.key}
            {...sheetProps}
            repaymentId={open.key}
            owed={availableBalance}
          />
        )}
      {open?.sheet === 'reschedule' &&
        can('payroll_runs:approve') &&
        status === 'active' &&
        loanReady &&
        planComplete && (
          <RescheduleSheet
            key={open.key}
            {...sheetProps}
            monthly={num(record?.['installment_amount'])}
            nextDate={text(next?.['effective_date']).slice(0, 10)}
            planned={availableBalance}
          />
        )}
      {undoing && can('payroll_runs:approve') && undoable.has(String(undoing.id)) && (
        <UndoEntrySheet
          entryId={String(undoing.id ?? '')}
          what={`${loanEntryKind(undoing['entry_type']).label}, ${day(undoing['entry_date'])}, ${money(Math.abs(num(undoing['amount'])))}`}
          onClose={() => setUndoing(null)}
          onDone={reload}
        />
      )}
    </ErpPage>
  );
}
