import type { ErpEntityAction } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';

/** Activate / pause / resume / cancel: the subscription lifecycle functions. */
export const SUBSCRIPTION_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'activate',
    label: 'Activate',
    from: ['pending'],
    run: callForRecord('activateSubscription'),
    done: 'Subscription activated',
  },
  {
    id: 'pause',
    label: 'Pause',
    from: ['active'],
    run: callForRecord('pauseSubscription'),
    done: 'Subscription paused',
  },
  {
    id: 'resume',
    label: 'Resume',
    from: ['paused'],
    run: callForRecord('resumeSubscription'),
    done: 'Subscription resumed',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['active', 'paused', 'overdue'],
    danger: true,
    confirm: 'Stops future billing. A cancelled subscription cannot be resumed.',
    reason: { label: 'Reason (optional)' },
    run: callForRecord('cancelSubscription'),
    done: 'Subscription cancelled',
  },
];
