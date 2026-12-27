import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { ReasonRequired } from '@erp/components/entityActions';
import { allGates, notViewersOwn, type ActionGate } from '@erp/kit/actionRules';
import type { EntriesResponse, EntryResult } from './approval';

const SELF_APPROVAL = 'self_approval_reason_required';

/** The entry functions take id lists and report each entry's refusal inside a 200. */
async function runEntries(
  fn: string,
  record: ErpRecord,
  extra: Record<string, unknown>,
): Promise<EntryResult | null> {
  const id = typeof record.id === 'string' ? record.id : '';
  if (!id) throw new Error('This entry has no id.');
  const response = await callErpFunction<EntriesResponse | null>(fn, { ids: [id], ...extra });
  const failure = response?.results?.find((r) => r.ok === false);
  if (failure) return failure;
  return (response?.failed ?? 0) > 0 ? {} : null;
}

function refuse(result: EntryResult): never {
  throw new Error(result.error || 'The server refused this entry.');
}

async function approve(record: ErpRecord, input: ErpActionInput) {
  const failure = await runEntries(
    'approveCommissionEntries',
    record,
    input.reason ? { reason: input.reason } : {},
  );
  if (!failure) return;
  if (failure.code === SELF_APPROVAL && !input.reason) {
    throw new ReasonRequired(
      'Why you are approving your own adjustment',
      'You entered this adjustment and are the company’s only approver, so approving it needs a reason.',
    );
  }
  refuse(failure);
}

function markPaid(method: 'cash' | 'bank') {
  return async (record: ErpRecord) => {
    const failure = await runEntries('markCommissionEntriesPaid', record, {
      payment_method: method,
    });
    if (failure) refuse(failure);
  };
}

async function voidEntry(record: ErpRecord, input: ErpActionInput) {
  const failure = await runEntries('voidCommissionEntries', record, {
    reason: input.reason || 'Voided from commission entries',
  });
  if (failure) refuse(failure);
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
