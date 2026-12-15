import { useMemo, useState } from 'react';
import {
  BadgeCheck,
  CalendarClock,
  FilePlus2,
  FileSpreadsheet,
  Percent,
  Send,
  Sigma,
} from 'lucide-react';
import { chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { financePath } from '../lib/links';
import { num } from '../lib/statements';
import {
  FILING_FREQUENCIES,
  TAX_RETURN_TYPES,
  filingFrequencyOrDefault,
  filingPeriods,
  filingRows,
  filingSummary,
  type FilingFrequency,
  type FilingRow,
  type TaxReturn,
  type TaxReturnType,
} from '../lib/taxFiling';
import { filingColumns } from '../ui/filingColumns';
import { statementPayload } from '../ui/useStatement';
import { useUrlParams } from '../ui/useUrlParams';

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

const RETURN_FIELDS = [
  'report_code',
  'report_type',
  'period_start',
  'period_end',
  'net_tax',
  'status',
];
const PAST_PERIODS: Readonly<Record<FilingFrequency, number>> = { quarterly: 4, monthly: 6 };

/**
 * The tax filing calendar: the period in progress with the tax it has built
 * up so far (`getTaxSummary`), and each finished period with its return
 * (generated from the ledger, filed, accepted) and what to do next.
 */
export default function TaxCompliancePage() {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [params, set] = useUrlParams();
  const today = localIsoDay();
  const type: TaxReturnType = params.get('type') === 'sales_tax' ? 'sales_tax' : 'vat_return';
  const [busy, setBusy] = useState<string | null>(null);

  const setting = useErpResource<string | null>(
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

  const returns = useErpResource<readonly TaxReturn[]>(
    'entity:TaxReport:filing-calendar',
    async (signal) => {
      const page = await listEntities('TaxReport', {
        sort: '-period_end',
        size: 100,
        fields: RETURN_FIELDS,
        signal,
      });
      return page.items as unknown as readonly TaxReturn[];
    },
  );
  const periods = useMemo(
    () => filingPeriods(frequency, today, PAST_PERIODS[frequency]),
    [frequency, today],
  );
  const rows = useMemo(
    () => filingRows(periods, returns.data ?? [], type, today),
    [periods, returns.data, type, today],
  );
  const summary = useMemo(
    () => filingSummary(rows, returns.data ?? [], type, today),
    [rows, returns.data, type, today],
  );
  const open = periods[0];
  const accruing = useErpResource<TaxSummary>(
    open ? `fn:getTaxSummary:${open.start}:${today}` : null,
    (signal) =>
      callErpFunction<TaxSummary>('getTaxSummary', statementPayload(open?.start, today), signal),
  );

  const move = async (row: FilingRow, fn: 'submitTaxReport' | 'approveTaxReport') => {
    const id = row.taxReturn?.id;
    if (!id) return;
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
      setBusy(null);
    }
  };

  const canGenerate = can('taxreport:create');
  const canFile = can('taxreport:edit');
  const generatePath = (row: FilingRow) =>
    financePath('generate-tax-return', { type, start: row.start, end: row.end });

  const columns = filingColumns({
    money,
    canGenerate,
    canFile,
    busy,
    generatePath,
    onMove: (row, fn) => void move(row, fn),
  });

  const t = accruing.data;

  return (
    <ErpPage
      icon={FileSpreadsheet}
      eyebrow="Finance"
      title="Tax compliance"
      description="Each filing period with its return: generate it from the ledger once the period ends, file it, and record it accepted."
      actions={
        <>
          {canGenerate && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('generate-tax-return', { type })}
              icon={<FilePlus2 className="size-3.5" />}
            >
              Generate a return
            </ButtonLink>
          )}
          <ButtonLink size="sm" variant="quiet" to={financePath('tax-returns')}>
            All returns
          </ButtonLink>
          <RefreshButton
            updatedAt={[returns.updatedAt, ...(open ? [accruing.updatedAt] : [])]}
            loading={returns.loading || accruing.loading}
            onClick={() => {
              returns.reload();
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
                value={type}
                onChange={(next) =>
                  set({ type: next === 'vat_return' ? '' : next }, { push: true })
                }
              />
              <Segments<FilingFrequency>
                label="Filing frequency"
                options={FILING_FREQUENCIES}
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

        {returns.loading && !returns.data ? (
          <KpiStripSkeleton count={5} />
        ) : returns.error && !returns.data ? null : (
          <KpiRow label="Tax compliance summary" busy={returns.loading || accruing.loading}>
            <StatTile
              icon={Sigma}
              label={open ? `Net tax so far, ${open.label}` : 'Net tax so far'}
              value={t ? money(num(t.net_tax_liability)) : accruing.error ? '—' : '…'}
              hint={
                t
                  ? `${money(num(t.output_tax_collected))} collected less ${money(num(t.input_tax_paid))} paid`
                  : accruing.error
                    ? 'Tax summary unavailable'
                    : undefined
              }
            />
            <StatTile
              icon={CalendarClock}
              label="Returns to generate"
              value={formatCount(summary.toGenerate)}
              tone={summary.toGenerate > 0 ? 'bad' : 'good'}
              hint="Finished periods without a return"
            />
            <StatTile
              icon={Send}
              label="Waiting to be filed"
              value={formatCount(summary.toFile)}
              tone={summary.toFile > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              icon={BadgeCheck}
              label="Filed, not yet accepted"
              value={formatCount(summary.awaitingAcceptance)}
            />
            <StatTile
              icon={Percent}
              label={`Filed in ${today.slice(0, 4)}`}
              value={money(summary.filedThisYear)}
              hint="Net tax on filed and accepted returns"
            />
          </KpiRow>
        )}

        {returns.error && !returns.data ? (
          <LoadFailed
            title="Could not load the tax returns"
            error={returns.error}
            onRetry={returns.reload}
          />
        ) : (
          <ErpSection
            title="Filing calendar"
            count={returns.data ? rows.length : undefined}
            description={`${frequency === 'monthly' ? 'Monthly' : 'Quarterly'} periods, the one in progress first.`}
            landmark
            resetKeys={[type, frequency]}
          >
            <DataTable
              label="Tax filing calendar"
              columns={columns}
              rows={rows}
              rowKey={(row) => row.key}
              loading={returns.loading}
              failed={returns.error !== null}
              empty={{
                icon: <FileSpreadsheet />,
                title: 'No filing periods',
                hint: 'Periods appear for the filing frequency picked above.',
              }}
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
