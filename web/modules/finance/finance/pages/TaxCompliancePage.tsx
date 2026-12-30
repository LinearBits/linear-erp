import { useMemo, useRef, useState } from 'react';
import {
  BadgeCheckIcon,
  BanknoteIcon,
  CalendarClockIcon,
  FilePlus2Icon,
  FileSpreadsheetIcon,
  PercentIcon,
  SendIcon,
  SigmaIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { financePath } from '../lib/links';
import { companyDay } from '../lib/periods';
import { num } from '../lib/statements';
import {
  FILING_FREQUENCIES,
  FILING_STATE_LABELS,
  TAX_RETURN_TYPES,
  filingFrequencyOrDefault,
  filingPeriods,
  filingRows,
  filingSummary,
  taxReturnType,
  type FilingFrequency,
  type FilingRow,
  type FilingState,
  type TaxReturn,
  type TaxReturnType,
} from '../lib/taxFiling';
import {
  TAX_DUE_FIELDS,
  TAX_DUE_LABELS,
  taxDue,
  taxDueRows,
  taxDueTotals,
  type TaxDueReturn,
} from '../lib/taxDue';
import type { WithholdingReport } from '../lib/withholding';
import { filingColumns } from '../components/filingColumns';
import { TaxDueSection } from '../components/TaxDueSection';
import { statementPayload } from '../components/useStatement';
import { useUrlParams } from '../components/useUrlParams';

const STATES: readonly FilingState[] = ['open', 'to-generate', 'draft', 'submitted', 'approved'];

/** `getTaxSummary`: output tax less input tax for a window. */
interface TaxSummary {
  readonly output_tax_collected?: number;
  readonly input_tax_paid?: number;
  readonly net_tax_liability?: number;
  readonly taxable_sales?: number;
  readonly effective_tax_rate?: string;
  readonly sales_invoice_count?: number;
  readonly purchase_invoice_count?: number;
}

const PAST_PERIODS: Readonly<Record<FilingFrequency, number>> = { quarterly: 4, monthly: 6 };

/**
 * The tax filing calendar: the period in progress with the tax it has built
 * up so far (`getTaxSummary`), and each finished period with its return
 * (generated from the ledger, filed, accepted) and what to do next. Filed
 * returns with money still to move are listed above it, with their payments.
 */
export default function TaxCompliancePage() {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [params, set] = useUrlParams();
  const today = companyDay(useErpCompany()?.timezone);
  const type = taxReturnType(params.get('type'));
  const withholding = type === 'withholding';
  const saving = useRef(false);
  const [busy, setBusy] = useState<string | null>(null);
  const status = STATES.find((state) => state === params.get('status')) ?? 'all';

  const search = params.get('q') ?? '';
  const term = search.trim().toLowerCase();
  const extended = params.get('history') === 'two-years';
  const setting = useReviewResource<string | null>(
    can('systemsetting:view') ? 'entity:SystemSetting:tax-filing-frequency' : null,
    async (signal) => {
      const page = await listEntities('SystemSetting', {
        filter: { category: 'tax', setting_key: 'filing_frequency' },
        size: 1,
        fields: ['setting_key', 'setting_value'],
        signal,
      });
      const value = page.items[0]?.['setting_value'];
      return typeof value === 'string' ? value : null;
    },
  );
  const rawFrequency = params.get('frequency');
  const savedFrequency = filingFrequencyOrDefault(setting.data);
  const frequency: FilingFrequency =
    rawFrequency === 'monthly' || rawFrequency === 'quarterly' ? rawFrequency : savedFrequency;

  const periods = useMemo(
    () =>
      filingPeriods(
        frequency,
        today,
        extended ? (frequency === 'monthly' ? 24 : 8) : PAST_PERIODS[frequency],
      ),
    [frequency, today, extended],
  );
  const yearStart = `${today.slice(0, 4)}-01-01`;
  const oldestPeriod = periods[periods.length - 1]?.start ?? yearStart;
  const from = oldestPeriod < yearStart ? oldestPeriod : yearStart;
  const returns = useReviewResource<readonly TaxReturn[]>(
    `entity:TaxReport:filing-calendar:${type}:${from}`,
    async (signal) => {
      const result = await collectPages((page, size) =>
        listEntities('TaxReport', {
          filter: { report_type: type, period_end: { $gte: from } },
          sort: '-period_end',
          page,
          size,
          fields: [...TAX_DUE_FIELDS],
          signal,
        }),
      );
      if (result.truncated)
        throw new Error(
          'Only part of the filing history loaded. Open All returns to verify the records or retry.',
        );
      return result.items as unknown as readonly TaxReturn[];
    },
  );
  // What is unpaid is listed whatever the tax, period or frequency above.
  const filed = useReviewResource<readonly TaxDueReturn[]>(
    'entity:TaxReport:tax-due',
    async (signal) => {
      const result = await collectPages((page, size) =>
        listEntities('TaxReport', {
          filter: { status: { $in: ['submitted', 'approved'] } },
          sort: '-period_end',
          page,
          size,
          fields: [...TAX_DUE_FIELDS],
          signal,
        }),
      );
      if (result.truncated) throw new Error('Only part of the filed returns loaded.');
      return result.items as unknown as readonly TaxDueReturn[];
    },
  );
  const dueRows = useMemo(() => taxDueRows(filed.data ?? [], today), [filed.data, today]);
  const dueTotals = useMemo(() => taxDueTotals(dueRows), [dueRows]);
  const rows = useMemo(
    () => filingRows(periods, returns.data ?? [], type, today),
    [periods, returns.data, type, today],
  );
  const summary = useMemo(
    () => filingSummary(rows, returns.data ?? [], type, today),
    [rows, returns.data, type, today],
  );
  const matches = rows.filter(
    (row) =>
      !term ||
      [row.label, row.start, row.end, row.taxReturn?.report_code].some((text) =>
        text?.toLowerCase().includes(term),
      ),
  );
  const visible = status === 'all' ? matches : matches.filter((row) => row.state === status);
  const open = periods[0];
  const summaryOf = useReviewResource<TaxSummary>(
    open && !withholding ? `fn:getTaxSummary:${open.start}:${today}` : null,
    (signal) =>
      callErpFunction<TaxSummary>('getTaxSummary', statementPayload(open?.start, today), signal),
  );
  const deducted = useReviewResource<WithholdingReport>(
    open && withholding ? `fn:getWithholdingReport:supplier:${open.start}:${today}` : null,
    (signal) =>
      callErpFunction<WithholdingReport>(
        'getWithholdingReport',
        { side: 'supplier', ...statementPayload(open?.start, today) },
        signal,
      ),
  );
  const accruing = withholding ? deducted : summaryOf;

  const move = async (row: FilingRow, fn: 'submitTaxReport' | 'approveTaxReport') => {
    const id = row.taxReturn?.id;
    if (!id || !canFile || busy || saving.current || !ready) return;
    saving.current = true;
    setBusy(id);
    try {
      await callErpFunction(fn, { id });
      toast.push(
        fn === 'submitTaxReport' ? 'Return marked filed' : 'Return marked accepted',
        'success',
      );
      invalidateErpResources('entity:TaxReport:');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not update the return.',
        'error',
      );
    } finally {
      saving.current = false;
      setBusy(null);
    }
  };

  const canGenerate = can('taxreport:create');
  const canFile = can('taxreport:edit');
  const filingError = returns.error || returns.lastError;
  const dueError = filed.error || filed.lastError;
  const ready = !!returns.data && !filingError && !returns.loading;
  const generatePath = (row: FilingRow) =>
    financePath('generate-tax-return', { type, start: row.start, end: row.end });

  const columns = filingColumns({
    money,
    today,
    canGenerate: canGenerate && ready,
    canFile: canFile && ready,
    busy,
    generatePath,
    onMove: (row, fn) => void move(row, fn),
  });

  const t = summaryOf.data;
  const soFar = withholding ? deducted.data?.withheld : t && num(t.net_tax_liability);

  return (
    <ErpPage
      icon={FileSpreadsheetIcon}
      eyebrow="Finance"
      title="Tax compliance"
      description="Each filing period with its return: generate it from the ledger once the period ends, file it, record it accepted, and record its payment."
      actions={
        <>
          {canGenerate && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('generate-tax-return', { type })}
              icon={<FilePlus2Icon className="size-3.5" />}
            >
              Generate a return
            </ButtonLink>
          )}
          <ButtonLink size="sm" variant="quiet" to={financePath('tax-returns')}>
            All returns
          </ButtonLink>
          <ScheduleReportLink report="tax_summary" />
          <RefreshButton
            updatedAt={[returns.updatedAt, filed.updatedAt, ...(open ? [accruing.updatedAt] : [])]}
            loading={returns.loading || filed.loading || accruing.loading}
            onClick={() => {
              returns.reload();
              filed.reload();
              accruing.reload();
              setting.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Tax and filing frequency"
          print="params"
          start={
            <>
              <Segments<TaxReturnType>
                label="Tax"
                options={TAX_RETURN_TYPES}
                disabled={busy !== null}
                value={type}
                onChange={(next) =>
                  set({ type: next === 'vat_return' ? '' : next }, { push: true })
                }
              />
              <Segments<FilingFrequency>
                label="Filing frequency"
                options={FILING_FREQUENCIES}
                disabled={busy !== null}
                value={frequency}
                onChange={(next) =>
                  set({ frequency: next === savedFrequency ? '' : next }, { push: true })
                }
              />
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {setting.data !== undefined && frequency === savedFrequency
                  ? 'As set in the tax settings'
                  : frequency === savedFrequency
                    ? 'Quarterly unless the tax settings say otherwise'
                    : 'Viewing another frequency than the tax settings'}
              </span>
            </>
          }
        />

        {setting.error && (
          <RefreshFailed
            quiet
            what="the filing frequency"
            error={setting.error}
            onRetry={setting.reload}
          />
        )}
        {filingError && returns.data && (
          <RefreshFailed
            quiet
            what="the latest tax returns"
            error={filingError}
            onRetry={returns.reload}
          />
        )}
        {dueError && filed.data && (
          <RefreshFailed
            quiet
            what="the tax still to pay"
            error={dueError}
            onRetry={filed.reload}
          />
        )}
        {accruing.error && (
          <RefreshFailed
            quiet
            what="the current tax summary"
            error={accruing.error}
            onRetry={accruing.reload}
          />
        )}
        {returns.loading && !returns.data ? (
          <KpiStripSkeleton count={6} />
        ) : filingError && !returns.data ? null : (
          <KpiRow label="Tax compliance summary" busy={returns.loading || accruing.loading}>
            <StatTile
              icon={SigmaIcon}
              label={`${withholding ? 'Tax deducted' : 'Net tax'} so far${open ? `, ${open.label}` : ''}`}
              value={soFar === undefined ? (accruing.error ? '—' : '…') : money(soFar)}
              hint={
                withholding
                  ? 'Held back from suppliers and owed to the tax authority'
                  : t
                    ? `${money(num(t.output_tax_collected))} collected less ${money(num(t.input_tax_paid))} paid`
                    : accruing.error
                      ? 'Tax summary unavailable'
                      : undefined
              }
              to={withholding ? financePath('withholding-tax') : undefined}
            />
            <StatTile
              icon={CalendarClockIcon}
              label="Returns to generate"
              value={formatCount(summary.toGenerate)}
              tone={summary.toGenerate > 0 ? 'bad' : 'good'}
              hint="Finished periods without a return"
            />
            <StatTile
              icon={SendIcon}
              label="Waiting to be filed"
              value={formatCount(summary.toFile)}
              tone={summary.toFile > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              icon={BadgeCheckIcon}
              label="Filed, not yet accepted"
              value={formatCount(summary.awaitingAcceptance)}
            />
            <StatTile
              icon={BanknoteIcon}
              label="Tax to pay"
              value={filed.data ? money(dueTotals.toPay) : filed.error ? '—' : '…'}
              tone={dueTotals.overdue > 0 ? 'bad' : dueTotals.toPay > 0 ? 'warn' : 'neutral'}
              hint={
                dueTotals.overdue > 0
                  ? `${countOf(dueTotals.overdue, 'return')} past the due date`
                  : dueTotals.toReceive > 0
                    ? `${money(dueTotals.toReceive)} to be refunded`
                    : 'On filed returns'
              }
            />
            <StatTile
              icon={PercentIcon}
              label={`Filed in ${today.slice(0, 4)}`}
              value={money(summary.filedThisYear)}
              hint="Net tax on filed and accepted returns"
            />
          </KpiRow>
        )}

        {dueError && !filed.data ? (
          <LoadFailed
            title="Could not load the tax still to pay"
            error={dueError}
            onRetry={filed.reload}
          />
        ) : (
          <TaxDueSection
            rows={dueRows}
            loading={filed.loading}
            failed={Boolean(dueError)}
            money={money}
            canPay={canFile && can('payment:create') && !!filed.data && !filed.loading && !dueError}
          />
        )}

        {filingError && !returns.data ? (
          <LoadFailed
            title="Could not load the tax returns"
            error={filingError}
            onRetry={returns.reload}
          />
        ) : (
          <ErpSection
            title="Filing calendar"
            count={returns.data ? visible.length : undefined}
            description={`${frequency === 'monthly' ? 'Monthly' : 'Quarterly'} periods, the one in progress first.`}
            landmark
            resetKeys={[type, frequency]}
            actions={
              <ReportCsvButton
                title={type + ' ' + frequency + ' filing calendar'}
                header={[
                  'Tax',
                  'Period',
                  'From',
                  'To',
                  'Return',
                  'Filing status',
                  'Net tax',
                  'Currency',
                  'Due date',
                  'Payment status',
                  'Outstanding',
                ]}
                disabled={!ready || !visible.length || busy !== null}
                rows={() =>
                  visible.map((row) => {
                    const report = row.taxReturn;
                    const due = report && taxDue(report, today);
                    return [
                      type,
                      row.label,
                      row.start,
                      row.end,
                      report?.report_code ?? '',
                      FILING_STATE_LABELS[row.state],
                      String(report?.net_tax ?? ''),
                      currency ?? '',
                      report?.due_date?.slice(0, 10) ?? '',
                      due ? TAX_DUE_LABELS[due.state] : '',
                      due ? String(due.refund ? -due.outstanding : due.outstanding) : '',
                    ];
                  })
                }
              />
            }
          >
            <ErpToolbar
              label="Filing history"
              print="params"
              start={
                <>
                  <SearchField
                    label="Find filing periods"
                    placeholder="Period, date or return number"
                    value={search}
                    onChange={(q) => set({ q })}
                  />
                  <select
                    aria-label="Filing history range"
                    value={extended ? 'two-years' : ''}
                    disabled={busy !== null}
                    className={cn(INPUT_CLS, 'w-auto')}
                    onChange={(e) => set({ history: e.target.value }, { push: true })}
                  >
                    <option value="">
                      Last {PAST_PERIODS[frequency]}{' '}
                      {frequency === 'monthly' ? 'months' : 'quarters'}
                    </option>
                    <option value="two-years">Last two years</option>
                  </select>
                </>
              }
            />
            <ErpToolbar
              label="Filter filing periods"
              print="params"
              start={
                <Segments<FilingState | 'all'>
                  label="Filing status"
                  value={status}
                  disabled={busy !== null || !returns.data}
                  onChange={(next) => set({ status: next === 'all' ? '' : next }, { push: true })}
                  options={[
                    {
                      value: 'all',
                      label: 'All',
                      count: returns.data ? matches.length : undefined,
                    },
                    ...STATES.map((state) => ({
                      value: state,
                      label: state === 'draft' ? 'Draft' : FILING_STATE_LABELS[state],
                      count: returns.data
                        ? matches.filter((row) => row.state === state).length
                        : undefined,
                    })),
                  ]}
                />
              }
            />
            <DataTable
              label="Tax filing calendar"
              columns={columns}
              rows={visible}
              rowKey={(row) => row.key}
              loading={returns.loading}
              failed={Boolean(filingError)}
              empty={{
                icon: <FileSpreadsheetIcon />,
                title: term
                  ? 'No matching filing periods'
                  : status === 'all'
                    ? 'No filing periods'
                    : 'No periods match this status',
                hint: term
                  ? 'Try a different period or return number.'
                  : status === 'all'
                    ? 'Periods appear for the filing frequency picked above.'
                    : 'Try another status or filing frequency.',
                action: (term || status !== 'all') && (
                  <Btn
                    size="sm"
                    variant="quiet"
                    onClick={() => set({ status: '', q: '' }, { push: true })}
                  >
                    Show all periods
                  </Btn>
                ),
              }}
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
