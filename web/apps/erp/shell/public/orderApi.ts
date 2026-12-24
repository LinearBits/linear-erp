import { callPublicPage } from '@erp/platform/publicPageApi';

/* A restaurant's ordering page (`/api/v1/public/order-pages/:link`) and one
 * guest's order (`/api/v1/public/order-visits/*`, by the token in their own
 * link, which travels in the body only). */

export type OnlineOrderType = 'takeaway' | 'delivery';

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
  readonly address: string;
  readonly note: string;
  readonly request_id: string;
  readonly website: string;
  readonly turnstile_token?: string;
}

export type OrderStatus = 'new' | 'accepted' | 'ready' | 'completed' | 'declined' | 'cancelled';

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
