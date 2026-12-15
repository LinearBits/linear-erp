import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { AccountInfo } from '../lib/planAccounts';

/** Picks an account that has no row in the plan yet; the select resets once one is chosen. */
export function AddAccountSelect({
  accounts,
  onAdd,
}: {
  readonly accounts: readonly AccountInfo[];
  readonly onAdd: (accountId: string) => void;
}) {
  return (
    <select
      aria-label="Add an account to the plan"
      className={cn(INPUT_CLS, 'erp-select w-44 py-1 sm:w-56')}
      value=""
      onChange={(e) => {
        const next = e.target.value;
        if (!next) return;
        onAdd(next);
      }}
    >
      <option value="">Add an account…</option>
      {accounts.map((a) => (
        <option key={a.id} value={a.id}>
          {a.label}
        </option>
      ))}
    </select>
  );
}
