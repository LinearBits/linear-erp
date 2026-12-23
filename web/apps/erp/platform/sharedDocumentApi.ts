import { callPublicPage, savePublicFile, type PublicFile } from './publicPageApi';

/* A document behind its link (`/api/v1/public/shared-documents/*`). The token
 * is the link itself and travels in the body only. */

export interface SharedParty {
  readonly label?: string;
  readonly name: string;
  readonly details?: readonly string[];
}

export interface SharedTable {
  readonly columns: readonly { readonly title: string; readonly number?: boolean }[];
  readonly rows: readonly {
    readonly cells: readonly { readonly text: string; readonly detail?: string }[];
    readonly strong?: boolean;
  }[];
  readonly empty?: string;
}

export interface SharedTotal {
  readonly label: string;
  readonly amount: string;
  readonly strong?: boolean;
}

export type SharedQuotationState = 'open' | 'accepted' | 'declined' | 'expired' | 'cancelled';

export interface SharedDocument {
  readonly document: 'quotation' | 'sales_order' | 'invoice' | 'statement';
  readonly title: string;
  readonly number: string;
  /** Printed across the sheet: "Paid", "Cancelled". */
  readonly mark?: string;
  readonly seller: SharedParty;
  readonly parties?: readonly SharedParty[];
  readonly facts?: readonly { readonly label: string; readonly value: string }[];
  readonly lines: SharedTable;
  readonly totals?: readonly SharedTotal[];
  /** The text of the invoice's QR code. */
  readonly qr?: string;
  readonly after?: readonly SharedTable[];
  readonly sections?: readonly { readonly title: string; readonly text: string }[];
  readonly footer?: string;
  readonly logo_url?: string;
  /** Paid since it was issued, and what is still due. */
  readonly settled?: readonly SharedTotal[];
  readonly pay?: { readonly amount: string; readonly instructions: string };
  readonly quotation?: {
    readonly state: SharedQuotationState;
    readonly name?: string;
    readonly at?: string;
  };
  /** The state an answer refers to. */
  readonly version: string;
  readonly expires_at?: string;
}

export interface QuotationAnswer {
  readonly token: string;
  readonly decision: 'accepted' | 'declined';
  readonly name: string;
  readonly note: string;
  readonly version: string;
}

export const fetchSharedDocument = (token: string, signal?: AbortSignal) =>
  callPublicPage<SharedDocument>('shared-documents/view', { body: { token }, signal });

export const downloadSharedPdf = async (token: string) =>
  savePublicFile(await callPublicPage<PublicFile>('shared-documents/pdf', { body: { token } }));

export const answerQuotation = (answer: QuotationAnswer) =>
  callPublicPage<SharedDocument>('shared-documents/answer', { body: answer });
