import { SalesDocumentView } from '../components/SalesDocumentView';

/** `/erp/sales/invoice?id=…`: a sales invoice as the customer sees it, with its next steps. */
export default function InvoiceDocumentPage() {
  return <SalesDocumentView kind="invoice" />;
}
