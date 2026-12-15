import { OpenItemsView } from '../ui/OpenItemsView';

/** Accounts payable: what is owed to each supplier, by when it falls due, with the way to pay it. */
export default function PayablesPage() {
  return <OpenItemsView side="payable" />;
}
