import type { ErpEntityAction } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';

/**
 * Activate / suspend: the membership lifecycle functions. One that ended or was
 * never paid for is renewed instead; the server says so.
 */
export const MEMBER_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'activate',
    label: 'Activate',
    from: ['pending', 'inactive', 'suspended'],
    run: callForRecord('activateMembership'),
    done: 'Membership activated',
  },
  {
    id: 'suspend',
    label: 'Suspend',
    from: ['active'],
    danger: true,
    confirm: 'The member loses the tier’s benefits until the membership is activated again.',
    reason: { label: 'Why is this membership suspended?', required: true },
    run: callForRecord('suspendMembership'),
    done: 'Membership suspended',
  },
];
