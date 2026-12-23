import type { RecordActionProps } from '@linearbits/sdk';
import { MembershipSaleSheet } from './MembershipSaleSheet';

/** Sell a membership from the customer's page. */
export default function CustomerMembershipSale({
  recordId,
  onChanged,
  onClose,
}: RecordActionProps) {
  return <MembershipSaleSheet customerId={recordId} onSaved={onChanged} onClose={onClose} />;
}
