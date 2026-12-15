import { SalesDocumentView } from '../ui/SalesDocumentView';

/** `/erp/sales/order?id=…`: a sales order as the customer sees it, with its next steps. */
export default function OrderDocumentPage() {
  return <SalesDocumentView kind="order" />;
}
