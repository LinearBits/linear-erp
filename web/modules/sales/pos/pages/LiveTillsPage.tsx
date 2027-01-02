import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIcon,
  BarChart3Icon,
  CloudOffIcon,
  MonitorIcon,
  PlusIcon,
  ShoppingCartIcon,
  StoreIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  LiveButton,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { HourlyTakings, TillTile } from '../components/LiveTillParts';
import { OpenTillSheet } from '../components/TillSheets';
import { isLiveCart, itemCount } from '../lib/customerDisplay';
import { businessDay } from '../lib/endOfDay';
import {
  heartbeat,
  takingsByCashier,
  takingsByHour,
  tillBoard,
  tradingHours,
} from '../lib/liveTills';
import { loadPages, READ_PAGE, READ_PAGES } from '../lib/loadPages';
import { periodWindow, saleDateFilter, summarizeSales } from '../lib/salesLedger';
import { useDisplaySubscriber } from '../lib/useDisplayChannel';
import { useHeldError } from '../lib/usePos';

const REFRESH_MS = 30_000;

function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(timer);
  }, [intervalMs]);
  return now;
}

/**
 * `/erp/pos/live`: the admin display (linear-erp `AdminDisplay`): every
 * register and its open shift, today's takings by hour and by cashier, and
 * the carts being rung up in this browser, refreshed every 30 seconds.
 */
export default function LiveTillsPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const zone = useErpCompany()?.timezone;
  const now = useNow(15_000);
  const today = businessDay(new Date(now), zone);
  const span = useMemo(() => periodWindow('today', today, zone), [today, zone]);
  const salesAllowed = can('sales:view');
  const mayAddRegister = can('registers:create');
  const mayOpenTill = can('cashier_sessions:create');
  const [openingTill, setOpeningTill] = useState(false);

  const registers = useErpResource('entity:Register:live', (signal) =>
    listEntities('Register', {
      filter: { is_active: true },
      sort: 'name',
      size: 100,
      fields: ['id', 'name', 'register_number', 'location', 'status', 'current_balance'],
      signal,
    }),
  );
  const sessions = useErpResource('entity:CashierSession:live', async (signal) => {
    const result = await loadPages(
      'CashierSession',
      {
        filter: { status: 'open' },
        sort: '-opened_at',
        fields: [
          'id',
          'session_number',
          'register_id',
          'register_name',
          'cashier_id',
          'cashier_name',
          'opened_at',
          'opening_balance',
          'total_sales',
          'total_transactions',
          'last_heartbeat',
          'device_id',
        ],
      },
      signal,
    );
    return { items: result.rows, total: result.total };
  });
  const sales = useErpResource(
    salesAllowed && span ? `entity:Sale:live:${span.from}` : null,
    (signal) =>
      loadPages(
        'Sale',
        {
          filter: { ...saleDateFilter(span), status: { $in: ['completed', 'partially_refunded'] } },
          sort: '-sale_date',
          fields: [
            'id',
            'total',
            'currency',
            'status',
            'sale_date',
            'cashier_id',
            'cashier_name',
            'payment_method',
            'raw_payload',
          ],
        },
        signal,
      ),
  );

  const [live, setLive] = useState(true);
  const { reload: reloadRegisters } = registers;
  const { reload: reloadSessions } = sessions;
  const { reload: reloadSales } = sales;
  const refreshAll = useCallback(() => {
    reloadRegisters();
    reloadSessions();
    if (salesAllowed) reloadSales();
  }, [reloadRegisters, reloadSessions, reloadSales, salesAllowed]);
  useEffect(() => {
    if (!live) return undefined;
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') refreshAll();
    }, REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [live, refreshAll]);

  const sessionsComplete = Boolean(
    sessions.data && sessions.data.total <= sessions.data.items.length,
  );
  const board = useMemo(
    () => tillBoard(registers.data?.items ?? [], sessions.data?.items ?? [], sessionsComplete),
    [registers.data, sessions.data, sessionsComplete],
  );
  const carts = useDisplaySubscriber(board.map((c) => c.registerId));
  const [selectedCurrency, setSelectedCurrency] = useQueryParam('currency', '');
  const [allCashiers, setAllCashiers] = useState(false);
  const [query, setQuery] = useQueryText('q');
  const [attention, setAttention] = useQueryParam('attention', '');
  const [sort, setSort] = useQueryParam<string>('sort', '', { allowed: ['', 'opened', '-total'] });
  const term = query.trim().toLowerCase();
  const byCurrency = useMemo(() => {
    const groups = new Map<string, ErpRecord[]>();
    for (const row of sales.data?.rows ?? []) {
      const value = (String(row['currency'] ?? '').trim() || currency || '').toUpperCase();
      const group = groups.get(value) ?? [];
      group.push(row);
      groups.set(value, group);
    }
    return groups;
  }, [sales.data, currency]);
  const currencies = [...byCurrency.keys()];
  const code = currencies.includes(selectedCurrency)
    ? selectedCurrency
    : (currencies.find((value) => value === currency?.toUpperCase()) ?? currencies[0] ?? currency);
  const rows = useMemo(() => byCurrency.get(code ?? '') ?? [], [byCurrency, code]);
  const summary = useMemo(() => summarizeSales(rows, code), [rows, code]);
  const hours = useMemo(() => tradingHours(takingsByHour(rows, zone, code)), [rows, zone, code]);
  const cashiers = useMemo(() => takingsByCashier(rows, code), [rows, code]);
  const open = board.filter((c) => c.session).length;
  const [showClosed, setShowClosed] = useScreenPref<boolean>('show-closed', true);
  const visibleBoard = sortRowsBy(
    board.filter((card) => {
      if (!showClosed && card.session === null) return false;
      if (attention === '1') {
        const health = heartbeat(card.session?.['last_heartbeat'], now);
        if (health !== 'quiet' && health !== 'silent') return false;
      }
      return (
        !term ||
        [
          card.registerName,
          card.location,
          card.session?.['cashier_name'],
          card.session?.['session_number'],
        ].some((value) =>
          String(value ?? '')
            .toLowerCase()
            .includes(term),
        )
      );
    }),
    sort,
    {
      opened: (card) => Date.parse(String(card.session?.['opened_at'] ?? '')),
      total: (card) => (card.session ? Number(card.session['total_sales']) : null),
    },
  );
  const canSell = can('sale:create');
  const cashierMax = cashiers[0]?.amount ?? 0;
  const registersError = useHeldError(registers);
  const sessionsError = useHeldError(sessions);
  const registersFailed = registersError !== null && !registers.data;
  const boardFailed = registersFailed || (sessionsError !== null && !sessions.data);
  const loading =
    !boardFailed &&
    ((registers.loading && !registers.data) || (sessions.loading && !sessions.data));
  const refreshing = registers.loading || sessions.loading || sales.loading;
  const salesError = useHeldError(sales);
  const salesFailed = salesError !== null && !sales.data;
  const staleError =
    (registers.data && registersError) ||
    (sessions.data && sessionsError) ||
    (sales.data && salesError) ||
    null;
  const updatedAt = salesAllowed
    ? [registers.updatedAt, sessions.updatedAt, sales.updatedAt]
    : [registers.updatedAt, sessions.updatedAt];

  return (
    <ErpPage
      size="default"
      icon={MonitorIcon}
      eyebrow="Point of sale"
      title="Live tills"
      description="Every register and its open shift, with today’s takings. Refreshes every 30 seconds while this tab is in view."
      actions={
        <>
          <span
            className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-warn')}
            role="status"
          >
            {staleError ? (
              <>
                <CloudOffIcon aria-hidden="true" className="size-3.5" />
                {`Could not refresh (${staleError})`}
              </>
            ) : (
              <ActivityIcon aria-hidden="true" className="size-3.5 text-good" />
            )}
          </span>
          <LiveButton live={live} label={live ? 'Live (30s)' : 'Paused'} onToggle={setLive} />
          <RefreshButton loading={refreshing} onClick={refreshAll} updatedAt={updatedAt} />
          {canSell && (
            <ButtonLink
              variant="ghost"
              to={erpModulePath('pos', 'sell')}
              icon={<ShoppingCartIcon className="size-3.5" />}
            >
              Sell
            </ButtonLink>
          )}
          {mayOpenTill && (
            <Btn
              variant="primary"
              icon={<PlusIcon className="size-3.5" />}
              onClick={() => setOpeningTill(true)}
            >
              Open till
            </Btn>
          )}
        </>
      }
    >
      <ErpStack tight>
        {salesAllowed && currencies.length > 1 && (
          <div className="flex flex-wrap items-center gap-2">
            <span className={cn(chromeText.sm, 'text-ink2')}>Today’s takings by currency</span>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              aria-label="Takings currency"
              value={code}
              onChange={(event) => setSelectedCurrency(event.target.value)}
            >
              {currencies.map((value) => (
                <option key={value} value={value}>
                  {value}
                </option>
              ))}
            </select>
          </div>
        )}
        {loading ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiStrip label="Today at the tills" busy={refreshing}>
            <StatTile
              label="Open tills"
              value={
                boardFailed || !sessions.data
                  ? '—'
                  : sessionsComplete
                    ? `${formatCount(open)} of ${formatCount(board.length)}`
                    : `At least ${formatCount(open)}`
              }
              icon={StoreIcon}
              tone={open > 0 ? 'good' : 'neutral'}
              to={erpModulePath('pos', 'tills')}
            />
            {salesAllowed && (
              <StatTile
                label="Takings today"
                value={sales.data ? formatMoney(summary.takings, code) : salesFailed ? '—' : '…'}
                hint={
                  sales.data?.capped
                    ? `Latest ${countOf(READ_PAGE * READ_PAGES, 'sale')}`
                    : 'Less refunds'
                }
                icon={WalletIcon}
                tone="good"
                spark={hours.length > 1 ? hours.map((h) => h.amount) : undefined}
                to={erpModulePath('pos', 'sales')}
              />
            )}
            {salesAllowed && (
              <StatTile
                label="Sales today"
                value={sales.data ? formatCount(summary.sales) : salesFailed ? '—' : '…'}
                icon={ShoppingCartIcon}
              />
            )}
            {salesAllowed && (
              <StatTile
                label="Average sale"
                value={sales.data ? formatMoney(summary.average, code) : salesFailed ? '—' : '…'}
              />
            )}
          </KpiStrip>
        )}

        <ErpSection
          id="registers"
          title="Registers"
          icon={StoreIcon}
          count={loading || boardFailed ? undefined : visibleBoard.length}
          landmark
          padded
          resetKeys={[showClosed, term, attention, sort]}
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <SearchField
                label="Search registers"
                placeholder="Register, location or cashier"
                value={query}
                onChange={setQuery}
                className="w-56 max-w-full"
                slashFocus
              />
              <select
                aria-label="Register order"
                value={sort}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => setSort(event.target.value)}
              >
                <option value="">Open first</option>
                <option value="opened">Longest shifts first</option>
                <option value="-total">Highest shift sales first</option>
              </select>
              <ErpSwitch
                checked={attention === '1'}
                onChange={(on) => setAttention(on ? '1' : null)}
                label="Quiet or silent terminals"
              />
              <ErpSwitch checked={showClosed} onChange={setShowClosed} label="Closed registers" />
            </div>
          }
        >
          {registers.data && registers.data.total > registers.data.items.length && (
            <p role="status" className={cn(chromeText.sm, 'text-warn')}>
              {`Only the first ${formatCount(registers.data.items.length)} registers are included.`}
            </p>
          )}
          {sessions.data && !sessionsComplete && (
            <p role="status" className={cn(chromeText.sm, 'text-warn')}>
              {`Showing ${formatCount(sessions.data.items.length)} of ${formatCount(sessions.data.total)} open shifts. Unmatched registers have an unknown status.`}
            </p>
          )}
          {loading ? (
            <ErpGrid min="18rem" aria-busy="true">
              {[0, 1, 2].map((i) => (
                <Skeleton
                  key={i}
                  className="h-36 w-full"
                  {...(i === 0 ? { ariaLabel: 'Loading registers' } : {})}
                />
              ))}
            </ErpGrid>
          ) : boardFailed ? (
            <LoadFailed
              bare
              title={
                registersFailed
                  ? 'Could not load the registers.'
                  : 'Could not load the open shifts.'
              }
              error={registersFailed ? registersError : sessionsError}
              onRetry={() => {
                reloadRegisters();
                reloadSessions();
              }}
            />
          ) : board.length === 0 ? (
            <EmptyStatePresentational
              icon={StoreIcon}
              title={mayAddRegister ? 'Add a register' : 'No active registers'}
              description="Every active register shows here with its open till."
            >
              {mayAddRegister && (
                <NewButton
                  noun="register"
                  to={`${erpModulePath('pos', 'registers')}?new=1`}
                  shortcut={false}
                />
              )}
            </EmptyStatePresentational>
          ) : visibleBoard.length === 0 && (term || attention === '1') ? (
            <NoMatches
              query={query}
              onClear={() => {
                setQuery('');
                setAttention(null);
                setShowClosed(true);
              }}
            />
          ) : visibleBoard.length === 0 ? (
            <EmptyState
              className="py-10"
              icon={<StoreIcon />}
              title="No till is open"
              hint="Turn on closed registers to see every register."
              action={
                <Btn size="xs" variant="quiet" onClick={() => setShowClosed(true)}>
                  Show closed registers
                </Btn>
              }
            />
          ) : (
            <ErpGrid as="ul" min="16.5rem" label="Registers">
              {visibleBoard.map((card) => {
                const cart = carts[card.registerId];
                return (
                  <TillTile
                    key={card.registerId}
                    card={card}
                    now={now}
                    currency={currency}
                    canSell={canSell}
                    liveCart={
                      cart && isLiveCart(cart, now)
                        ? {
                            items: itemCount(cart.lines),
                            total: cart.total,
                            currency: cart.currency,
                          }
                        : null
                    }
                  />
                );
              })}
            </ErpGrid>
          )}
        </ErpSection>

        {salesAllowed && (
          <ErpColumns template="minmax(0,1fr) minmax(16rem,22rem)">
            <ErpSection
              id="takings-by-hour"
              title="Takings by hour"
              icon={BarChart3Icon}
              padded
              resetKeys={[today]}
            >
              {salesFailed ? (
                <LoadFailed
                  bare
                  title="Could not load today’s sales."
                  error={salesError}
                  onRetry={reloadSales}
                />
              ) : !sales.data ? (
                <Skeleton className="h-36 w-full" ariaLabel="Loading today’s takings" />
              ) : (
                <HourlyTakings hours={hours} currency={code} />
              )}
            </ErpSection>
            <ErpSection
              id="cashiers-today"
              title="Cashiers today"
              count={sales.data ? cashiers.length : undefined}
              actions={
                cashiers.length > 6 && (
                  <Btn variant="quiet" size="xs" onClick={() => setAllCashiers(!allCashiers)}>
                    {allCashiers ? 'Show top six' : 'Show all cashiers'}
                  </Btn>
                )
              }
              icon={UsersIcon}
              padded
              resetKeys={[today]}
            >
              {salesFailed ? (
                <LoadFailed
                  bare
                  quiet
                  title="Could not load the cashiers’ takings."
                  hint="Try again under Takings by hour, or refresh the page’s figures."
                />
              ) : !sales.data ? (
                <Skeleton className="h-24 w-full" ariaLabel="Loading cashier takings" />
              ) : cashiers.length === 0 ? (
                <EmptyState
                  className="py-4"
                  icon={<UsersIcon />}
                  title="No sales yet today"
                  hint="Each cashier’s takings show here once they ring up a sale."
                />
              ) : (
                <BreakdownList
                  label="Takings by cashier"
                  rows={(allCashiers ? cashiers : cashiers.slice(0, 6)).map((c) => ({
                    key: c.key,
                    name: c.name,
                    value: formatMoney(c.amount, code),
                    detail: countOf(c.count, 'sale'),
                    share: cashierMax > 0 ? c.amount / cashierMax : 0,
                  }))}
                />
              )}
            </ErpSection>
          </ErpColumns>
        )}
      </ErpStack>
      {openingTill && (
        <OpenTillSheet
          onClose={() => setOpeningTill(false)}
          onOpened={() => refreshAll()}
        />
      )}
    </ErpPage>
  );
}
