import type { RecordActionProps } from '@linearbits/sdk';
import { MembershipSaleSheet } from './MembershipSaleSheet';

/** Pay for one more period from the member's page. */
export default function MemberRenew({ recordId, onChanged, onClose }: RecordActionProps) {
  return <MembershipSaleSheet memberId={recordId} onSaved={onChanged} onClose={onClose} />;
}
