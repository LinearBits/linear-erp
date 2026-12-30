import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { accountLedgerPath } from '../lib/links';
import { groupAccounts, num, type StatementAccount } from '../lib/statements';

/**
 * The accounts behind a statement, by type, each a link to its ledger with
 * a running balance over the same dates. Folded until the viewer opens it;
 * the choice is remembered for the screen.
 */
export function AccountBalances({
  accounts,
  currency,
  from,
  to,
  title = 'Accounts behind the figures',
  searchable = false,
}: {
  readonly accounts: readonly StatementAccount[] | null | undefined;
  readonly currency: string | undefined;
  /** The ledger window's first day: the ledger opens with the balance before it. */
  readonly from: string;
  readonly to: string;
  readonly title?: string | undefined;
  readonly searchable?: boolean | undefined;
}) {
  const [query, setQuery] = useState('');
  const decimals = currencyMinorUnits(currency);
  const matches = matchTerms(query);
  const all = useMemo(() => groupAccounts(accounts, decimals), [accounts, decimals]);
  if (all.length === 0) return null;
  const filtered = searchable && query.trim() !== '';
  const groups = filtered
    ? all
        .map((group) => ({
          ...group,
          accounts: group.accounts.filter((account) =>
            matches(
              account.account_code,
              account.account_name,
              account.account_subtype,
              group.label,
            ),
          ),
        }))
        .filter((group) => group.accounts.length > 0)
    : all;
  const count = groups.reduce((sum, g) => sum + g.accounts.length, 0);
  return (
    <ErpSection
      title={title}
      count={count}
      description="Each account opens its ledger over the same dates."
      defaultCollapsed
      padded
      resetKeys={[from, to]}
    >
      {searchable && (
        <SearchField
          label="Find accounts"
          placeholder="Name, code or type"
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          className="mb-3 w-full max-w-xs"
        />
      )}
      {groups.length === 0 && (
        <NoMatches bare title="No matching accounts" query={query} onClear={() => setQuery('')} />
      )}
      <ErpGrid min="20rem">
        {groups.map((group) => (
          <section key={group.type} aria-label={group.label} className="min-w-0">
            <h3
              className={cn(
                chromeText.xs,
                'mb-1 flex items-baseline justify-between gap-2 font-semibold text-[var(--eh-ink,var(--text))] uppercase',
              )}
            >
              <span>{group.label}</span>
              {!filtered && <span className="erp-num">{formatMoney(group.total, currency)}</span>}
            </h3>
            <ul className="m-0 flex list-none flex-col p-0">
              {group.accounts.map((account) => (
                <li key={account.account_id}>
                  <Link
                    to={accountLedgerPath(account.account_id, from || undefined, to)}
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      RADIUS_CTRL,
                      'flex min-w-0 items-baseline gap-2 px-1.5 py-1 hover:bg-[var(--eh-soft,var(--panel2))]',
                    )}
                  >
                    <span className="w-12 shrink-0 font-mono text-ink3">
                      {account.account_code}
                    </span>
                    <span className="min-w-0 flex-1 truncate text-ink">{account.account_name}</span>
                    <span className="erp-num shrink-0 text-ink2">
                      {formatMoney(num(account.balance), currency)}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </ErpGrid>
    </ErpSection>
  );
}
