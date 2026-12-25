import type { SharedDocument } from './sharedDocumentApi';
import { callPublicPage, savePublicFile, type PublicFile } from './publicPageApi';

/* A customer's own page (`/api/v1/public/customer-pages`, `/customer-visits`).
 * The link in the address names the company only. Who is asking is the visit:
 * its token is kept for this browser tab and travels in request bodies. */

export interface CustomerPageCompany {
  readonly name: string;
  readonly phone?: string;
  readonly email?: string;
  readonly address?: string;
}

export interface CustomerWelcome {
  readonly company: CustomerPageCompany;
  readonly message?: string;
}

export interface CustomerPaper {
  /** What the paper is opened by; absent when it has none of its own. */
  readonly document?: 'invoice' | 'sales_order';
  readonly id: string;
  readonly title: string;
  readonly number: string;
  readonly date: string;
  readonly status: string;
  readonly total: string;
  readonly owed?: string;
  readonly due?: string;
  readonly overdue?: boolean;
}

export interface CustomerPoints {
  readonly points: number;
  readonly tier?: string;
  readonly changes: readonly {
    readonly at: string;
    readonly points: number;
    readonly why: string;
  }[];
}

export interface CustomerTicket {
  readonly id: string;
  readonly number: string;
  readonly subject: string;
  readonly status: string;
  readonly opened_at: string;
  readonly messages?: readonly {
    readonly at: string;
    readonly mine: boolean;
    readonly text: string;
  }[];
}

/** What the visitor sees. A part the company does not use is null. */
export interface CustomerPageView {
  readonly company: CustomerPageCompany;
  readonly customer: string;
  readonly ends_at: string;
  readonly papers: {
    readonly invoices: readonly CustomerPaper[] | null;
    readonly orders: readonly CustomerPaper[] | null;
    readonly purchases: readonly CustomerPaper[] | null;
  } | null;
  readonly points: CustomerPoints | null;
  readonly tickets: readonly CustomerTicket[] | null;
  /** Each list holds this many at most, the newest. */
  readonly most: number;
}

export interface PaperOf {
  readonly document: string;
  readonly id: string;
}

const company = (link: string) => `customer-pages/${encodeURIComponent(link)}`;

export const fetchCustomerWelcome = (link: string, signal?: AbortSignal) =>
  callPublicPage<CustomerWelcome>(company(link), { signal });

export const askForMyPage = (link: string, email: string) =>
  callPublicPage<{ readonly sent: boolean }>(`${company(link)}/send`, { body: { email } });

export const openMyPage = (token: string) =>
  callPublicPage<{ readonly session: string; readonly ends_at: string }>('customer-visits/open', {
    body: { token },
  });

export const fetchMyPage = (session: string, signal?: AbortSignal) =>
  callPublicPage<CustomerPageView>('customer-visits/view', { body: { session }, signal });

export const fetchMyDocument = (session: string, paper: PaperOf, signal?: AbortSignal) =>
  callPublicPage<SharedDocument>('customer-visits/document', {
    body: { session, document: paper.document, id: paper.id },
    signal,
  });

export const downloadMyDocument = async (session: string, paper: PaperOf) =>
  savePublicFile(
    await callPublicPage<PublicFile>('customer-visits/pdf', {
      body: { session, document: paper.document, id: paper.id },
    }),
  );

export const payMyDocument = (session: string, paper: PaperOf) =>
  callPublicPage<{ readonly url: string }>('customer-visits/pay', {
    body: { session, document: paper.document, id: paper.id },
  });

/** The document after the customer came back from paying: the provider is asked first. */
export const fetchMyDocumentPaid = (session: string, paper: PaperOf, signal?: AbortSignal) =>
  callPublicPage<SharedDocument>('customer-visits/paid', {
    body: { session, document: paper.document, id: paper.id },
    signal,
  });

export const fetchMyTicket = (session: string, id: string, signal?: AbortSignal) =>
  callPublicPage<CustomerTicket>('customer-visits/ticket', { body: { session, id }, signal });

export const leaveMyPage = (session: string) =>
  callPublicPage<unknown>('customer-visits/leave', { body: { session } });

/* The visit outlives a reload of the tab and nothing else. */

const visitKey = (link: string) => `erp:customer-visit:${link}`;

export function savedVisit(link: string): string {
  try {
    return window.sessionStorage.getItem(visitKey(link)) ?? '';
  } catch {
    return '';
  }
}

export function saveVisit(link: string, session: string): void {
  try {
    if (session) window.sessionStorage.setItem(visitKey(link), session);
    else window.sessionStorage.removeItem(visitKey(link));
  } catch {
    // Storage is refused: the visit lasts until the page is reloaded.
  }
}

/* The paper a customer left to pay, so that they come back to it. */

const PAYING_KEY = 'erp:customer-paying';

export function keepPaying(paper: PaperOf | null): void {
  try {
    if (paper) window.sessionStorage.setItem(PAYING_KEY, `${paper.document}.${paper.id}`);
    else window.sessionStorage.removeItem(PAYING_KEY);
  } catch {
    // Storage is refused: the customer comes back to their list.
  }
}

export function keptPaying(): string {
  try {
    return window.sessionStorage.getItem(PAYING_KEY) ?? '';
  } catch {
    return '';
  }
}
