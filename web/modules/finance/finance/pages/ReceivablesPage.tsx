import { OpenItemsView } from '../components/OpenItemsView';

/** Accounts receivable: what each customer owes, by how late, with the way to collect it. */
export default function ReceivablesPage() {
  return <OpenItemsView side="receivable" />;
}
