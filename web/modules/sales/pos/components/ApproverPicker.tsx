import { useEffect } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { fetchTerminalCashiers } from '../lib/terminalAuth';

/**
 * Who approves with their PIN. A cashier may not read the employee list, so on
 * a paired till they pick from the staff the terminal already knows who can
 * approve; anyone who may read employees searches them.
 */
export function ApproverPicker({
  value,
  onChange,
}: {
  readonly value: string;
  readonly onChange: (employeeId: string) => void;
}) {
  const readsEmployees = useErpCan()('employees:view');
  const staff = useErpResource(readsEmployees ? null : 'pos:terminal-approvers', async () =>
    (await fetchTerminalCashiers()).filter((s) => s.employeeId && s.roleTier !== 'cashier'),
  );
  const approvers = staff.data ?? [];
  const only = approvers.length === 1 ? approvers[0]?.employeeId : undefined;
  useEffect(() => {
    if (only && !value) onChange(only);
  }, [only, value, onChange]);

  if (readsEmployees) {
    return (
      <RefPicker
        entity="Employee"
        name="approval-manager"
        label="Manager"
        value={value}
        onChange={onChange}
        placeholder="Find the manager"
      />
    );
  }
  if (approvers.length === 0) {
    return (
      <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {staff.loading
          ? 'Loading the managers…'
          : 'No supervisor or manager has a PIN for this till. Ask remotely, or use their email and password.'}
      </p>
    );
  }
  return (
    <div role="radiogroup" aria-label="Manager" className="flex flex-wrap gap-1.5">
      {approvers.map((person) => (
        <button
          tabIndex={0}
          key={person.employeeId}
          type="button"
          role="radio"
          aria-checked={value === person.employeeId}
          onClick={() => onChange(person.employeeId)}
          className={cn(
            focusRing,
            chromeText.sm,
            'min-h-11 rounded-[var(--radius)] border px-3 font-medium text-ink',
            value === person.employeeId
              ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)]'
              : 'border-border-control bg-control hover:border-[var(--eh-ink)]',
          )}
        >
          {person.fullName}
        </button>
      ))}
    </div>
  );
}
