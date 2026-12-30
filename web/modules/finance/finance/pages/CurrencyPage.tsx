import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { CoinsIcon, PlusIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { countOf, formatChange } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { currenciesOf, rateAgeDays, ratePairs, readRates } from '../lib/fxRates';
import { companyDay } from '../lib/periods';
import { financePath } from '../lib/links';
import {
  CurrencyCatalogList,
  CurrencyFormSheet,
  NEW_CURRENCY,
  type CurrencyDraft,
} from '../components/CurrencyCatalog';
import { ConvertTool, rateFormat, RevalueTool } from '../components/CurrencyTools';
import { CELL, HEAD_CELL, NUM_HEAD, PanelSkeleton } from '../components/ReportParts';
import { Sparkline } from '../components/Sparkline';
import { useUrlParams } from '../components/useUrlParams';

/** Rates older than this are flagged; documents should not convert at a stale rate. */
const STALE_DAYS = 30;

const LINK = cn(
  focusRing,
  chromeText.xs,
  'rounded font-medium text-[var(--eh-ink)] hover:underline',
);

/**
 * Exchange rates at work: every currency pair with its latest rate, move, and
 * history, beside the tools: convert an amount at the rate in force, the
 * currency catalog, and the revaluation of open foreign-currency items.
 */
export default function CurrencyPage() {
  const can = useErpCan();
  const base = useErpCurrency();
  const today = companyDay(useErpCompany()?.timezone);
  const [params, setParam] = useUrlParams();

  const list = useReviewResource('entity:ExchangeRate:finance-fx', (signal) =>
    collectPages((page, size) =>
      listEntities('ExchangeRate', {
        sort: '-effective_date',
        page,
        size,
        fields: ['from_currency', 'to_currency', 'rate', 'effective_date', 'source'],
        signal,
      }),
    ),
  );
  const canViewCurrencies = can('currency:view');
  const currencyCatalog = useReviewResource(
    canViewCurrencies ? 'entity:Currency:finance-catalog' : null,
    (signal) =>
      listEntities('Currency', {
        sort: 'name',
        size: 100,
        fields: ['id', 'code', 'name', 'symbol', 'decimal_places', 'is_active', 'is_sample'],
        signal,
      }),
  );
  const rates = useMemo(() => readRates(list.data?.items), [list.data]);
  const [query, setQuery] = useState('');
  const [ageFilter, setAgeFilter] = useState('');
  const pairs = useMemo(() => ratePairs(rates.filter((r) => r.date <= today)), [rates, today]);
  const term = query.trim().toUpperCase();
  const visible = pairs.filter(
    (p) =>
      (!term || p.key.includes(term) || (p.from + ' ' + p.to).includes(term)) &&
      (!ageFilter || (ageFilter === 'stale') === rateAgeDays(p.latest.date, today) > STALE_DAYS),
  );
  const incomplete = Boolean(list.data?.truncated || list.lastError || list.error || list.loading);
  const scheduled = rates.filter((r) => r.date > today).length;
  const currencies = useMemo(() => {
    const merged = new Set(currenciesOf(rates, base));
    for (const row of currencyCatalog.data?.items ?? []) {
      if (row['is_active'] !== false && typeof row['code'] === 'string' && row['code'].trim()) {
        merged.add(row['code'].trim().toUpperCase());
      }
    }
    return [...merged].sort((a, b) => a.localeCompare(b));
  }, [rates, base, currencyCatalog.data]);
  const pair = visible.find((p) => p.key === params.get('pair')) ?? visible[0];
  const [currencyForm, setCurrencyForm] = useState<{
    readonly initial: CurrencyDraft;
    readonly draft: CurrencyDraft;
  } | null>(null);
  const openCurrencyForm = (draft: CurrencyDraft) => setCurrencyForm({ initial: draft, draft });

  const history = useMemo(() => pair?.history ?? [], [pair?.history]);
  const trendPoints = useMemo(
    () =>
      history.map((r) => ({
        date: r.date,
        label: dayMediumLabel(r.date),
        value: r.rate,
        count: 0,
      })),
    [history],
  );
  const catalogItems = currencyCatalog.data?.items ?? [];

  return (
    <ErpPage
      icon={CoinsIcon}
      eyebrow="Finance"
      title="Currencies"
      description="Convert at the rate in force, follow each currency pair’s rate over time, and revalue open foreign-currency items."
      actions={
        <>
          {can('currency:create') && (
            <Btn
              size="sm"
              variant="quiet"
              icon={<PlusIcon className="size-3.5" />}
              onClick={() => openCurrencyForm(NEW_CURRENCY)}
            >
              Add currency
            </Btn>
          )}
          {can('exchangerate:create') && (
            <NewButton noun="rate" to={financePath('exchange-rates', { new: '1' })} />
          )}
          <RefreshButton
            updatedAt={[list.updatedAt, ...(canViewCurrencies ? [currencyCatalog.updatedAt] : [])]}
            loading={list.loading || currencyCatalog.loading}
            onClick={() => {
              list.reload();
              if (canViewCurrencies) currencyCatalog.reload();
            }}
          />
        </>
      }
    >
      {list.error && !list.data ? (
        <LoadFailed
          title="Could not load the exchange rates"
          error={list.error}
          onRetry={list.reload}
        />
      ) : (
        <SplitView
          inspectorTitle="Currency tools"
          inspectorResetKeys={[pair?.key]}
          inspector={
            <div>
              <ErpSection title="Convert" level={3} flush padded landmark>
                <ConvertTool
                  key={pair?.key}
                  rates={incomplete ? [] : rates}
                  currencies={currencies}
                  base={base}
                  pair={pair}
                  today={today}
                />
              </ErpSection>
              {canViewCurrencies && (
                <ErpSection
                  title="Currency catalog"
                  level={3}
                  flush
                  padded
                  landmark
                  actions={
                    <Link to={financePath('currency-catalog')} className={LINK}>
                      Manage all
                    </Link>
                  }
                >
                  <CurrencyCatalogList
                    items={catalogItems}
                    loading={currencyCatalog.loading}
                    error={currencyCatalog.error}
                    onRetry={currencyCatalog.reload}
                    canEdit={can('currency:edit')}
                    onEdit={openCurrencyForm}
                  />
                </ErpSection>
              )}
              {can('journalentry:create') && (
                <ErpSection title="Revalue open items" level={3} flush padded landmark>
                  <RevalueTool base={base} today={today} />
                </ErpSection>
              )}
            </div>
          }
        >
          <ErpStack>
            {list.data && list.lastError && (
              <RefreshFailed
                quiet
                what="the exchange rates"
                error={list.lastError}
                onRetry={list.reload}
              />
            )}
            <ErpSection
              title="Currency pairs"
              count={list.data ? visible.length : undefined}
              description="Pick a pair to follow its rate over time."
              landmark
            >
              {list.data?.truncated && (
                <p className={cn(chromeText.sm, 'text-warn')}>
                  Only part of the rate history loaded. Open all exchange rates for the full list.
                </p>
              )}
              {scheduled > 0 && (
                <p className={cn(chromeText.sm, 'text-ink3')}>
                  {countOf(scheduled, 'future rate')} excluded until effective.
                </p>
              )}
              {pairs.length > 0 && (
                <ErpToolbar
                  label="Currency pair filters"
                  start={
                    <>
                      <SearchField
                        label="Find currency pairs"
                        value={query}
                        onChange={setQuery}
                        placeholder="Currency code or pair"
                      />
                      <select
                        aria-label="Rate age"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={ageFilter}
                        onChange={(e) => setAgeFilter(e.target.value)}
                      >
                        <option value="">All ages</option>
                        <option value="stale">Older than {STALE_DAYS} days</option>
                        <option value="current">Up to {STALE_DAYS} days old</option>
                      </select>
                      {(term || ageFilter) && (
                        <Btn
                          variant="quiet"
                          onClick={() => {
                            setQuery('');
                            setAgeFilter('');
                          }}
                        >
                          Clear filters
                        </Btn>
                      )}
                    </>
                  }
                />
              )}
              {list.loading && !list.data ? (
                <PanelSkeleton label="Loading the exchange rates" lines={4} />
              ) : scheduled > 0 && !pairs.length ? (
                <p className={cn(chromeText.sm, 'text-ink3')}>No rates are effective yet.</p>
              ) : pairs.length === 0 ? (
                <div className="p-[var(--erp-panel-pad,0.75rem)]">
                  <EmptyStatePresentational
                    icon={CoinsIcon}
                    title={
                      can('exchangerate:create')
                        ? 'Add your first exchange rate'
                        : 'No exchange rates yet'
                    }
                    description={
                      can('exchangerate:create')
                        ? 'Add a rate before posting an invoice or bill in a foreign currency.'
                        : 'Each currency pair shows here with its latest rate once one is added.'
                    }
                  >
                    {can('exchangerate:create') && (
                      <NewButton
                        noun="rate"
                        to={financePath('exchange-rates', { new: '1' })}
                        shortcut={false}
                      />
                    )}
                  </EmptyStatePresentational>
                </div>
              ) : !visible.length ? (
                <p className={cn(chromeText.sm, 'text-ink3')}>No matching currency pairs</p>
              ) : (
                <div className="overflow-x-auto">
                  <table aria-label="Currency pairs" className="w-full min-w-[34rem]">
                    <thead>
                      <tr
                        className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}
                      >
                        <th scope="col" className={HEAD_CELL}>
                          Pair
                        </th>
                        <th scope="col" className={NUM_HEAD}>
                          Latest
                        </th>
                        <th scope="col" className={NUM_HEAD}>
                          Move
                        </th>
                        <th scope="col" className={HEAD_CELL}>
                          History
                        </th>
                        <th scope="col" className={HEAD_CELL}>
                          Since
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {visible.map((p) => {
                        const age = rateAgeDays(p.latest.date, today);
                        const active = p.key === pair?.key;
                        return (
                          <tr
                            key={p.key}
                            className={cn(
                              chromeText.sm,
                              'border-b border-edge last:border-0',
                              active && 'bg-[var(--eh-soft)]',
                            )}
                          >
                            <th scope="row" className={cn(CELL, 'text-start font-medium')}>
                              <button
                                tabIndex={0}
                                type="button"
                                aria-pressed={active}
                                onClick={() => setParam({ pair: p.key }, { push: true })}
                                className={cn(focusRing, 'rounded text-ink hover:underline')}
                              >
                                {p.from} → {p.to}
                              </button>
                            </th>
                            <td className={cn(CELL, 'erp-num text-ink')}>
                              {rateFormat.format(p.latest.rate)}
                            </td>
                            <td
                              className={cn(
                                CELL,
                                'erp-num',
                                p.change === null
                                  ? 'text-ink3'
                                  : p.change >= 0
                                    ? 'text-good'
                                    : 'text-bad',
                              )}
                            >
                              {p.change === null ? '—' : formatChange(p.change)}
                            </td>
                            <td className={CELL}>
                              <Sparkline values={p.history.map((r) => r.rate)} />
                            </td>
                            <td className={CELL}>
                              <span className="flex items-center gap-1.5">
                                <span className="text-ink2">{dayMediumLabel(p.latest.date)}</span>
                                {age > STALE_DAYS && (
                                  <Chip tone="warn">{countOf(age, 'day')} old</Chip>
                                )}
                              </span>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </ErpSection>

            {pair && (
              <ErpSection
                id="pair-history"
                title={`${pair.from} → ${pair.to} over time`}
                padded
                resetKeys={[pair.key]}
                actions={
                  <>
                    <ReportCsvButton
                      title={pair.key + ' rate history'}
                      header={['Date', 'From', 'To', 'Rate', 'Source']}
                      rows={() =>
                        history.map((r) => [r.date, r.from, r.to, String(r.rate), r.source])
                      }
                      disabled={incomplete}
                    />
                    <Link
                      to={financePath('exchange-rates', {
                        'f.from_currency': pair.from,
                        'f.to_currency': pair.to,
                      })}
                      className={LINK}
                    >
                      {countOf(history.length, 'rate')}
                    </Link>
                  </>
                }
              >
                {trendPoints.length >= 2 ? (
                  <TrendChart
                    points={trendPoints}
                    title={`${pair.from} to ${pair.to}`}
                    description={`How many ${pair.to} one ${pair.from} bought on each rate's effective date.`}
                    valueLabel="Rate"
                    formatValue={(v) => rateFormat.format(v)}
                    formatAxis={(v) => rateFormat.format(v)}
                  />
                ) : (
                  <p className={cn(chromeText.sm, 'text-ink3')}>
                    One rate so far: 1 {pair.from} = {rateFormat.format(pair.latest.rate)} {pair.to}{' '}
                    from {dayMediumLabel(pair.latest.date)}.
                  </p>
                )}
              </ErpSection>
            )}
          </ErpStack>
        </SplitView>
      )}

      <CurrencyFormSheet
        draft={currencyForm?.draft ?? null}
        initial={currencyForm?.initial ?? null}
        onChange={(draft) => setCurrencyForm((form) => (form ? { ...form, draft } : form))}
        onClose={() => setCurrencyForm(null)}
        onSaved={() => {
          setCurrencyForm(null);
          currencyCatalog.reload();
        }}
      />
    </ErpPage>
  );
}
