import type { ErpRecord } from '@erp/kit/entity';
import {
  callErpFunction,
  createEntity,
  getEntity,
  listEntities,
  updateEntity,
} from '@erp-platform/api/client';
import { loadPages } from './loadPages';
import { measuredUnit } from './measured';

/**
 * A register's start-up reads (its context, init data, the POS users),
 * product-click telemetry, and the carts parked on the server for a register.
 */

function asRecord(value: unknown): ErpRecord | null {
  return value && typeof value === 'object' ? (value as ErpRecord) : null;
}

export async function recordPosProductClick(productId: string): Promise<void> {
  if (!productId) return;
  await callErpFunction('recordPosProductClick', { product_id: productId }).catch(() => undefined);
}

export async function resolvePosRegisterContext(
  registerId: string,
  signal?: AbortSignal,
): Promise<Record<string, unknown> | null> {
  return callErpFunction<Record<string, unknown> | null>(
    'resolvePosRegisterContext',
    { register_id: registerId },
    signal,
  );
}

export async function fetchPosInitData(
  registerId: string,
  mode: 'register_only' | 'essential' | 'secondary' | 'full' = 'register_only',
  signal?: AbortSignal,
): Promise<Record<string, unknown> | null> {
  return callErpFunction<Record<string, unknown> | null>(
    'getPosInitData',
    { register_id: registerId, mode },
    signal,
  );
}

/** Extracts the first non-empty warehouse ID from a register context or POS init payload. */
export const warehouseFromRegisterPayload = (
  ctx: Record<string, unknown> | null | undefined,
): string => {
  const data = asRecord(ctx?.['data']);
  const reg = asRecord(ctx?.['register']) ?? asRecord(data?.['register']);
  for (const candidate of [
    reg?.['warehouse_id'],
    ctx?.['stock_warehouse_id'],
    data?.['stock_warehouse_id'],
    ctx?.['warehouse_id'],
  ]) {
    if (typeof candidate === 'string' && candidate.trim()) return candidate.trim();
  }
  return '';
};

/** Loads till register context, preferring register_only init to avoid redundant 404s on legacy registers. */
export async function loadRegisterContext(
  registerId: string,
  signal?: AbortSignal,
): Promise<{
  readonly ctx: Record<string, unknown> | null;
  readonly init: Record<string, unknown> | null;
}> {
  let init: Record<string, unknown> | null = null;
  let initErr: unknown = null;
  try {
    init = await fetchPosInitData(registerId, 'register_only', signal);
  } catch (err) {
    initErr = err;
  }
  if (init && warehouseFromRegisterPayload(init)) return { ctx: null, init };
  try {
    const ctx = await resolvePosRegisterContext(registerId, signal);
    return { ctx, init };
  } catch (ctxErr) {
    if (init) return { ctx: null, init };
    throw (initErr ?? ctxErr) instanceof Error
      ? ((initErr ?? ctxErr) as Error)
      : new Error('Could not initialize register context.');
  }
}

/** The company's till staff: all of them, as an approver on a second page would never be offered. */
export async function fetchPosUsers(signal?: AbortSignal): Promise<readonly ErpRecord[]> {
  const res = await callErpFunction<unknown>('getPosUsers', { size: 500 }, signal);
  if (Array.isArray(res)) return res as ErpRecord[];
  const obj = asRecord(res);
  const users = obj?.['users'] ?? obj?.['items'] ?? obj?.['data'];
  return Array.isArray(users) ? (users as ErpRecord[]) : [];
}

/** What a till sign-in is limited to; an empty list is everywhere. */
export interface TillAccess {
  readonly pos_role?: string | undefined;
  readonly badge_id?: string | undefined;
  readonly allowed_warehouse_ids?: readonly string[] | undefined;
  readonly allowed_register_ids?: readonly string[] | undefined;
}

/** Gives somebody new (`full_name`), or already on the staff list (`employee_id`), a till sign-in. */
export function addTillStaff(
  person: ({ readonly full_name: string } | { readonly employee_id: string }) & {
    readonly pin: string;
  } & TillAccess,
): Promise<unknown> {
  return callErpFunction('createPosStaff', { ...person });
}

export function updateTillStaff(employeeId: string, access: TillAccess): Promise<unknown> {
  return callErpFunction('updatePosStaff', { employee_id: employeeId, ...access });
}

/** Takes the till sign-in away; the person stays on the staff list. */
export function removeTillStaff(employeeId: string): Promise<unknown> {
  return callErpFunction('removePosStaff', { employee_id: employeeId });
}

/** Sets a person's PIN, which also ends a lockout after wrong ones. */
export function setTillPin(employeeId: string, pin: string): Promise<unknown> {
  return callErpFunction('changeEmployeePIN', { employee_id: employeeId, new_pin: pin });
}

export async function listServerParkedOrders(
  registerId?: string,
  signal?: AbortSignal,
): Promise<readonly ErpRecord[]> {
  const page = await listEntities('ParkedOrder', {
    filter: {
      status: 'parked',
      ...(registerId ? { register_id: registerId } : {}),
    },
    sort: '-created_at',
    size: 25,
    fields: [
      'id',
      'name',
      'register_id',
      'session_id',
      'status',
      'total',
      'cart',
      'cart_discount',
      'order_context',
      'customer',
      'notes',
      'parked_at',
      'created_at',
    ],
    signal,
  });
  return page.items;
}

export async function createServerParkedOrder(input: {
  readonly id: string;
  readonly registerId: string;
  readonly sessionId: string;
  readonly name: string;
  readonly total: number;
  readonly cart: unknown;
  readonly cartDiscount?: unknown;
  /** The order's table, fired kitchen tickets, and coupon (`order_context`). */
  readonly orderContext?: unknown;
  readonly customer?: unknown;
  readonly notes?: string | undefined;
}): Promise<ErpRecord> {
  return createEntity('ParkedOrder', {
    id: input.id,
    register_id: input.registerId,
    session_id: input.sessionId,
    name: input.name,
    status: 'parked',
    total: input.total,
    cart: input.cart,
    ...(input.cartDiscount ? { cart_discount: input.cartDiscount } : {}),
    ...(input.orderContext ? { order_context: input.orderContext } : {}),
    ...(input.customer ? { customer: input.customer } : {}),
    ...(input.notes ? { notes: input.notes } : {}),
    parked_at: new Date().toISOString(),
  });
}

export async function markServerParkedOrderRecalled(
  id: string,
  registerId: string,
  expectedUpdatedAt: string,
): Promise<ErpRecord> {
  return updateEntity(
    'ParkedOrder',
    id,
    {
      status: 'retrieved',
      recalled_by_register_id: registerId,
      retrieved_at: new Date().toISOString(),
    },
    expectedUpdatedAt,
  );
}

export async function getServerParkedOrder(id: string): Promise<ErpRecord> {
  return getEntity('ParkedOrder', id);
}

export async function deleteServerParkedOrder(
  id: string,
  expectedUpdatedAt: string,
): Promise<void> {
  const row = await updateEntity('ParkedOrder', id, { status: 'voided' }, expectedUpdatedAt);
  if (row['id'] !== id || row['status'] !== 'voided')
    throw new Error('The server did not confirm the discard. The saved cart is kept.');
}

export interface QuickCustomerInput {
  readonly fullName: string;
  readonly phone?: string | undefined;
  readonly email?: string | undefined;
  readonly taxExempt?: boolean | undefined;
  readonly wantsOffers?: boolean | undefined;
}

/** Creates a Customer inline from the till so cashiers can attach/earn loyalty in one step. */
export async function createQuickCustomer(input: QuickCustomerInput): Promise<ErpRecord> {
  const fullName = input.fullName.trim();
  if (!fullName) throw new Error('Customer name is required.');
  return createEntity('Customer', {
    full_name: fullName,
    customer_type: 'individual',
    ...(input.phone?.trim() ? { phone: input.phone.trim() } : {}),
    ...(input.email?.trim() ? { email: input.email.trim() } : {}),
    ...(input.taxExempt ? { tax_exempt: true } : {}),
    ...(input.wantsOffers ? { consent_marketing: true } : {}),
  });
}

/**
 * One product's on-hand counts in a warehouse; `total` is undefined when it
 * keeps none there. A bundle keeps none anywhere: its counts are how many its
 * parts are enough for.
 */
export interface ProductStock {
  /** Its own stock and that of its variants together. */
  readonly total: number | undefined;
  readonly variants: Readonly<Record<string, number>>;
  readonly bundle?: boolean | undefined;
}

/**
 * On-hand counts of these products in a warehouse, one answer per product. A
 * list with more rows than one read may return is asked for in halves; a
 * product that still does not fit is left out rather than half counted.
 */
export async function fetchRegisterStockLevels(
  warehouseId: string,
  productIds: readonly string[],
  signal: AbortSignal,
): Promise<ReadonlyMap<string, ProductStock>> {
  if (productIds.length === 0) return new Map();
  const page = await loadPages(
    'StockLevel',
    {
      filter: {
        ...(warehouseId ? { warehouse_id: warehouseId } : {}),
        product_id: { $in: productIds },
      },
      fields: ['id', 'product_id', 'product_variant_id', 'quantity_on_hand'],
    },
    signal,
  );
  if (page.capped) {
    if (productIds.length === 1) return new Map();
    const half = Math.ceil(productIds.length / 2);
    const [first, second] = await Promise.all([
      fetchRegisterStockLevels(warehouseId, productIds.slice(0, half), signal),
      fetchRegisterStockLevels(warehouseId, productIds.slice(half), signal),
    ]);
    return new Map([...first, ...second]);
  }
  const found = new Map(
    productIds.map((id) => [
      id,
      {
        total: undefined as number | undefined,
        variants: {} as Record<string, number>,
        bundle: false,
      },
    ]),
  );
  for (const row of page.rows) {
    const qty = Number(row['quantity_on_hand']);
    const stock = found.get(String(row['product_id'] ?? ''));
    if (!stock || !Number.isFinite(qty)) continue;
    stock.total = (stock.total ?? 0) + qty;
    const variantId = row['product_variant_id'];
    if (typeof variantId === 'string' && variantId)
      stock.variants[variantId] = (stock.variants[variantId] ?? 0) + qty;
  }
  const unstocked = productIds.filter((id) => !found.get(id)?.total);
  if (warehouseId) {
    for (const row of await bundleSupply(warehouseId, unstocked, signal)) {
      const stock = found.get(row.product_id);
      if (!stock) continue;
      if (!stock.bundle) Object.assign(stock, { total: undefined, variants: {}, bundle: true });
      const count = measuredUnit(row.unit_of_measure) ? row.available : Math.floor(row.available);
      if (row.variant_id) stock.variants[row.variant_id] = count;
      else if (!row.problem) stock.total = count;
    }
  }
  for (const stock of found.values())
    if (stock.bundle) stock.total ??= Math.max(0, ...Object.values(stock.variants));
  return found;
}

interface SupplyRow {
  readonly product_id: string;
  readonly variant_id: string;
  readonly bundle: boolean;
  readonly unit_of_measure: string;
  readonly available: number;
  readonly problem: string;
}

/** How many of these products can be sold from their parts; those that are not bundles are left out. */
async function bundleSupply(
  warehouseId: string,
  productIds: readonly string[],
  signal: AbortSignal,
): Promise<readonly SupplyRow[]> {
  if (productIds.length === 0) return [];
  const found = await callErpFunction<{ readonly items?: readonly SupplyRow[] | null } | null>(
    'getProductSupply',
    { warehouse_id: warehouseId, product_ids: productIds },
    signal,
  ).catch(() => null);
  return (found?.items ?? []).filter((row) => row.bundle);
}
