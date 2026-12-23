import { callErpFunction } from '@erp-platform/api/client';

/** The page the company's customers open without an account (`/erp/my/<link>`). */
export interface CustomerPageSettings {
  /** Empty until the page is saved for the first time. */
  readonly link: string;
  readonly open: boolean;
  readonly message: string;
  /** This server can email the links, without which nobody gets in. */
  readonly emails_on: boolean;
}

export type CustomerVisitState = 'sent' | 'failed' | 'expired' | 'inside' | 'ended';

/** A link emailed to a customer, and the visit it opened. */
export interface CustomerVisitRecord {
  readonly id: string;
  readonly state: CustomerVisitState;
  readonly sent_to: string;
  readonly sent_at: string;
  /** Empty when the customer asked for it on the page. */
  readonly sent_by?: string;
  readonly opened_at?: string;
  readonly ip_address?: string;
  readonly device?: string;
  readonly mail_error?: string;
}

export interface CustomerVisits {
  readonly page_open: boolean;
  readonly visits: readonly CustomerVisitRecord[];
}

export const CUSTOMER_PAGE_KEY = 'fn:getCustomerPage:';
export const customerVisitsKey = (customerId: string) => `customers:page-visits:${customerId}`;

export const customerPageUrl = (link: string, origin: string) =>
  link ? `${origin}/erp/my/${link}` : '';

export const getCustomerPage = (signal?: AbortSignal) =>
  callErpFunction<CustomerPageSettings>('getCustomerPage', {}, signal);

export const saveCustomerPage = (page: { readonly open: boolean; readonly message: string }) =>
  callErpFunction<CustomerPageSettings>('saveCustomerPage', {
    open: page.open,
    message: page.message,
  });

export const replaceCustomerPageLink = () =>
  callErpFunction<CustomerPageSettings>('replaceCustomerPageLink', {});

export const listCustomerPageVisits = (customerId: string, signal?: AbortSignal) =>
  callErpFunction<CustomerVisits>('listCustomerPageVisits', { customer_id: customerId }, signal);

export const sendCustomerPageLink = (customerId: string) =>
  callErpFunction<CustomerVisits>('sendCustomerPageLink', { customer_id: customerId });

export const endCustomerPageVisits = (customerId: string) =>
  callErpFunction<CustomerVisits>('endCustomerPageVisits', { customer_id: customerId });
