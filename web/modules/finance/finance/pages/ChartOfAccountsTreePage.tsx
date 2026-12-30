import { useDeferredValue, useMemo, useRef, useState } from 'react';
import {
  BookOpenTextIcon,
  ChevronsDownUpIcon,
  ChevronsUpDownIcon,
  CreditCardIcon,
  ListTreeIcon,
  PiggyBankIcon,
  ScaleIcon,
  SparklesIcon,
  TrendingDownIcon,
  TrendingUpIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { countOf, currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { ACCOUNT_SUBTYPES } from '../surfaces/ledgerSurfaces';
import {
  branchIds,
  buildAccountTree,
  visibleRows,
  type AccountTypeGroup,
} from '../lib/accountTree';
import { balanceFromTrialBalance, normalSide } from '../lib/ledger';
import { financePath } from '../lib/links';
import type { TrialBalance } from '../lib/statements';
import { AccountTreeTable } from '../components/AccountTreeTable';
import { Notice } from '../components/Notice';
import { useAccounts } from '../components/useAccounts';
import { useStatement } from '../components/useStatement';

const TYPE_ICONS: Readonly<Record<string, LucideIcon>> = {
  asset: PiggyBankIcon,
  liability: CreditCardIcon,
  equity: ScaleIcon,
  revenue: TrendingUpIcon,
  expense: TrendingDownIcon,
};

const SUBTYPE_LABELS = new Map(ACCOUNT_SUBTYPES.map((o) => [o.value, o.label]));
const subtypeLabel = (subtype: string) =>
  SUBTYPE_LABELS.get(subtype) ?? (subtype ? humanize(subtype) : '—');

/**
 * The chart of accounts as a tree: type groups in statement order, each
 * account under its parent, with its posted balance and the balance rolled up
 * from the accounts beneath it as of a day. Every account opens its ledger.
 */
export default function ChartOfAccountsTreePage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const seedPending = useRef(false);
  const [seeding, setSeeding] = useState(false);
  const money = (value: number) => formatMoney(value, currency);
  const today = localIsoDay();
  const [rawAsOf, setAsOf] = useQueryParam('as_of', '');
  const asOf = isIsoDay(rawAsOf) ? rawAsOf : today;
  const [query, setQuery] = useQueryText('q');
  const deferredQuery = useDeferredValue(query);
  const [inactive, setInactive] = useQueryParam('inactive', '');
  const [zero, setZero] = useQueryParam('zero', '');
  const [accountType, setAccountType] = useQueryParam('type', '');
  const [side, setSide] = useQueryParam<string>('side', '', {
    allowed: ['', 'positive', 'negative'],
  });
  const hideInactive = inactive === 'hide';
  const hideZero = zero === 'hide';
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(() => new Set());

  const accounts = useAccounts();
  const trial = useStatement<TrialBalance>(
    'getTrialBalance',
    can('journalentry:view') ? { to: asOf } : null,
  );

  const groups = useMemo<AccountTypeGroup[]>(() => {
    const rows = new Map((trial.data?.rows ?? []).map((r) => [r.account_id, r]));
    const balances = new Map<string, number>();
    for (const account of accounts.data?.items ?? []) {
      if (typeof account.id !== 'string') continue;
      const type = typeof account['account_type'] === 'string' ? account['account_type'] : '';
      balances.set(account.id, balanceFromTrialBalance(rows.get(account.id), normalSide(type)));
    }
    return buildAccountTree(accounts.data?.items ?? [], balances);
  }, [accounts.data, trial.data]);
  const balancesKnown =
    trial.data !== undefined && !trial.error && !trial.lastError && !trial.loading;
  const filteredGroups = useMemo(
    () => groups.filter((group) => !accountType || group.type === accountType),
    [groups, accountType],
  );
  const rows = useMemo(
    () =>
      visibleRows(filteredGroups, {
        collapsed,
        query: deferredQuery,
        hideInactive,
        hideZero: hideZero && balancesKnown,
        side: balancesKnown ? side : '',
        decimals,
      }),
    [
      filteredGroups,
      collapsed,
      deferredQuery,
      hideInactive,
      hideZero,
      balancesKnown,
      side,
      decimals,
    ],
  );
  const branches = useMemo(() => branchIds(filteredGroups), [filteredGroups]);
  const canToggle = !deferredQuery.trim() && !side;
  const incomplete = Boolean(
    accounts.data?.truncated ||
    accounts.loading ||
    accounts.error ||
    accounts.lastError ||
    (can('journalentry:view') && !balancesKnown),
  );
  const accountCount = accounts.data?.items.length ?? 0;
  const firstVisit = accounts.data !== undefined && accountCount === 0;
  const mayCreate = can('account:create');
  const newAccount = mayCreate && (
    <NewButton noun="account" to={financePath('accounts', { new: '1' })} />
  );
  const clearFilters = () => {
    setQuery('');
    setInactive(null);
    setZero(null);
    setSide(null);
    setAccountType(null);
    setCollapsed(new Set());
  };

  const toggle = (key: string) =>
    setCollapsed((current) => {
      const next = new Set(current);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });

  const csvRows = () => {
    const matching = visibleRows(filteredGroups, {
      collapsed: new Set(),
      query: deferredQuery,
      hideInactive,
      hideZero: hideZero && balancesKnown,
      side: balancesKnown ? side : '',
      decimals,
    });
    const labels = new Map(groups.map((group) => [group.type, group.label]));
    return matching.flatMap((row) => {
      if (row.kind === 'group') return [];
      const { node, depth } = row;
      return [
        [
          labels.get(node.type) ?? node.type,
          node.code,
          `${'  '.repeat(depth)}${node.name}`,
          subtypeLabel(node.subtype),
          node.active ? 'Yes' : 'No',
          balancesKnown ? node.balance.toFixed(decimals) : '',
          balancesKnown ? node.total.toFixed(decimals) : '',
        ],
      ];
    });
  };

  return (
    <ErpPage
      icon={ListTreeIcon}
      eyebrow="Finance"
      title="Chart of accounts"
      description="Every account under its parent, grouped by type, with its posted balance and the total of the accounts beneath it."
      actions={
        <>
          <ReportCsvButton
            title={`Chart of accounts ${asOf}`}
            header={[
              'Type',
              'Code',
              'Account',
              'Subtype',
              'Active',
              'Balance',
              'With sub-accounts',
            ]}
            rows={csvRows}
            disabled={incomplete || rows.length === 0 || deferredQuery !== query}
          />
          {mayCreate && (
            <Btn
              size="sm"
              variant="ghost"
              loading={seeding}
              disabled={
                seeding || accounts.loading || Boolean(accounts.error || accounts.lastError)
              }
              icon={<SparklesIcon className="size-3.5" />}
              onClick={() =>
                void (async () => {
                  if (seedPending.current) return;
                  seedPending.current = true;
                  setSeeding(true);
                  try {
                    await callErpFunction('seedChartOfAccounts', {});
                    invalidateErpResources('entity:Account:');
                    accounts.reload();
                    trial.reload();
                    toast.push('Standard chart of accounts seeded', 'success');
                  } catch (err) {
                    toast.push(
                      err instanceof Error ? err.message : 'Could not seed accounts.',
                      'error',
                    );
                  } finally {
                    seedPending.current = false;
                    setSeeding(false);
                  }
                })()
              }
            >
              {seeding ? 'Seeding…' : 'Seed standard CoA'}
            </Btn>
          )}
          <RefreshButton
            updatedAt={
              can('journalentry:view') ? [accounts.updatedAt, trial.updatedAt] : accounts.updatedAt
            }
            loading={accounts.loading || trial.loading}
            onClick={() => {
              accounts.reload();
              trial.reload();
            }}
          />
        </>
      }
    >
      <ErpStack>
        {accounts.data && accounts.lastError && (
          <RefreshFailed
            quiet
            what="the chart of accounts"
            error={accounts.lastError}
            onRetry={accounts.reload}
          />
        )}
        {accounts.loading && !accounts.data ? (
          <KpiStripSkeleton count={5} />
        ) : (
          groups.length > 0 && (
            <KpiRow label="Balances by account type" busy={trial.loading}>
              {groups.map((group) => (
                <StatTile
                  key={group.type}
                  icon={TYPE_ICONS[group.type] ?? BookOpenTextIcon}
                  label={group.label}
                  value={balancesKnown && !accounts.data?.truncated ? money(group.total) : '—'}
                  hint={countOf(group.count, 'account')}
                />
              ))}
            </KpiRow>
          )
        )}

        {accounts.error && !accounts.data ? (
          <LoadFailed
            title="Could not load the chart of accounts"
            error={accounts.error}
            onRetry={accounts.reload}
            action={newAccount}
          />
        ) : (
          <ErpSection
            title="Accounts"
            count={accounts.data ? accountCount : undefined}
            landmark
            resetKeys={[asOf, query, hideInactive, hideZero, accountType, side]}
            actions={
              <>
                {trial.data && !trial.data.is_balanced && <Chip tone="bad">Out of balance</Chip>}
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<ChevronsDownUpIcon className="size-3" />}
                  onClick={() =>
                    setCollapsed(
                      new Set([...branches, ...filteredGroups.map((g) => `type:${g.type}`)]),
                    )
                  }
                  disabled={!canToggle}
                >
                  Collapse all
                </Btn>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<ChevronsUpDownIcon className="size-3" />}
                  onClick={() => setCollapsed(new Set())}
                  disabled={!canToggle}
                >
                  Expand all
                </Btn>
              </>
            }
          >
            <div className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2">
              <ErpToolbar
                label="Find and filter accounts"
                align="end"
                start={
                  <>
                    <SearchField
                      value={query}
                      onChange={setQuery}
                      label="Find an account"
                      placeholder="Code or name"
                      className="w-full sm:w-64"
                      slashFocus
                    />
                    <select
                      aria-label="Account type"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={accountType}
                      onChange={(e) => setAccountType(e.target.value || null)}
                    >
                      <option value="">All types</option>
                      {groups.map((group) => (
                        <option key={group.type} value={group.type}>
                          {group.label}
                        </option>
                      ))}
                    </select>
                    <select
                      aria-label="Balance sign"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={side}
                      disabled={!balancesKnown}
                      onChange={(e) => setSide(e.target.value || null)}
                    >
                      <option value="">All balances</option>
                      <option value="positive">Positive balances</option>
                      <option value="negative">Negative balances</option>
                    </select>
                    <Field label="Balances as of" dense className="w-40">
                      <TextInput
                        type="date"
                        value={asOf}
                        max={today}
                        onChange={(e) => setAsOf(e.target.value === today ? null : e.target.value)}
                      />
                    </Field>
                  </>
                }
                end={
                  <>
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pb-1">
                      <ErpSwitch
                        checked={hideInactive}
                        onChange={(on) => setInactive(on ? 'hide' : null)}
                        label="Hide inactive"
                      />
                      <ErpSwitch
                        checked={hideZero && balancesKnown}
                        disabled={!balancesKnown}
                        onChange={(on) => setZero(on ? 'hide' : null)}
                        label="Hide zero balances"
                      />
                    </div>
                    {newAccount && !firstVisit && <div data-print="hide">{newAccount}</div>}
                  </>
                }
              />
            </div>
            {accounts.data?.truncated && (
              <Notice tone="warn" size="xs" className="m-[var(--erp-panel-pad,0.75rem)] mb-0">
                Showing the first {countOf(accountCount, 'account')}.
              </Notice>
            )}
            {accounts.data && rows.length === 0 && accountCount > 0 ? (
              <NoMatches
                bare
                title={query.trim() ? `No account matches “${query.trim()}”` : 'No account matches'}
                hint="Try another code or name, or show inactive and zero-balance accounts."
                onClear={clearFilters}
                clearLabel="Show every account"
              />
            ) : firstVisit ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <EmptyStatePresentational
                  icon={ListTreeIcon}
                  title={mayCreate ? 'Add your first account' : 'No accounts yet'}
                  description={
                    mayCreate
                      ? 'Add the accounts the books post to, or seed the standard chart.'
                      : 'The accounts the books post to show here with their balances.'
                  }
                >
                  {newAccount}
                </EmptyStatePresentational>
              </div>
            ) : (
              <AccountTreeTable
                rows={rows}
                asOf={asOf}
                balancesKnown={balancesKnown}
                canToggle={canToggle}
                subtypeLabel={subtypeLabel}
                money={money}
                onToggle={toggle}
              />
            )}
            <p className={cn(chromeText.xs, 'border-t border-edge px-3 py-1.5 text-ink3')}>
              Balances are everything posted through {dayMediumLabel(asOf)}, on each account’s
              normal side.
              {!balancesKnown && ' Balances unavailable.'}
            </p>
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
