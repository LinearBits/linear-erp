import { SalesDocumentView } from '../components/SalesDocumentView';

/** `/erp/sales/quotation?id=…`: a quotation as the customer sees it, with its next steps. */
export default function QuotationDocumentPage() {
  return <SalesDocumentView kind="quotation" />;
}
