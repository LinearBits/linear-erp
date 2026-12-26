import { callPublicPage } from '@erp/platform/publicPageApi';

/* A restaurant's ordering page (`/api/v1/public/order-pages/:link`) and one
 * guest's order (`/api/v1/public/order-visits/*`, by the token in their own
 * link, which travels in the body only). */

export type OnlineOrderType = 'takeaway' | 'delivery';

/** How guests pay: at the shop or on delivery, as they like, or by card on the page only. */
export type OrderPayment = 'shop' | 'choice' | 'online';

export interface OrderCompany {
  readonly name: string;
  readonly phone?: string;
  readonly email?: string;
  readonly address?: string;
  readonly time_zone: string;
}

export interface MenuOption {
  readonly id: string;
  readonly name: string;
  readonly price: number;
}

/** Choices made with a product: at least `min` of them, at most `max` (0 for any number). */
export interface MenuGroup {
  readonly id: string;
  readonly name: string;
  readonly min: number;
  readonly max: number;
  readonly options: readonly MenuOption[];
}

export interface MenuItem {
  readonly id: string;
  readonly name: string;
  readonly description?: string;
  readonly category_id: string;
  /** With variants, the lowest of their prices. */
  readonly price: number;
  readonly sold_out?: boolean;
  readonly variants?: readonly MenuOption[];
  readonly group_ids?: readonly string[];
}

export interface OrderPage {
  readonly company: OrderCompany;
  readonly currency?: string;
  readonly prices_include_tax: boolean;
  readonly message?: string;
  readonly takeaway: boolean;
  readonly delivery: boolean;
  readonly delivery_fee: number;
  readonly min_order: number;
  readonly prep_minutes: number;
  /** An order can be made as soon as possible; `times` are the later ones. */
  readonly open_now: boolean;
  readonly times: readonly string[];
  readonly categories: readonly { readonly id: string; readonly name: string }[];
  readonly items: readonly MenuItem[];
  readonly groups: readonly MenuGroup[];
  readonly turnstile_site_key?: string;
  /** A guest who leaves an email address is emailed about the order. */
  readonly emails?: boolean;
  /** The guest is texted about the order, on the phone they give. */
  readonly texts?: boolean;
  readonly payment?: OrderPayment;
}

export interface PricedLine {
  readonly name: string;
  readonly quantity: number;
  readonly modifiers?: readonly { readonly id: string; readonly name: string }[];
  readonly note?: string;
  readonly gross: number;
  readonly delivery_fee?: boolean;
}

export interface PricedOrder {
  readonly lines: readonly PricedLine[];
  readonly currency: string;
  readonly prices_include_tax: boolean;
  readonly subtotal: number;
  readonly service_charge: number;
  readonly tax: number;
  readonly total: number;
  /** How much more it takes to reach the smallest order. */
  readonly missing: number;
}

export interface QuoteLine {
  readonly product_id: string;
  readonly variant_id: string;
  readonly quantity: number;
  readonly option_ids: readonly string[];
  readonly note: string;
}

export interface OrderRequest {
  readonly order_type: OnlineOrderType;
  readonly lines: readonly QuoteLine[];
  /** What the guest was shown: the server refuses the order when it is another by now. */
  readonly total: number;
  /** One of the page's times; empty for as soon as possible. */
  readonly wanted_at: string;
  readonly name: string;
  readonly phone: string;
  /** Empty when the guest left none. */
  readonly email?: string;
  readonly address: string;
  readonly note: string;
  readonly request_id: string;
  /** The guest pays by card on the page, where the page lets them choose. */
  readonly pay_online?: boolean;
  readonly website: string;
  readonly turnstile_token?: string;
}

export type OrderStatus = 'new' | 'accepted' | 'ready' | 'completed' | 'declined' | 'cancelled';

/** Where paying an order online stands, as the server says. */
export interface OrderPay {
  readonly state:
    | 'awaiting'
    | 'processing'
    | 'checking'
    | 'paid'
    | 'returning'
    | 'refunded'
    | 'unpaid';
  /** What is to pay while the order waits for it, else what was paid. */
  readonly amount: number;
  /** When an order that is not paid is called off. */
  readonly until?: string;
  readonly can_pay?: boolean;
  /** `expired` or `failed` when the newest try took no money. */
  readonly last?: string;
  /** On its way back to the guest, and what went back. */
  readonly returning?: number;
  readonly returned?: number;
}

export interface OrderVisit extends PricedOrder {
  readonly company: OrderCompany;
  readonly number: string;
  readonly status: OrderStatus;
  readonly order_type: OnlineOrderType;
  readonly wanted_at?: string;
  readonly ready_at?: string;
  readonly reason?: string;
  /** Opens the order again; given once, to who just sent it. */
  readonly token?: string;
  /** The guest is emailed, or texted, when the order changes. */
  readonly emailed?: boolean;
  readonly texted?: boolean;
  /** Missing for an order that is paid at the shop or on delivery. */
  readonly pay?: OrderPay;
}

const page = (link: string) => `order-pages/${encodeURIComponent(link)}`;

export const fetchOrderPage = (link: string, signal?: AbortSignal) =>
  callPublicPage<OrderPage>(page(link), { signal });

export const quoteOrder = (
  link: string,
  body: { readonly order_type: OnlineOrderType; readonly lines: readonly QuoteLine[] },
  signal?: AbortSignal,
) => callPublicPage<PricedOrder>(`${page(link)}/quote`, { body, signal });

export const sendOrder = (link: string, body: OrderRequest) =>
  callPublicPage<OrderVisit>(page(link), { body });

export const fetchOrderVisit = (token: string, signal?: AbortSignal) =>
  callPublicPage<OrderVisit>('order-visits/view', { body: { token }, signal });

export const cancelOrderVisit = (token: string) =>
  callPublicPage<OrderVisit>('order-visits/cancel', { body: { token } });

/** The payment provider's page for the order; the server names the amount. */
export const payOrderVisit = (token: string) =>
  callPublicPage<{ readonly url: string }>('order-visits/pay', { body: { token } });

/** The order, after the payment provider was asked where its payment stands. */
export const fetchOrderPaid = (token: string, signal?: AbortSignal) =>
  callPublicPage<OrderVisit>('order-visits/paid', { body: { token }, signal });
