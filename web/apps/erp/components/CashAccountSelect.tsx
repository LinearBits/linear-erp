import { type ComponentProps } from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';

type Accounts = ErpResource<Awaited<ReturnType<typeof listEntities>>>;

/** The company's active cash and bank accounts, which refunds and deposits move. */
export function useCashAccounts(): Accounts {
  return useErpResource('entity:Account:refund-cash-bank', (signal) =>
    listEntities('Account', {
      filter: {
        account_type: 'asset',
        // The server compares the subtype lowercased; a stored "Bank" counts.
        account_subtype: { $in: ['cash', 'bank', 'Cash', 'Bank', 'CASH', 'BANK'] },
        is_active: true,
      },
      sort: 'account_code',
      size: 100,
      fields: ['id', 'account_code', 'account_name'],
      signal,
    }),
  );
}

/** Picks one of `useCashAccounts`. Put it inside a `Field`, which labels it. */
export function CashAccountSelect({
  accounts,
  value,
  onChange,
  empty = 'Choose an account…',
  ...props
}: Omit<ComponentProps<'select'>, 'value' | 'onChange'> & {
  readonly accounts: Pick<Accounts, 'data' | 'error'>;
  readonly value: string;
  readonly onChange: (accountId: string) => void;
  /** The first choice, for no account. */
  readonly empty?: string;
}) {
  const items = accounts.data?.items ?? [];
  return (
    <select
      {...props}
      className={cn(INPUT_CLS, 'erp-select')}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">
        {accounts.data
          ? items.length
            ? empty
            : 'No active cash or bank accounts'
          : accounts.error
            ? "Couldn't load accounts. Close and try again."
            : 'Loading accounts…'}
      </option>
      {items.map((a) => (
        <option key={String(a['id'])} value={String(a['id'])}>
          {[a['account_code'], a['account_name']].filter(Boolean).join(' · ')}
        </option>
      ))}
    </select>
  );
}
