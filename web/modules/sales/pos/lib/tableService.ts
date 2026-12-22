import { callErpFunction } from '@erp-platform/api/client';

/**
 * How a till that serves tables works, set in Settings → POS: the order types,
 * the service charge they carry, and the printer of each kitchen station.
 */

export const ORDER_TYPES = [
  { value: 'dine_in', label: 'Dine in' },
  { value: 'takeaway', label: 'Takeaway' },
  { value: 'delivery', label: 'Delivery' },
] as const;

export type OrderType = (typeof ORDER_TYPES)[number]['value'];

export function parseOrderType(raw: unknown): OrderType | undefined {
  return ORDER_TYPES.find((type) => type.value === raw)?.value;
}

/** "Dine in", or '' for a sale that has no order type. */
export function orderTypeLabel(raw: unknown): string {
  return ORDER_TYPES.find((type) => type.value === raw)?.label ?? '';
}

export interface ServiceChargeRule {
  readonly pct: number;
  /** Taxed at the company's own rate; otherwise no tax is added to it. */
  readonly taxed: boolean;
}

export interface TableService {
  readonly serviceCharge: ServiceChargeRule & { readonly orderTypes: readonly OrderType[] };
  /** A station's printer: `till` for the one connected to the till, or a network address. */
  readonly kitchenPrinters: Readonly<Record<string, string>>;
  /** Characters across the kitchen's paper: 48 on 80 mm, 32 on 58 mm. */
  readonly kitchenColumns: 32 | 48;
}

const asRecord = (raw: unknown): Record<string, unknown> =>
  raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {};

export function parseTableService(config: unknown): TableService {
  const settings = asRecord(asRecord(config)['company_settings']);
  const charge = asRecord(settings['service_charge']);
  const pct = Number(charge['pct']);
  const types = Array.isArray(charge['order_types']) ? charge['order_types'] : [];
  return {
    serviceCharge: {
      pct: Number.isFinite(pct) && pct > 0 ? pct : 0,
      taxed: charge['taxed'] !== false,
      orderTypes: types.map(parseOrderType).filter((t): t is OrderType => t !== undefined),
    },
    kitchenPrinters: Object.fromEntries(
      Object.entries(asRecord(settings['kitchen_printers'])).filter(
        (entry): entry is [string, string] => typeof entry[1] === 'string' && entry[1] !== '',
      ),
    ),
    kitchenColumns: settings['kitchen_paper_narrow'] === true ? 32 : 48,
  };
}

/** The company's table service settings, as the register's till loads them. */
export async function readTableService(
  registerId: string,
  signal?: AbortSignal,
): Promise<TableService> {
  return parseTableService(
    await callErpFunction<unknown>('getPosTerminalConfig', { register_id: registerId }, signal),
  );
}

/** The charge an order of this type carries, or null for none. */
export function serviceChargeOn(
  service: TableService | null | undefined,
  orderType: OrderType | undefined,
): ServiceChargeRule | null {
  const rule = service?.serviceCharge;
  if (!rule || !orderType || rule.pct <= 0 || !rule.orderTypes.includes(orderType)) return null;
  return { pct: rule.pct, taxed: rule.taxed };
}

export function serviceChargeLabel(pct: number): string {
  return `Service charge ${pct}%`;
}
