import { useEffect, useMemo, useRef, useState } from 'react';
import { FolderTreeIcon, Link2Icon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyState,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { collectPages } from '@erp/kit/collectPages';
import { matchTerms } from '@erp/kit/termSearch';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import {
  groupPostingAccounts,
  missingPostingAccounts,
  type PostingAccountRow,
} from '../lib/financeSettings';
import { errorText } from '../lib/common';
import { SettingRow, SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import { ReadOnlyNote } from '../components/SettingsParts';
import { usePostingAccounts } from '../lib/data';

interface AccountOption {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly type: string;
  readonly active: boolean;
}

function readAccounts(items: readonly ErpRecord[]): AccountOption[] {
  return items
    .map((r) => ({
      id: typeof r.id === 'string' ? r.id : '',
      code: typeof r['account_code'] === 'string' ? r['account_code'] : '',
      name: typeof r['account_name'] === 'string' ? r['account_name'] : '',
      type: typeof r['account_type'] === 'string' ? r['account_type'].toLowerCase() : '',
      active: r['is_active'] !== false,
    }))
    .filter((a) => a.id);
}

function PostingAccountSelect({
  row,
  accounts,
  canEdit,
  busy,
  onPick,
}: {
  readonly row: PostingAccountRow;
  readonly accounts: readonly AccountOption[];
  readonly canEdit: boolean;
  readonly busy: 'this' | 'other' | null;
  readonly onPick: (accountId: string) => void;
}) {
  const choices = accounts.filter(
    (a) => a.type === row.accountType && (a.active || a.id === row.accountId),
  );
  const current = accounts.find((a) => a.id === row.accountId);
  if (!canEdit) {
    return (
      <span className={cn(chromeText.sm, current ? 'text-ink' : 'text-warn')}>
        {current
          ? `${current.code} · ${current.name}${current.active ? '' : ' (inactive)'}`
          : row.accountId
            ? 'Set'
            : 'Not set'}
      </span>
    );
  }
  return (
    <select
      aria-label={`Account for ${row.label}`}
      data-posting-symbol={row.symbol}
      className={cn(INPUT_CLS, 'erp-select w-full', !row.accountId && 'border-warn')}
      value={row.accountId}
      disabled={busy !== null}
      aria-busy={busy === 'this' || undefined}
      onChange={(e) => e.target.value && onPick(e.target.value)}
    >
      {!row.accountId && <option value="">Choose an account…</option>}
      {row.accountId && !choices.some((choice) => choice.id === row.accountId) && (
        <option value={row.accountId} disabled>
          Account unavailable
        </option>
      )}
      {choices.map((a) => (
        <option key={a.id} value={a.id} disabled={!a.active}>
          {`${a.code} · ${a.name}${a.active ? '' : ' (inactive)'}`}
        </option>
      ))}
    </select>
  );
}

/**
 * The default account each kind of posting books to (`getPostingAccounts` /
 * `setPostingAccount`); each choice saves at once. The viewer may narrow the
 * list to the accounts still to set; there, a choice that takes its row off
 * the list moves focus to the next account still to set.
 */
export function PostingAccountsPanel({
  canView,
  canEdit,
}: {
  readonly canView: boolean;
  readonly canEdit: boolean;
}) {
  const toast = useToast();
  const posting = usePostingAccounts(canView);
  const accounts = useReviewResource(canView ? 'settings:accounts' : null, async (signal) => {
    const result = await collectPages(
      (page, size) =>
        listEntities('Account', {
          page,
          size,
          sort: 'account_code',
          fields: ['id', 'account_code', 'account_name', 'account_type', 'is_active'],
          signal,
        }),
      { maxPages: Infinity },
    );
    if (result.truncated)
      throw new Error('The account list changed during loading. Refresh to continue.');
    return readAccounts(result.items);
  });
  const [search, setSearch] = useState('');
  const [issuesOnly, setIssuesOnly] = useState(false);
  const submitting = useRef(false);
  const [busySymbol, setBusySymbol] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [missingOnly, setMissingOnly] = useScreenPref<boolean>('missingAccounts', false);
  const rows = useMemo(() => posting.data ?? [], [posting.data]);
  const missing = missingPostingAccounts(rows);
  const narrowed = missingOnly && missing > 0;
  const byId = useMemo(
    () => new Map((accounts.data ?? []).map((account) => [account.id, account])),
    [accounts.data],
  );
  const issues = useMemo(
    () =>
      new Set(
        rows
          .filter((row) => {
            if (!row.accountId || !accounts.data) return false;
            const account = byId.get(row.accountId);
            return !account?.active || account.type !== row.accountType;
          })
          .map((row) => row.symbol),
      ),
    [rows, accounts.data, byId],
  );
  const filterIssues = issuesOnly && issues.size > 0;
  const accountError = accounts.lastError ?? accounts.error;
  const postingError = posting.lastError ?? posting.error;
  const writable =
    canEdit &&
    Boolean(accounts.data) &&
    !accounts.loading &&
    !posting.loading &&
    !accountError &&
    !postingError;
  const matches = useMemo(() => matchTerms(search), [search]);
  const groups = useMemo(
    () =>
      groupPostingAccounts(
        rows.filter((row) => {
          const account = byId.get(row.accountId);
          return (
            (!narrowed || !row.accountId) &&
            (!filterIssues || issues.has(row.symbol)) &&
            matches(row.label, row.symbol, account?.code ?? '', account?.name ?? '')
          );
        }),
      ),
    [rows, narrowed, byId, filterIssues, issues, matches],
  );

  const gridRef = useRef<HTMLDivElement>(null);
  const focusAfter = useRef<string | null>(null);
  useEffect(() => {
    const symbol = focusAfter.current;
    if (busySymbol !== null || symbol === null) return;
    focusAfter.current = null;
    [...(gridRef.current?.querySelectorAll<HTMLSelectElement>('select[data-posting-symbol]') ?? [])]
      .find((el) => el.dataset['postingSymbol'] === symbol)
      ?.focus();
  }, [busySymbol]);

  const pick = async (row: PostingAccountRow, accountId: string) => {
    const account = byId.get(accountId);
    if (submitting.current || !writable || !account?.active || account.type !== row.accountType)
      return;
    submitting.current = true;
    const shown = groups.flatMap((g) => g.rows);
    const at = shown.findIndex((r) => r.symbol === row.symbol);
    const next = narrowed
      ? [...shown.slice(at + 1), ...shown.slice(0, Math.max(at, 0))].find((r) => !r.accountId)
      : undefined;
    setBusySymbol(row.symbol);
    setError(null);
    try {
      await callErpFunction('setPostingAccount', { symbol: row.symbol, account_id: accountId });
      invalidateErpResources('settings:posting');
      focusAfter.current = next?.symbol ?? null;
      toast.push(`${row.label} now books to the chosen account`, 'success');
    } catch (err) {
      setError(errorText(err, 'Could not set this account.'));
    } finally {
      submitting.current = false;
      setBusySymbol(null);
    }
  };

  return (
    <ErpSection
      title="Default accounts"
      domId="posting-accounts"
      className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
      description="Choose the accounts used by each posting type. Each selection saves immediately."
      landmark
      padded={rows.length === 0}
      actions={
        rows.length > 0 && (
          <>
            {missing > 0 && (
              <ErpSwitch
                label="Only not set"
                checked={narrowed}
                onChange={(value) => {
                  setMissingOnly(value);
                  if (value) setIssuesOnly(false);
                }}
              />
            )}
            {issues.size > 0 && (
              <ErpSwitch
                label="Only unavailable"
                checked={filterIssues}
                onChange={(value) => {
                  setIssuesOnly(value);
                  if (value) setMissingOnly(false);
                }}
              />
            )}
            <Chip tone={missing > 0 || issues.size > 0 ? 'warn' : 'good'}>
              {missing > 0
                ? `${formatCount(missing)} not set`
                : issues.size > 0
                  ? `${formatCount(issues.size)} unavailable`
                  : 'All set'}
            </Chip>
          </>
        )
      }
    >
      {!canView ? (
        <ReadOnlyNote>Your role cannot see the chart of accounts.</ReadOnlyNote>
      ) : posting.error && !posting.data ? (
        <LoadFailed
          bare
          title="Could not load the default accounts"
          error={posting.error}
          onRetry={posting.reload}
        />
      ) : !posting.data ? (
        <ErpStack tight role="status" aria-busy="true" aria-label="Loading default accounts">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-8" />
          ))}
        </ErpStack>
      ) : rows.length === 0 ? (
        <EmptyState
          icon={<Link2Icon />}
          title="No posting profile yet"
          hint="Load the standard chart of accounts to fill the default accounts."
          action={
            <ButtonLink
              to={erpModulePath('finance', 'accounts')}
              icon={<FolderTreeIcon className="size-3.5" />}
            >
              Open the chart of accounts
            </ButtonLink>
          }
        />
      ) : (
        <>
          {error && <ErpFormError className="m-3">{error}</ErpFormError>}
          {postingError && (
            <InlineLoadFailed
              quiet
              className="m-3"
              what="the default accounts"
              error={postingError}
              onRetry={posting.reload}
            />
          )}
          {accountError &&
            (accounts.data ? (
              <InlineLoadFailed
                quiet
                className="m-3"
                what="the latest account list"
                error={accountError}
                onRetry={accounts.reload}
              />
            ) : (
              <LoadFailed
                bare
                className="m-3"
                title="The account list could not be read; choices are hidden"
                error={accountError}
                onRetry={accounts.reload}
              />
            ))}
          <div className="p-3">
            <SearchField
              value={search}
              onChange={setSearch}
              label="Search posting accounts"
              placeholder="Posting, account name or code"
            />
          </div>
          {groups.length === 0 && (
            <NoMatches
              query={search}
              title="No matching postings"
              hint="Try another name or account code."
              onClear={() => {
                setSearch('');
                setMissingOnly(false);
                setIssuesOnly(false);
              }}
            />
          )}
          <div ref={gridRef}>
            {groups.map((group) => (
              <section
                key={group.type}
                aria-label={group.label}
                className="border-t border-edge first:border-t-0"
              >
                <h3
                  className={cn(
                    chromeText.xs,
                    'm-0 flex items-center gap-2 bg-surface-75 px-4 py-2 font-semibold text-ink2',
                  )}
                >
                  {group.label}
                  {group.missing > 0 && !narrowed && (
                    <Chip tone="warn">{`${formatCount(group.missing)} missing`}</Chip>
                  )}
                </h3>
                <SettingRows>
                  {group.rows.map((row) => (
                    <SettingRow
                      key={row.symbol}
                      label={
                        <span className="inline-flex min-w-0 items-center gap-2">
                          <span
                            aria-hidden="true"
                            className={cn(
                              'size-1.5 shrink-0 rounded-full',
                              row.accountId ? 'bg-[var(--eh)]' : 'bg-warn',
                            )}
                          />
                          {row.label}
                          {issues.has(row.symbol) && <Chip tone="warn">Unavailable</Chip>}
                        </span>
                      }
                    >
                      <PostingAccountSelect
                        row={row}
                        accounts={accounts.data ?? []}
                        canEdit={canEdit && accounts.data !== undefined}
                        busy={
                          busySymbol === row.symbol
                            ? 'this'
                            : writable && !busySymbol
                              ? null
                              : 'other'
                        }
                        onPick={(id) => void pick(row, id)}
                      />
                    </SettingRow>
                  ))}
                </SettingRows>
              </section>
            ))}
          </div>
        </>
      )}
    </ErpSection>
  );
}
