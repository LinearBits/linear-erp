import { useMemo } from 'react';
import {
  ArrowDownLeftIcon,
  ArrowUpRightIcon,
  BookOpenTextIcon,
  ListOrderedIcon,
  ScaleIcon,
  WalletIcon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { addDays, dayMediumLabel } from '@erp/kit/days';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { countOf, currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { matchTerms } from '@erp/kit/termSearch';
import { getEntity, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField, noMatchesEmpty } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { balanceFromTrialBalance, normalSide, runningLedger, type LedgerRow } from '../lib/ledger';
import { rangeTitle } from '../lib/periods';
import type { TrialBalance, TrialBalanceRow } from '../lib/statements';
import { accountMovementColumns, ledgerRowColumns, OPENING_ID } from '../components/ledgerColumns';
import { Notice } from '../components/Notice';
import { PeriodControls } from '../components/PeriodControls';
import { CELL } from '../components/ReportParts';
import { usePeriodRange } from '../components/usePeriodRange';
import { useLedgerLines } from '../components/useLedgerLines';
import { useStatement } from '../components/useStatement';
import { useUrlParams } from '../components/useUrlParams';

const PAGE_SIZE = 200;
const ACCOUNT_FIELDS = [
  'account_code',
  'account_name',
  'account_type',
  'account_subtype',
  'is_active',
];

function text(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value : '';
}

function movementSortValue(row: TrialBalanceRow, key: string): string | number | undefined {
  switch (key) {
    case 'account_code':
      return row.account_code;
    case 'account_name':
      return row.account_name;
    case 'account_type':
      return row.account_type;
    case 'debit':
      return Number(row.debit) || 0;
    case 'credit':
      return Number(row.credit) || 0;
    case 'net':
      return (Number(row.debit_balance) || 0) - (Number(row.credit_balance) || 0);
    default:
      return undefined;
  }
}

/**
 * One account's ledger over a period: the balance it opened with, every
 * posted line with the balance after it, and where it closed. Without an
 * account, the period's movement on every account, to pick one from.
 */
export default function AccountLedgerPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const [params, setParam] = useUrlParams();
  const accountId = params.get('account') ?? '';
  const [query, setQuery] = useQueryText('line');
  const lineSide = params.get('side');
  const lineFilter = lineSide === 'credit' || lineSide === 'debit' ? lineSide : '';
  const filtered = Boolean(query.trim() || lineFilter);
  const sort = params.get('sort') ?? undefined;
  const period = usePeriodRange('this-month', 'off');
  const range = period.problem ? null : period.range;

  const accounts = useReviewResource<EntityPage>('entity:Account:finance-ledger-picker', (signal) =>
    listEntities('Account', {
      sort: 'account_code',
      size: PAGE_SIZE,
      fields: ACCOUNT_FIELDS,
      signal,
    }),
  );
  const listed = accounts.data?.items.find((a) => a.id === accountId);
  // An account past the picker's first page (linked from a statement) is read on its own.
  const single = useReviewResource<ErpRecord>(
    accountId && accounts.data && !listed ? `entity:Account:record:${accountId}` : null,
    (signal) => getEntity('Account', accountId, signal),
  );
  const account = listed ?? single.data;
  const accountError = accounts.error ?? single.error;
  const side = normalSide(account ? text(account, 'account_type') : undefined);

  // The period's movement on every account, to choose from.
  const movement = useStatement<TrialBalance>('getTrialBalance', !accountId ? range : null);
  // The balance the account opened with: everything posted before the period.
  const opening = useStatement<TrialBalance>(
    'getTrialBalance',
    accountId && range ? { to: addDays(range.from, -1) } : null,
  );
  const lines = useLedgerLines(accountId, range);

  const openingBalance = useMemo(
    () =>
      balanceFromTrialBalance(
        opening.data?.rows?.find((row) => row.account_id === accountId),
        side,
      ),
    [opening.data, accountId, side],
  );
  const ledger = useMemo(
    () => runningLedger(lines.data?.lines ?? [], openingBalance, side),
    [lines.data, openingBalance, side],
  );
  const ledgerMissing = !lines.data || !opening.data || !account;
  const rows = useMemo<readonly LedgerRow[]>(
    () =>
      !ledgerMissing
        ? [
            {
              id: OPENING_ID,
              date: range?.from ?? '',
              reference: '',
              memo: 'Opening balance',
              journalId: '',
              postedBy: '',
              sourceType: '',
              sourceId: '',
              debit: 0,
              credit: 0,
              balance: openingBalance,
            },
            ...ledger.rows,
          ]
        : [],
    [ledgerMissing, ledger.rows, openingBalance, range?.from],
  );

  const visible = useMemo(() => {
    if (!filtered) return rows;
    const matches = matchTerms(query);
    return rows.filter(
      (row) =>
        row.id !== OPENING_ID &&
        (!lineFilter || row[lineFilter] !== 0) &&
        matches(row.reference, row.memo, row.postedBy, row.sourceType, row.date, row.journalId),
    );
  }, [filtered, query, lineFilter, rows]);
  const clearLines = () => {
    setQuery('');
    setParam({ line: '', side: '' });
  };
  const setAccount = (id: string) => {
    setQuery('');
    setParam({ account: id, line: '', side: '' }, { push: true });
  };
  const movementRows = useMemo(
    () => sortRowsBy(movement.data?.rows ?? [], sort, movementSortValue),
    [movement.data?.rows, sort],
  );
  const cursor = useListCursor(movementRows, (row) => row.account_id, {
    enabled: !accountId,
    onOpen: (row) => setAccount(row.account_id),
  });

  const groupedAccounts = useMemo(() => {
    const groups = new Map<string, ErpRecord[]>();
    const all = [...(accounts.data?.items ?? []), ...(single.data && !listed ? [single.data] : [])];
    for (const a of all) {
      const type = text(a, 'account_type') || 'other';
      groups.set(type, [...(groups.get(type) ?? []), a]);
    }
    return [...groups.entries()];
  }, [accounts.data, single.data, listed]);

  const accountLabel = account
    ? `${text(account, 'account_code')} ${text(account, 'account_name')}`.trim()
    : '';
  const loadingLedger =
    ledgerMissing && (lines.loading || opening.loading || accounts.loading || single.loading);
  const ledgerError = lines.error ?? opening.error ?? accountError;
  const refreshError =
    lines.lastError ?? opening.lastError ?? accounts.lastError ?? single.lastError;
  const reloadLedger = () => {
    lines.reload();
    opening.reload();
    accounts.reload();
    single.reload();
  };

  return (
    <ErpPage
      size="large"
      icon={BookOpenTextIcon}
      eyebrow="Finance"
      title={accountLabel ? `Ledger: ${accountLabel}` : 'Account ledger'}
      description="One account's posted lines over a period with the balance after each, on the account's normal side."
      actions={
        <>
          {accountId && (
            <ReportCsvButton
              title={`Ledger ${accountLabel} ${range?.from ?? ''} ${range?.to ?? ''}`}
              header={['Date', 'Reference', 'Description', 'Debit', 'Credit', 'Running balance']}
              rows={() =>
                visible.map((r) => [
                  r.id === OPENING_ID ? '' : r.date,
                  r.reference,
                  r.memo,
                  r.debit ? r.debit.toFixed(decimals) : '',
                  r.credit ? r.credit.toFixed(decimals) : '',
                  r.balance.toFixed(decimals),
                ])
              }
              disabled={visible.length === 0 || Boolean(lines.data?.truncated)}
            />
          )}
          <RefreshButton
            updatedAt={accountId ? [lines.updatedAt, opening.updatedAt] : movement.updatedAt}
            loading={lines.loading || opening.loading || movement.loading}
            onClick={() => {
              if (accountId) {
                reloadLedger();
              } else {
                movement.reload();
                accounts.reload();
              }
            }}
          />
        </>
      }
    >
      <ErpStack>
        <ErpStack tight>
          <ErpToolbar
            label="Account picker"
            align="end"
            start={
              <>
                <Field label="Account" dense className="w-full sm:w-80">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={accountId}
                    onChange={(e) => setAccount(e.target.value)}
                    disabled={accounts.loading && !accounts.data}
                  >
                    <option value="">All accounts: movement in the period</option>
                    {groupedAccounts.map(([type, list]) => (
                      <optgroup key={type} label={humanize(type)}>
                        {list.map((a) => (
                          <option key={String(a.id)} value={String(a.id)}>
                            {text(a, 'account_code')} {text(a, 'account_name')}
                            {a['is_active'] === false ? ' (inactive)' : ''}
                          </option>
                        ))}
                      </optgroup>
                    ))}
                  </select>
                </Field>
                {accountId && (
                  <Btn
                    variant="quiet"
                    size="sm"
                    icon={<XIcon className="size-3.5" />}
                    onClick={() => setAccount('')}
                    className="mb-0.5"
                  >
                    All accounts
                  </Btn>
                )}
                {accounts.data && accounts.data.total > accounts.data.items.length && (
                  <p className={cn(chromeText.xs, 'mb-1.5 text-ink3')}>
                    The first {countOf(accounts.data.items.length, 'account')} by code are listed;
                    pick others from the statements.
                  </p>
                )}
              </>
            }
          />
          <PeriodControls period={period} withCompare={false} />
        </ErpStack>

        {!accountId && movement.data && movement.lastError && (
          <RefreshFailed
            quiet
            what="the accounts' movement"
            error={movement.lastError}
            onRetry={movement.reload}
          />
        )}
        {!accountId ? (
          movement.error && !movement.data ? (
            <LoadFailed
              title="Could not load the accounts' movement"
              error={movement.error}
              onRetry={movement.reload}
            />
          ) : (
            <ErpSection
              id="movement"
              title="Movement per account"
              count={movement.data ? movementRows.length : undefined}
              description="Open a row for that account's ledger."
              landmark
              resetKeys={[range?.from, range?.to]}
            >
              <DataTable
                label="Movement per account"
                columns={accountMovementColumns(money)}
                rows={movementRows}
                rowKey={(row) => row.account_id}
                loading={movement.loading}
                failed={movement.error !== null}
                sort={sort}
                onSort={(next) => setParam({ sort: next ?? '' })}
                activeKey={cursor.activeKey}
                onRowActivate={(row) => setAccount(row.account_id)}
                empty={{
                  icon: <ListOrderedIcon />,
                  title: period.problem ? 'Pick a valid period' : 'Nothing posted in this period',
                  hint: 'Pick an account above, or another period.',
                }}
              />
            </ErpSection>
          )
        ) : (
          <>
            {loadingLedger ? (
              <KpiStripSkeleton count={5} />
            ) : ledgerMissing ? null : (
              <KpiRow label="Account ledger summary" busy={lines.loading || opening.loading}>
                <StatTile
                  icon={WalletIcon}
                  label="Opening balance"
                  value={money(ledger.opening)}
                  hint={range ? `Before ${dayMediumLabel(range.from)}` : undefined}
                />
                <StatTile
                  icon={ArrowDownLeftIcon}
                  label="Debits"
                  value={money(ledger.totalDebit)}
                />
                <StatTile
                  icon={ArrowUpRightIcon}
                  label="Credits"
                  value={money(ledger.totalCredit)}
                />
                <StatTile
                  icon={ScaleIcon}
                  label={lines.data?.truncated ? 'Partial balance' : 'Closing balance'}
                  value={money(ledger.closing)}
                  hint={
                    lines.data?.truncated
                      ? 'After the last loaded line'
                      : range
                        ? `On ${dayMediumLabel(range.to)}`
                        : undefined
                  }
                  tone={ledger.closing < 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  icon={ListOrderedIcon}
                  label="Lines"
                  value={formatCount(ledger.rows.length)}
                  hint={`${side === 'debit' ? 'Debit' : 'Credit'}-side account`}
                />
              </KpiRow>
            )}
            {lines.data?.truncated && (
              <Notice tone="warn" size="xs">
                Showing the first {formatCount(lines.data.lines.length)} of{' '}
                {countOf(lines.data.total, 'line')}. Pick a shorter period to see the rest; the
                closing balance covers only the lines shown.
              </Notice>
            )}
            {!ledgerMissing && refreshError && (
              <RefreshFailed
                quiet
                what="the account ledger"
                error={refreshError}
                onRetry={reloadLedger}
              />
            )}
            {ledgerError && ledgerMissing ? (
              <LoadFailed
                title="Could not load this account's ledger"
                error={ledgerError}
                onRetry={reloadLedger}
              />
            ) : !ledgerMissing ? (
              <ErpSection
                id="ledger"
                title="Ledger lines"
                count={filtered ? visible.length : ledger.rows.length}
                description={range ? rangeTitle(range.from, range.to) : undefined}
                landmark
                resetKeys={[accountId, range?.from, range?.to]}
              >
                <ErpToolbar
                  label="Ledger filters"
                  print="params"
                  start={
                    <>
                      <SearchField
                        label="Search ledger lines"
                        placeholder="Journal, source or description"
                        value={query}
                        onChange={setQuery}
                      />
                      <select
                        className={cn(INPUT_CLS, 'w-auto')}
                        aria-label="Posting side"
                        value={lineFilter}
                        onChange={(e) => setParam({ side: e.target.value })}
                      >
                        <option value="">Both sides</option>
                        <option value="debit">Debits</option>
                        <option value="credit">Credits</option>
                      </select>
                      {filtered && (
                        <Btn variant="quiet" onClick={clearLines}>
                          Clear line filters
                        </Btn>
                      )}
                    </>
                  }
                />
                {filtered && (
                  <Notice size="xs">
                    Balances include every posting up to each line. The footer totals only the lines
                    shown.
                  </Notice>
                )}
                <DataTable
                  label={`Ledger of ${accountLabel || 'the account'}${range ? `, ${rangeTitle(range.from, range.to)}` : ''}`}
                  columns={ledgerRowColumns(money)}
                  rows={visible}
                  rowKey={(row) => row.id}
                  loading={lines.loading || opening.loading}
                  failed={ledgerError !== null}
                  empty={
                    filtered
                      ? noMatchesEmpty({
                          query,
                          onClear: clearLines,
                          hint: 'Try another journal, description or side.',
                        })
                      : {
                          icon: <BookOpenTextIcon />,
                          title: 'No postings in this period',
                          hint: 'Pick a longer period, or another account.',
                        }
                  }
                  footer={
                    visible.length > 0 ? (
                      <tr>
                        <th scope="row" colSpan={4} className={cn(CELL, 'text-start')}>
                          {filtered
                            ? 'Total shown'
                            : lines.data?.truncated
                              ? 'Partial balance'
                              : 'Closing balance'}
                        </th>
                        <td className={cn(CELL, 'erp-num')}>
                          {money(
                            filtered
                              ? visible.reduce((sum, r) => sum + r.debit, 0)
                              : ledger.totalDebit,
                          )}
                        </td>
                        <td className={cn(CELL, 'erp-num')}>
                          {money(
                            filtered
                              ? visible.reduce((sum, r) => sum + r.credit, 0)
                              : ledger.totalCredit,
                          )}
                        </td>
                        <td className={cn(CELL, 'erp-num font-semibold')}>
                          {filtered ? '—' : money(ledger.closing)}
                        </td>
                      </tr>
                    ) : undefined
                  }
                />
              </ErpSection>
            ) : null}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
