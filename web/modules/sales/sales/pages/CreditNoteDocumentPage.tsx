import { SalesDocumentView } from '../components/SalesDocumentView';

/** `/erp/sales/credit-note?id=…`: a credit note as the customer sees it, with its next steps. */
export default function CreditNoteDocumentPage() {
  return <SalesDocumentView kind="credit-note" />;
}
