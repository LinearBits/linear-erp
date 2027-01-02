import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';

/** The active cash and bank accounts payroll pays from: the server refuses any other. */
export function usePaidFromAccounts(): ErpResource<EntityPage> {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const financeOn = !enabled || enabled.size === 0 || enabled.has('finance');
  return useErpResource(
    financeOn && can('account:view') ? 'entity:Account:payroll-paid-from' : null,
    (signal) =>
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

/** Picks one of `usePaidFromAccounts`. */
export function PaidFromSelect({
  accounts,
  value,
  onChange,
  required = false,
  disabled = false,
  blank = 'Choose an account…',
}: {
  readonly accounts: ErpResource<EntityPage>;
  readonly value: string;
  readonly onChange: (id: string) => void;
  readonly required?: boolean;
  readonly disabled?: boolean;
  /** What leaving it unset says. */
  readonly blank?: string;
}) {
  const items = accounts.data?.items ?? [];
  return (
    <select
      className={cn(INPUT_CLS, 'erp-select')}
      name="payment_account_id"
      value={value}
      required={required}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">
        {accounts.data
          ? items.length
            ? blank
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
