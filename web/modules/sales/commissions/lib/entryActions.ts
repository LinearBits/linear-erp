import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { ReasonRequired } from '@erp/components/entityActions';
import { allGates, notViewersOwn, type ActionGate } from '@erp/kit/actionRules';

const SELF_APPROVAL = 'self_approval_reason_required';

/** Named by `id` and not in a list, so what refuses the entry is thrown with the rule behind it. */
async function runEntry(fn: string, record: ErpRecord, extra: Record<string, unknown>) {
  const id = typeof record.id === 'string' ? record.id : '';
  if (!id) throw new Error('This entry has no id.');
  await callErpFunction(fn, { id, ...extra });
}

function needsOwnReason(error: unknown): boolean {
  const details = error instanceof ErpApiError ? error.details : null;
  return Boolean(
    details &&
    typeof details === 'object' &&
    'reason' in details &&
    details.reason === SELF_APPROVAL,
  );
}

async function approve(record: ErpRecord, input: ErpActionInput) {
  try {
    await runEntry(
      'approveCommissionEntries',
      record,
      input.reason ? { reason: input.reason } : {},
    );
  } catch (error) {
    if (input.reason || !needsOwnReason(error)) throw error;
    throw new ReasonRequired(
      'Why you are approving your own adjustment',
      'You entered this adjustment and are the company’s only approver, so approving it needs a reason.',
    );
  }
}

function markPaid(method: 'cash' | 'bank') {
  return (record: ErpRecord) =>
    runEntry('markCommissionEntriesPaid', record, { payment_method: method });
}

function voidEntry(record: ErpRecord, input: ErpActionInput) {
  return runEntry('voidCommissionEntries', record, {
    reason: input.reason || 'Voided from commission entries',
  });
}

/** Nobody approves, pays or voids their own commission. */
const NOT_OWN: ActionGate = notViewersOwn(
  { employees: ['employee_id'] },
  "You can't approve, pay or void your own commission",
);

/** A payslip pays an entry on a pay item: the item is cancelled before anything else happens to it. */
const NOT_IN_PAYROLL: ActionGate = {
  when: (record) => !record['payroll_item_id'],
  whenFields: ['payroll_item_id'],
  unavailableReason: 'Payroll is paying it. Cancel its pay item first',
};

const NOT_OWN_OR_IN_PAYROLL = allGates(NOT_OWN, NOT_IN_PAYROLL);

/** Approve / mark paid / void: they post the accrual, payment, and reversal journals. */
export const ENTRY_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'approve',
    label: 'Approve',
    from: ['pending'],
    confirm: 'Accrues the commission to commissions payable.',
    run: approve,
    done: 'Commission approved',
    ...NOT_OWN,
  },
  {
    id: 'pay-cash',
    label: 'Paid in cash',
    from: ['approved'],
    confirm:
      'Records the commission as paid in cash. No till is changed: to pay from an open till, use Pay out on the Commissions page.',
    run: markPaid('cash'),
    done: 'Commission marked paid',
    ...NOT_OWN_OR_IN_PAYROLL,
  },
  {
    id: 'pay-bank',
    label: 'Paid by bank',
    from: ['approved'],
    confirm: 'Records the commission as paid from the bank.',
    run: markPaid('bank'),
    done: 'Commission marked paid',
    ...NOT_OWN_OR_IN_PAYROLL,
  },
  {
    id: 'void',
    label: 'Void',
    from: ['pending', 'approved'],
    danger: true,
    confirm: 'An approved commission has its accrual reversed.',
    reason: { label: 'Void reason (optional)' },
    run: voidEntry,
    done: 'Commission voided',
    ...NOT_OWN_OR_IN_PAYROLL,
  },
];
