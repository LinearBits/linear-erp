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
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import {
  groupPostingAccounts,
  missingPostingAccounts,
  type PostingAccountRow,
} from '../lib/financeSettings';
import { errorText } from '../lib/common';
import { ReadOnlyNote } from '../components/SettingsParts';
import { usePostingAccounts } from '../data';

const ACCOUNT_LIMIT = 200;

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
        {current ? `${current.code} · ${current.name}` : row.accountId ? 'Set' : 'Not set'}
      </span>
    );
  }
  return (
    <select
      aria-label={`Account for ${row.label}`}
      data-posting-symbol={row.symbol}
      className={cn(INPUT_CLS, 'erp-select w-full sm:w-72', !row.accountId && 'border-warn')}
      value={row.accountId}
      disabled={busy === 'other'}
      aria-busy={busy === 'this' || undefined}
      onChange={(e) => e.target.value && onPick(e.target.value)}
    >
      {!row.accountId && <option value="">Choose an account…</option>}
      {row.accountId && !current && <option value={row.accountId}>The account set now</option>}
      {choices.map((a) => (
        <option key={a.id} value={a.id}>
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
  const accounts = useErpResource(canView ? 'settings:accounts' : null, async (signal) =>
    readAccounts(
      (
        await listEntities('Account', {
          size: ACCOUNT_LIMIT,
          sort: 'account_code',
          fields: ['id', 'account_code', 'account_name', 'account_type', 'is_active'],
          signal,
        })
      ).items,
    ),
  );
  const [busySymbol, setBusySymbol] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [missingOnly, setMissingOnly] = useScreenPref<boolean>('missingAccounts', false);
  const rows = useMemo(() => posting.data ?? [], [posting.data]);
  const missing = missingPostingAccounts(rows);
  const narrowed = missingOnly && missing > 0;
  const groups = useMemo(
    () => groupPostingAccounts(narrowed ? rows.filter((r) => !r.accountId) : rows),
    [rows, narrowed],
  );

  const gridRef = useRef<HTMLElement>(null);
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
    if (busySymbol !== null) return;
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
      setBusySymbol(null);
    }
  };

  return (
    <ErpSection
      title="Default accounts"
      domId="posting-accounts"
      className="scroll-mt-6"
      description="Choose the accounts used by each posting type. Each selection saves immediately."
      landmark
      padded
      actions={
        rows.length > 0 && (
          <>
            {missing > 0 && (
              <ErpSwitch label="Only not set" checked={missingOnly} onChange={setMissingOnly} />
            )}
            <Chip tone={missing > 0 ? 'warn' : 'good'}>
              {missing > 0 ? `${formatCount(missing)} not set` : 'All set'}
            </Chip>
          </>
        )
      }
    >
      <ErpStack tight>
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
            {error && <ErpFormError>{error}</ErpFormError>}
            {accounts.error &&
              (accounts.data ? (
                <InlineLoadFailed
                  quiet
                  what="the latest account list"
                  error={accounts.error}
                  onRetry={accounts.reload}
                />
              ) : (
                <LoadFailed
                  bare
                  title="The account list could not be read; choices are hidden"
                  error={accounts.error}
                  onRetry={accounts.reload}
                />
              ))}
            <ErpGrid ref={gridRef} min="24rem" align="start">
              {groups.map((group) => (
                <section key={group.type} aria-label={group.label} className="min-w-0">
                  <h3
                    className={cn(
                      chromeText.xs,
                      'mb-1 flex items-center gap-2 font-semibold tracking-wide text-[var(--eh-ink)] uppercase',
                    )}
                  >
                    {group.label}
                    {group.missing > 0 && !narrowed && (
                      <Chip tone="warn">{`${formatCount(group.missing)} missing`}</Chip>
                    )}
                  </h3>
                  <ul className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge">
                    {group.rows.map((row) => (
                      <li
                        key={row.symbol}
                        className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-2.5 py-2"
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <span
                            aria-hidden="true"
                            className={cn(
                              'size-1.5 shrink-0 rounded-full',
                              row.accountId ? 'bg-[var(--eh)]' : 'bg-warn',
                            )}
                          />
                          <span className={cn(chromeText.sm, 'min-w-0 text-ink')}>{row.label}</span>
                        </span>
                        <PostingAccountSelect
                          row={row}
                          accounts={accounts.data ?? []}
                          canEdit={canEdit && (!accounts.error || accounts.data !== undefined)}
                          busy={
                            busySymbol === null
                              ? null
                              : busySymbol === row.symbol
                                ? 'this'
                                : 'other'
                          }
                          onPick={(id) => void pick(row, id)}
                        />
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </ErpGrid>
          </>
        )}
      </ErpStack>
    </ErpSection>
  );
}
