import { saveBlob } from './attachments';
import { callErpFunction } from './client';

/** A document the server draws as a PDF. A statement's id is its customer. */
export interface DocumentPdf {
  readonly document: 'quotation' | 'sales_order' | 'invoice' | 'statement' | 'purchase_order';
  readonly id: string;
}

interface ServerFile {
  readonly file_name: string;
  readonly content_type: string;
  /** Base64. */
  readonly content: string;
}

/** Saves the document's PDF to the person's computer. */
export async function downloadDocumentPdf({ document, id }: DocumentPdf): Promise<void> {
  saveServerFile(
    document === 'purchase_order'
      ? await callErpFunction<ServerFile>('getPurchaseOrderPdf', { purchase_order_id: id })
      : await callErpFunction<ServerFile>('getSalesDocumentPdf', { document, id }),
  );
}

/** Saves the electronic form (XML) that was made of an invoice or credit note. */
export async function downloadEInvoice(invoiceId: string): Promise<void> {
  saveServerFile(await callErpFunction<ServerFile>('getEInvoiceFile', { invoice_id: invoiceId }));
}

function saveServerFile(file: ServerFile) {
  const bytes = Uint8Array.from(atob(file.content), (char) => char.charCodeAt(0));
  saveBlob(new Blob([bytes], { type: file.content_type }), file.file_name);
}
