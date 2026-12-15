import type { ErpEntityAction } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';
import { notViewersOwn } from '@erp/kit/actionRules';

/** Submit / approve / reject: the RMA request lifecycle functions. */
export const RMA_ACTIONS: readonly ErpEntityAction[] = [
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
    ...notViewersOwn({ users: ['created_by_id'] }, "You can't approve an RMA request you raised"),
  },
  {
    id: 'reject',
    label: 'Reject',
    from: ['submitted'],
    danger: true,
    reason: { label: 'Why it is rejected', required: true },
    run: callForRecord('rejectRmaRequest'),
    done: 'RMA request rejected',
    ...notViewersOwn({ users: ['created_by_id'] }, "You can't reject an RMA request you raised"),
  },
];
