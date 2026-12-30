import { useMemo, useState } from 'react';
import { Building2Icon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { currencyMinorUnits, formatDate, formatList, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import {
  otherCurrencies,
  takesOut,
  usableRates,
  type ConsolidatedStatements,
} from '../lib/consolidated';
import { sideBySide } from '../lib/costCenters';
import { financePath } from '../lib/links';
import {
  BETWEEN_THEM,
  CompanyChoice,
  ConsolidatedMismatches,
  ConsolidatedTrialBalance,
  RateField,
} from '../components/ConsolidatedParts';
import { StatementColumns } from '../components/CostCenterTables';
import { Notice } from '../components/Notice';
import { PeriodControls } from '../components/PeriodControls';
import { PanelSkeleton } from '../components/ReportParts';
import { usePeriodRange } from '../components/usePeriodRange';

/**
 * The profit and loss and the trial balance of several companies side by side
 * with their sum (`getConsolidatedStatements`), for a person who may read the
 * statements of each. What marked companies owe and sold each other is taken
 * out as far as both say the same; the page says what is not.
 */
export default function ConsolidatedPage() {
  const openCurrency = useErpCurrency();
  const period = usePeriodRange('ytd', 'off');
  const { from, to } = period.range;
  const [chosen, setChosen] = useState<readonly string[]>([]);
  const [typed, setTyped] = useState<Readonly<Record<string, string>>>({});
  const [drafts, setDrafts] = useState<Readonly<Record<string, string>>>({});
  const rates = useMemo(() => usableRates(typed), [typed]);

  const report = useReviewResource<ConsolidatedStatements>(
    period.problem
      ? null
      : `fn:getConsolidatedStatements:${from}:${to}:${chosen.join(',')}:${JSON.stringify(rates)}`,
    (signal) =>
      callErpFunction(
        'getConsolidatedStatements',
        { company_ids: chosen, date_from: from, date_to: to, rates },
        signal,
      ),
    { keepPrevious: 'fn:getConsolidatedStatements' },
  );
  const data = report.data;
  const currency = data?.currency ?? openCurrency;
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const included = data?.companies.filter((c) => c.included) ?? [];
  const names = included.map((c) => c.name);
  const eliminated = data !== undefined && takesOut(data);
  const lines = useMemo(
    () =>
      data && data.profit_loss.length > 0
        ? sideBySide([
            ...data.profit_loss,
            ...(eliminated ? [data.elimination_profit_loss] : []),
            data.total_profit_loss,
          ])
        : [],
    [data, eliminated],
  );
  const foreign = data ? otherCurrencies(data.companies, data.currency) : [];
  const sameCurrency = data?.companies.filter((c) => c.currency === currency) ?? [];
  const stale = report.lastError || report.error;
  const pendingRate = foreign.some(({ currency: code }) => {
    const draft = drafts[code] ?? '';
    return draft !== (typed[code] ?? '') || (draft !== '' && !rates[code]);
  });
  const exportDisabled = Boolean(
    period.problem ||
    report.loading ||
    stale ||
    pendingRate ||
    included.length !== data?.profit_loss.length,
  );
  const alone = data && data.companies.length < 2;
  const headers = [...names, ...(eliminated ? [BETWEEN_THEM] : []), 'Total'];

  return (
    <ErpPage
      icon={Building2Icon}
      eyebrow="Finance"
      title="Companies together"
      description="The profit and loss and the trial balance of your companies, side by side and added up."
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={financePath('between-companies')}>
            Between companies
          </ButtonLink>
          <RefreshButton
            updatedAt={report.updatedAt ?? null}
            loading={report.loading}
            onClick={report.reload}
          />
        </>
      }
    >
      <ErpStack>
        <PeriodControls period={period} withCompare={false} />

        {report.error && !data ? (
          <LoadFailed
            title="Could not add the companies up"
            error={report.error}
            onRetry={() => {
              // A company the reader lost access to would fail every retry.
              if (chosen.length > 0) setChosen([]);
              else report.reload();
            }}
          />
        ) : !data ? (
          period.problem ? null : (
            <PanelSkeleton label="Loading the companies" lines={6} />
          )
        ) : alone ? (
          <EmptyState
            className="py-8"
            icon={<Building2Icon />}
            title="Only one company to show"
            hint={
              data.unreadable > 0
                ? 'You cannot read the financial statements of your other companies. Ask an administrator for a role in them that shows journals.'
                : 'Add another company to this workspace to see them together.'
            }
          />
        ) : (
          <>
            <Notice tone="warn">
              {eliminated
                ? 'What these companies owe and sold each other is taken out where both say the same. Profit on goods one sold the other and that are still in stock is not, so check stock bought between companies before you give the figures to a bank or a tax office.'
                : 'Nothing is taken out for what these companies owe or sold each other. Mark them as each other’s customer and supplier under Between companies, or the totals can be too high.'}
              {data.outside_links > 0 &&
                ' Amounts with a company that is left out here are still in the totals.'}
            </Notice>
            <ErpSection
              title="Companies"
              description={
                data.unreadable > 0
                  ? `${data.unreadable} more ${data.unreadable === 1 ? 'company is' : 'companies are'} left out: you cannot read ${data.unreadable === 1 ? 'its' : 'their'} financial statements.`
                  : undefined
              }
              landmark
            >
              <ErpStack tight className="p-3">
                <div className="flex flex-wrap gap-2">
                  <Btn variant="quiet" disabled={chosen.length === 0} onClick={() => setChosen([])}>
                    All companies
                  </Btn>
                  {sameCurrency.length > 0 && sameCurrency.length < data.companies.length && (
                    <Btn variant="quiet" onClick={() => setChosen(sameCurrency.map((c) => c.id))}>
                      Only {currency} companies
                    </Btn>
                  )}
                  {Object.values(drafts).some(Boolean) && (
                    <Btn
                      variant="quiet"
                      onClick={() => {
                        setDrafts({});
                        setTyped({});
                      }}
                    >
                      Reset rates
                    </Btn>
                  )}
                </div>
                <CompanyChoice
                  companies={data.companies}
                  chosen={chosen.length > 0 ? chosen : included.map((c) => c.id)}
                  onChange={setChosen}
                />
                {foreign.length > 0 && (
                  <div className="flex flex-wrap items-start gap-3">
                    {foreign.map((c) => (
                      <RateField
                        key={c.currency}
                        company={c}
                        currency={data.currency}
                        typed={typed[c.currency] ?? ''}
                        draft={drafts[c.currency] ?? ''}
                        onChange={(text) => setDrafts((now) => ({ ...now, [c.currency]: text }))}
                        day={c.rate_day ? formatDate(c.rate_day) : ''}
                        onCommit={(text) => setTyped((now) => ({ ...now, [c.currency]: text }))}
                      />
                    ))}
                  </div>
                )}
              </ErpStack>
            </ErpSection>
            {stale && (
              <Notice tone="warn">{stale} Refresh the statements before downloading.</Notice>
            )}
            {report.loading && <Notice>Updating the statements…</Notice>}
            {pendingRate && (
              <Notice>Apply the rate with Enter or leave the field to update the figures.</Notice>
            )}
            {data.missing_rates.length > 0 ? (
              <Notice tone="warn">
                {`Enter a rate for ${formatList(data.missing_rates)} to add these companies up.`}
              </Notice>
            ) : data.trial_balance.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<Building2Icon />}
                title="Nothing posted in this period"
                hint="Choose a longer period to see the companies’ figures."
              />
            ) : (
              <>
                <StatementColumns
                  title="Profit and loss"
                  label="Profit and loss of the companies"
                  description={
                    foreign.length > 0
                      ? `Every amount is in ${data.currency}, at one rate per currency.`
                      : 'Every line adds up to the total.'
                  }
                  actions={
                    <ReportCsvButton
                      title={`Companies together profit and loss ${from} ${to}`}
                      header={['Line', ...headers]}
                      rows={() =>
                        lines.map((line) => [
                          line.kind === 'heading' ? line.label.toUpperCase() : line.label,
                          ...line.amounts.map((a) => (a === null ? '' : a.toFixed(decimals))),
                        ])
                      }
                      disabled={exportDisabled || lines.length === 0}
                    />
                  }
                  headers={headers}
                  lines={lines}
                  money={money}
                />
                {data.mismatches.length > 0 && <ConsolidatedMismatches report={data} />}
                <ConsolidatedTrialBalance
                  exportDisabled={exportDisabled}
                  report={data}
                  headers={names}
                  eliminated={eliminated}
                  title={`Companies together trial balance ${from} ${to}`}
                  decimals={decimals}
                  money={money}
                />
              </>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
