import { useMemo } from 'react';
import { Building2Icon, GaugeIcon, LandmarkIcon, ScaleIcon, WalletIcon } from 'lucide-react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf, formatDecimal, formatList, formatMoney } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  AS_OF_PRESETS,
  COMPARE_MODES,
  asOfPresetDay,
  comparisonDay,
  isCompareMode,
  yearStart,
  type AsOfPreset,
  type CompareMode,
} from '../lib/periods';
import { balanceSheetLines } from '../lib/statementLines';
import { currentRatio, num, percentChange, type BalanceSheet } from '../lib/statements';
import { AccountBalances } from '../components/AccountBalances';
import { Notice } from '../components/Notice';
import { BalanceChip, StatementActions } from '../components/ReportParts';
import { StatementTable } from '../components/StatementTable';
import { useStatement } from '../components/useStatement';
import { useUrlParams } from '../components/useUrlParams';

const COMPARE_DAY_MODES = COMPARE_MODES.map((m) =>
  m.value === 'previous' ? { ...m, label: 'A month earlier' } : m,
);

/**
 * The balance sheet on a day (`getBalanceSheet`): assets against liabilities
 * and equity, this fiscal year's profit included, beside an earlier day.
 */
export default function BalanceSheetPage() {
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [params, set] = useUrlParams();
  const today = localIsoDay();
  const rawAsOf = params.get('as_of') ?? '';
  const asOf = isIsoDay(rawAsOf) ? rawAsOf : today;
  const rawCompare = params.get('compare');
  const compare: CompareMode = isCompareMode(rawCompare) ? rawCompare : 'previous';
  const previousDay = comparisonDay(asOf, compare);
  const preset = AS_OF_PRESETS.find((p) => asOfPresetDay(p.value, today) === asOf)?.value;

  const current = useStatement<BalanceSheet>('getBalanceSheet', { to: asOf });
  const previous = useStatement<BalanceSheet>(
    'getBalanceSheet',
    previousDay ? { to: previousDay } : null,
  );
  const sheet = current.data;
  const before = previousDay ? previous.data : undefined;
  const lines = useMemo(
    () => (sheet ? balanceSheetLines(sheet, before ?? null) : []),
    [sheet, before],
  );
  const currentHeader = dayMediumLabel(asOf);
  const previousHeader = previousDay ? dayMediumLabel(previousDay) : undefined;
  const ratio = currentRatio(sheet);
  const changeNote = compare === 'year' ? 'vs a year earlier' : 'vs a month earlier';
  const change = (pick: (s: BalanceSheet) => number) =>
    sheet && before ? percentChange(pick(sheet), pick(before)) : null;
  const unclassified = sheet?.unclassified ?? [];

  return (
    <ErpPage
      size="large"
      icon={ScaleIcon}
      eyebrow="Finance"
      title="Balance sheet"
      description="What the company owns and owes on a day, and the equity between them, from posted journals."
      actions={
        <StatementActions
          report="balance_sheet"
          title={`Balance sheet ${asOf}`}
          lines={lines}
          currentHeader={currentHeader}
          previousHeader={previousHeader}
          loading={current.loading || previous.loading}
          updatedAt={[current.updatedAt, ...(previousDay ? [previous.updatedAt] : [])]}
          onReload={() => {
            current.reload();
            if (previousDay) previous.reload();
          }}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Balance sheet date and comparison"
          align="end"
          start={
            <>
              <Segments<AsOfPreset | 'custom'>
                label="Balance sheet date"
                options={AS_OF_PRESETS}
                value={preset ?? 'custom'}
                onChange={(value) => {
                  if (value === 'custom') return;
                  const day = asOfPresetDay(value, today);
                  set({ as_of: day === today ? '' : day });
                }}
              />
              <Field label="As of" dense className="w-40">
                <TextInput
                  type="date"
                  value={asOf}
                  onChange={(e) => set({ as_of: e.target.value === today ? '' : e.target.value })}
                />
              </Field>
              {sheet && (
                <span className="mb-1">
                  <BalanceChip
                    balanced={sheet.is_balanced}
                    outBy={money(Math.abs(num(sheet.difference)))}
                  />
                </span>
              )}
            </>
          }
          end={
            <>
              {previousDay && (
                <span className={cn(chromeText.xs, 'mb-1.5 text-ink3')}>
                  Against {dayMediumLabel(previousDay)}
                </span>
              )}
              <Segments<CompareMode>
                label="Compare with"
                options={COMPARE_DAY_MODES}
                value={compare}
                onChange={(mode) => set({ compare: mode === 'previous' ? '' : mode })}
              />
            </>
          }
        />

        {!sheet ? (
          current.error ? null : (
            <KpiStripSkeleton count={5} />
          )
        ) : (
          <KpiRow label="Balance sheet summary" busy={current.loading}>
            <StatTile
              icon={Building2Icon}
              label="Total assets"
              value={money(num(sheet.total_assets))}
              change={change((s) => num(s.total_assets))}
              changeNote={changeNote}
            />
            <StatTile
              icon={LandmarkIcon}
              label="Total liabilities"
              value={money(num(sheet.total_liabilities))}
              change={change((s) => num(s.total_liabilities))}
              changeNote={changeNote}
            />
            <StatTile
              icon={WalletIcon}
              label="Equity"
              value={money(num(sheet.total_equity))}
              tone={num(sheet.total_equity) < 0 ? 'bad' : 'neutral'}
              change={change((s) => num(s.total_equity))}
              changeNote={changeNote}
            />
            <StatTile
              icon={ScaleIcon}
              label="Working capital"
              value={money(num(sheet.total_current_assets) - num(sheet.total_current_liabilities))}
              hint="Current assets less current liabilities"
            />
            <StatTile
              icon={GaugeIcon}
              label="Current ratio"
              value={ratio === null ? '—' : formatDecimal(ratio, 2)}
              tone={ratio !== null && ratio < 1 ? 'warn' : 'neutral'}
              hint={ratio === null ? 'No current liabilities' : 'Current assets per unit owed'}
            />
          </KpiRow>
        )}

        {current.error && !sheet ? (
          <LoadFailed
            title="Could not load the balance sheet"
            error={current.error}
            onRetry={current.reload}
          />
        ) : (
          <>
            {unclassified.length > 0 && (
              <Notice tone="warn" size="xs">
                {countOf(unclassified.length, 'account')}{' '}
                {plural(unclassified.length, 'has', 'have')} postings but a type no section takes (
                {formatList(unclassified.map((a) => a.account_name))}). Fix their type in the chart
                of accounts.
              </Notice>
            )}
            {previous.error && previousDay && (
              <LoadFailed
                title="The comparison did not load"
                error={previous.error}
                onRetry={previous.reload}
              />
            )}
            <StatementTable
              label="Balance sheet"
              lines={lines}
              currency={currency}
              currentHeader={currentHeader}
              previousHeader={before ? previousHeader : undefined}
              loading={current.loading}
              failed={current.error !== null}
            />
            {sheet && (
              <AccountBalances
                accounts={sheet.accounts}
                currency={currency}
                from={sheet.fiscal_year_start || yearStart(asOf)}
                to={asOf}
              />
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
