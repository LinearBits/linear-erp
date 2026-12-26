import { useMemo, type ComponentProps } from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { accountLabel, moneyAccounts } from '../lib/moneyAccounts';
import { useAccounts } from './useAccounts';

const TYPE_GROUPS: readonly (readonly [string, string])[] = [
  ['expense', 'Expenses'],
  ['revenue', 'Revenue'],
  ['asset', 'Assets'],
  ['liability', 'Liabilities'],
  ['equity', 'Equity'],
];

const OWN_DOCUMENTS = new Set(['accounts_receivable', 'accounts_payable']);

/** The account bank charges are posted to, from the company's posting accounts ('' while unknown). */
export function useBankChargesAccount(): string {
  const can = useErpCan();
  const posting = useErpResource<{
    items?: readonly { readonly symbol?: string; readonly account_id?: string }[];
  }>(can('account:view') ? 'fn:getPostingAccounts:bank-charges' : null, (signal) =>
    callErpFunction('getPostingAccounts', {}, signal),
  );
  return posting.data?.items?.find((i) => i.symbol === 'bank_charges')?.account_id ?? '';
}

/**
 * Picks the account a fee, interest or other bank movement is posted to: any
 * active account but the company's own money accounts, which take a transfer,
 * and receivables and payables, which take a payment. Put it inside a `Field`.
 */
export function PostToAccountSelect({
  value,
  empty = 'Choose an account',
  onChange,
  ...props
}: Omit<ComponentProps<'select'>, 'value' | 'onChange'> & {
  readonly value: string;
  readonly empty?: string;
  readonly onChange: (accountId: string) => void;
}) {
  const accounts = useAccounts();
  const groups = useMemo(() => {
    const items = accounts.data?.items ?? [];
    const own = new Set(moneyAccounts(items, 'transfer').map((a) => a.id));
    const usable = items.filter(
      (a) =>
        a['is_active'] !== false &&
        !own.has(a.id) &&
        !OWN_DOCUMENTS.has(String(a['account_subtype'] ?? '').toLowerCase()),
    );
    return TYPE_GROUPS.map(([type, label]) => ({
      label,
      items: usable.filter((a) => String(a['account_type'] ?? '').toLowerCase() === type),
    })).filter((g) => g.items.length > 0);
  }, [accounts.data]);
  const known = groups.some((g) => g.items.some((a) => a.id === value));
  return (
    <select
      {...props}
      className={cn(INPUT_CLS, 'erp-select')}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">{empty}</option>
      {accounts.error && !accounts.data && <option disabled>Could not load the accounts</option>}
      {value && !known && (
        <option value={value}>{accounts.data ? 'An account not offered here' : 'Loading…'}</option>
      )}
      {groups.map((g) => (
        <optgroup key={g.label} label={g.label}>
          {g.items.map((a) => (
            <option key={String(a.id)} value={String(a.id)}>
              {accountLabel(a)}
            </option>
          ))}
        </optgroup>
      ))}
    </select>
  );
}
