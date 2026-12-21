import { useEffect } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { fetchTillApprovers } from '../lib/tillStaff';

/** Who approves with their PIN: the supervisors and managers who set one. */
export function ApproverPicker({
  value,
  onChange,
}: {
  readonly value: string;
  readonly onChange: (employeeId: string) => void;
}) {
  const staff = useErpResource('pos:till-approvers', fetchTillApprovers);
  const approvers = staff.data ?? [];
  const only = approvers.length === 1 ? approvers[0]?.employeeId : undefined;
  useEffect(() => {
    if (only && !value) onChange(only);
  }, [only, value, onChange]);

  if (approvers.length === 0) {
    return (
      <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {staff.loading
          ? 'Loading the managers…'
          : staff.error
            ? 'Could not load the managers. Ask remotely instead.'
            : 'No supervisor or manager has a till PIN yet. Ask remotely instead.'}
      </p>
    );
  }
  return (
    <div role="radiogroup" aria-label="Who approves" className="flex flex-wrap gap-1.5">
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
            'min-h-11 rounded-[var(--radius)] border px-3 text-start font-medium text-ink',
            value === person.employeeId
              ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)]'
              : 'border-border-control bg-control hover:border-[var(--eh-ink)]',
          )}
        >
          {person.name}
          <span className={cn(chromeText.xs, 'block font-normal text-ink3')}>{person.role}</span>
        </button>
      ))}
    </div>
  );
}
