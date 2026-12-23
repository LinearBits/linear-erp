import { callErpFunction } from './client';
import type { DocumentPdf } from './documentPdf';

/** A sales document or, by its customer's id, a statement. */
export interface LinkedDocument {
  readonly document: Exclude<DocumentPdf['document'], 'purchase_order'>;
  readonly id: string;
}

export interface DocumentLinkOpen {
  readonly device: string;
  readonly ip_address?: string;
  readonly times: number;
  readonly first_opened_at: string;
  readonly last_opened_at: string;
}

/** A link that opens the document without an account. Its address is not kept. */
export interface DocumentLink {
  readonly id: string;
  readonly period_from?: string;
  readonly period_to?: string;
  readonly sent_to?: string;
  readonly created_at: string;
  readonly expires_at: string;
  readonly revoked_at?: string;
  readonly decision?: 'accepted' | 'declined';
  readonly decided_at?: string;
  readonly decided_name?: string;
  readonly decided_ip?: string;
  readonly decision_note?: string;
  readonly opens: readonly DocumentLinkOpen[];
}

export interface DocumentLinks {
  /** The company has links switched on. */
  readonly enabled: boolean;
  readonly links: readonly DocumentLink[];
}

export const documentLinksKey = ({ document, id }: LinkedDocument) =>
  `sales:document-links:${document}:${id}`;

export const listDocumentLinks = ({ document, id }: LinkedDocument, signal?: AbortSignal) =>
  callErpFunction<DocumentLinks>('listDocumentLinks', { document, id }, signal);

/** Makes a link. Its `url` is in this answer only. */
export const createDocumentLink = ({ document, id }: LinkedDocument) =>
  callErpFunction<DocumentLink & { readonly url: string }>('createDocumentLink', { document, id });

export const revokeDocumentLink = (linkId: string) =>
  callErpFunction<{ readonly revoked: boolean }>('revokeDocumentLink', { link_id: linkId });
