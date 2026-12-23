import { saveBlob } from './attachments';
import { callErpFunction } from './client';

/** A document the server draws as a PDF. A statement's id is its customer. */
export interface DocumentPdf {
  readonly document: 'quotation' | 'sales_order' | 'invoice' | 'statement' | 'purchase_order';
  readonly id: string;
}

interface PdfFile {
  readonly file_name: string;
  readonly content_type: string;
  /** Base64. */
  readonly content: string;
}

/** Saves the document's PDF to the person's computer. */
export async function downloadDocumentPdf({ document, id }: DocumentPdf): Promise<void> {
  const file =
    document === 'purchase_order'
      ? await callErpFunction<PdfFile>('getPurchaseOrderPdf', { purchase_order_id: id })
      : await callErpFunction<PdfFile>('getSalesDocumentPdf', { document, id });
  const bytes = Uint8Array.from(atob(file.content), (char) => char.charCodeAt(0));
  saveBlob(new Blob([bytes], { type: file.content_type }), file.file_name);
}
