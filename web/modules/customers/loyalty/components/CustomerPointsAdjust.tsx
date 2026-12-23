import type { RecordActionProps } from '@linearbits/sdk';
import { AdjustPointsSheet } from './AdjustPointsSheet';

/** Give or take back points without leaving the customer's page. */
export default function CustomerPointsAdjust({ recordId, onChanged, onClose }: RecordActionProps) {
  return <AdjustPointsSheet open customerId={recordId} onSaved={onChanged} onClose={onClose} />;
}
