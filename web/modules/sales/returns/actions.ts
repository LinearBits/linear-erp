import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';
import { notSelfApproved } from '@erp/kit/actionRules';

/** A request's own page: its goods, what arrived, and how it ends. */
export function requestPath(id: string): string {
  return erpModulePath('returns', `requests/${encodeURIComponent(id)}`);
}

const OWNER = { users: ['created_by_id'] };

/** Submit / approve / reject / close / reopen: the RMA request lifecycle functions. */
export const RMA_STEPS: readonly ErpEntityAction[] = [
  {
    id: 'submit',
    label: 'Submit',
    from: ['draft'],
    run: callForRecord('submitRmaRequest'),
    done: 'RMA request submitted',
  },
  {
    id: 'approve',
    label: 'Approve',
    from: ['submitted'],
    run: callForRecord('approveRmaRequest'),
    done: 'RMA request approved',
    ...notSelfApproved("You can't approve an RMA request you raised", OWNER),
  },
  {
    id: 'reject',
    label: 'Reject',
    from: ['submitted'],
    danger: true,
    reason: { label: 'Why it is rejected', required: true },
    run: callForRecord('rejectRmaRequest'),
    done: 'RMA request rejected',
    ...notSelfApproved("You can't reject an RMA request you raised", OWNER),
  },
  {
    id: 'close',
    label: 'Close without settling',
    from: ['approved', 'received'],
    danger: true,
    reason: { label: 'Why nothing is given back', required: true },
    run: callForRecord('closeRmaRequest'),
    done: 'RMA request closed',
  },
  {
    id: 'reopen',
    label: 'Reopen',
    from: ['closed'],
    reason: { label: 'Why it is reopened', required: true },
    run: callForRecord('reopenRmaRequest'),
    done: 'RMA request reopened',
  },
];

/** The list's row actions: the request's page, then its steps. */
export const RMA_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'open',
    label: 'Open request',
    permission: 'rma_requests:view',
    // The page takes over the screen, so the row never finishes.
    run: (record: ErpRecord) => {
      window.history.pushState({}, '', requestPath(String(record.id ?? '')));
      window.dispatchEvent(new PopStateEvent('popstate'));
      return new Promise<never>(() => undefined);
    },
    done: 'Opening the request',
  },
  ...RMA_STEPS,
];
