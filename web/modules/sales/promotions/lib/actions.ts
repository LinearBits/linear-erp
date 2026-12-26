import type { ErpEntityAction } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';

/** Launch / pause / resume / expire / cancel: the promotion lifecycle functions. */
export const LIFECYCLE: readonly ErpEntityAction[] = [
  {
    id: 'launch',
    label: 'Launch',
    from: ['draft'],
    run: callForRecord('launchPromotion'),
    done: 'Promotion launched',
  },
  {
    id: 'pause',
    label: 'Pause',
    from: ['active'],
    run: callForRecord('pausePromotion'),
    done: 'Promotion paused',
  },
  {
    id: 'resume',
    label: 'Resume',
    from: ['paused'],
    run: callForRecord('resumePromotion'),
    done: 'Promotion resumed',
  },
  {
    id: 'expire',
    label: 'Expire',
    from: ['active', 'paused'],
    danger: true,
    confirm: 'Ends the promotion now. An expired promotion cannot be resumed.',
    run: callForRecord('expirePromotion'),
    done: 'Promotion expired',
  },
  {
    id: 'cancel',
    label: 'Cancel',
    from: ['draft', 'active', 'paused'],
    danger: true,
    confirm: 'Withdraws the promotion. A cancelled promotion cannot be launched again.',
    run: callForRecord('cancelPromotion'),
    done: 'Promotion cancelled',
  },
];
