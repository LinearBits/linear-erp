import { useMemo, type ComponentProps } from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { accountLabel, moneyAccounts, type MoneyAccountUse } from '../lib/moneyAccounts';
import { useAccounts } from './useAccounts';

/**
 * Picks one of the company's own money accounts (cash, banks, the safe, card
 * clearing, company cards), limited to what `use` may name. Put it inside a
 * `Field`, which labels it.
 */
export function MoneyAccountSelect({
  use,
  value,
  empty,
  onChange,
  ...props
}: Omit<ComponentProps<'select'>, 'value' | 'onChange'> & {
  readonly use: MoneyAccountUse;
  readonly value: string;
  /** The first choice, for no account. */
  readonly empty: string;
  readonly onChange: (accountId: string) => void;
}) {
  const accounts = useAccounts();
  const items = useMemo(() => moneyAccounts(accounts.data?.items, use), [accounts.data, use]);
  const known = items.some((a) => a.id === value);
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
      {items.map((a) => (
        <option key={String(a.id)} value={String(a.id)}>
          {accountLabel(a)}
        </option>
      ))}
    </select>
  );
}
