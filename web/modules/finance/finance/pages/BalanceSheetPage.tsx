import { useMemo, useState } from 'react';
import { Building2Icon, GaugeIcon, LandmarkIcon, ScaleIcon, WalletIcon } from 'lucide-react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import {
  countOf,
  currencyMinorUnits,
  formatDecimal,
  formatList,
  formatMoney,
} from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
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
const COMPARISONS = [...COMPARE_DAY_MODES, { value: 'custom', label: 'Choose date' }] as const;

/**
 * The balance sheet on a day (`getBalanceSheet`): assets against liabilities
 * and equity, this fiscal year's profit included, beside an earlier day.
 */
export default function BalanceSheetPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const [showAmountChange, setShowAmountChange] = useState(false);
  const money = (value: number) => formatMoney(value, currency);
  const [params, set] = useUrlParams();
  const today = localIsoDay();
  const rawAsOf = params.get('as_of') ?? '';
  const asOf = isIsoDay(rawAsOf) ? rawAsOf : today;
  const rawCompare = params.get('compare');
  const compare: CompareMode | 'custom' =
    rawCompare === 'custom' ? 'custom' : isCompareMode(rawCompare) ? rawCompare : 'previous';
  const against = params.get('against') ?? '';
  const badComparison = compare === 'custom' && (!isIsoDay(against) || against >= asOf);
  const previousDay =
    compare === 'custom' ? (badComparison ? null : against) : comparisonDay(asOf, compare);
  const preset = AS_OF_PRESETS.find((p) => asOfPresetDay(p.value, today) === asOf)?.value;

  const current = useStatement<BalanceSheet>('getBalanceSheet', { to: asOf });
  const previous = useStatement<BalanceSheet>(
    'getBalanceSheet',
    previousDay ? { to: previousDay } : null,
  );
  const sheet = current.data;
  const before = previousDay ? previous.data : undefined;
  const lines = useMemo(
    () => (sheet ? balanceSheetLines(sheet, before ?? null, decimals) : []),
    [sheet, before, decimals],
  );
  const currentHeader = dayMediumLabel(asOf);
  const previousHeader = previousDay ? dayMediumLabel(previousDay) : undefined;
  const ratio = currentRatio(sheet, decimals);
  const changeNote =
    compare === 'custom'
      ? `vs ${previousHeader ?? ''}`
      : compare === 'year'
        ? 'vs a year earlier'
        : 'vs a month earlier';
  const change = (pick: (s: BalanceSheet) => number) =>
    sheet && before ? percentChange(pick(sheet), pick(before), decimals) : null;
  const unclassified = sheet?.unclassified ?? [];
  const currentError = current.lastError ?? current.error;
  const previousError = previous.lastError ?? previous.error;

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
          previousHeader={before ? previousHeader : undefined}
          showAmountChange={showAmountChange}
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
                    outBy={
                      Math.abs(num(sheet.difference)) < 0.5 / 10 ** decimals
                        ? undefined
                        : money(Math.abs(num(sheet.difference)))
                    }
                  />
                </span>
              )}
            </>
          }
          end={
            <>
              {previousDay && compare !== 'custom' && (
                <span className={cn(chromeText.xs, 'mb-1.5 text-ink3')}>
                  Against {dayMediumLabel(previousDay)}
                </span>
              )}
              <Segments<CompareMode | 'custom'>
                label="Compare with"
                options={COMPARISONS}
                value={compare}
                onChange={(mode) =>
                  set({
                    compare: mode === 'previous' ? '' : mode,
                    against:
                      mode === 'custom'
                        ? (previousDay ?? comparisonDay(asOf, 'previous') ?? '')
                        : '',
                  })
                }
              />
              {compare === 'custom' && (
                <Field
                  label="Comparison date"
                  dense
                  className="w-48"
                  error={badComparison ? 'Choose a date before the balance sheet date.' : undefined}
                >
                  <TextInput
                    type="date"
                    value={against}
                    max={asOf}
                    onChange={(event) => set({ against: event.target.value })}
                  />
                </Field>
              )}
              {before && (
                <ErpSwitch
                  label="Show amount changes"
                  checked={showAmountChange}
                  onChange={setShowAmountChange}
                />
              )}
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
            {sheet && currentError && (
              <LoadFailed
                title="The balance sheet could not refresh"
                error={currentError}
                onRetry={current.reload}
              />
            )}
            {previousError && previousDay && (
              <LoadFailed
                title="The comparison did not load"
                error={previousError}
                onRetry={previous.reload}
              />
            )}
            <StatementTable
              label="Balance sheet"
              lines={lines}
              currency={currency}
              currentHeader={currentHeader}
              previousHeader={before ? previousHeader : undefined}
              showAmountChange={showAmountChange}
              loading={current.loading}
              failed={current.error !== null}
            />
            {sheet && (
              <AccountBalances
                searchable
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
