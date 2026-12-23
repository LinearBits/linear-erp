import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import type { OrderType } from './tableService';

export type KitchenCourse = 'drinks' | 'starter' | 'main' | 'dessert' | 'other';
export type KitchenTicketStatus = 'new' | 'in_prep' | 'ready' | 'served' | 'cancelled';

export interface PosModifierOption {
  readonly id: string;
  readonly group_id: string;
  readonly name: string;
  readonly price_delta: number;
}

export interface PosModifierGroup {
  readonly id: string;
  readonly name: string;
  readonly selection_mode: 'single' | 'multiple';
  readonly required: boolean;
  readonly min_select: number;
  readonly max_select: number | null;
  readonly product_ids: readonly string[];
  readonly category_ids: readonly string[];
}

export interface KitchenTicketItemRecord {
  readonly id: string;
  readonly product_id: string;
  readonly variant_id?: string | undefined;
  readonly product_name: string;
  readonly quantity: number;
  readonly seat_number: number;
  readonly course: KitchenCourse;
  readonly modifiers: readonly {
    readonly id: string;
    readonly name: string;
    readonly price_delta?: number;
  }[];
  readonly kitchen_notes: string;
  readonly status: KitchenTicketStatus;
}

export interface KitchenTicketRecord {
  readonly id: string;
  readonly ticket_number: string;
  readonly register_id?: string | undefined;
  readonly session_id?: string | undefined;
  readonly table_layout_id?: string | undefined;
  readonly table_label: string;
  readonly order_type?: OrderType | null | undefined;
  readonly guest_count: number;
  readonly course: KitchenCourse;
  readonly status: KitchenTicketStatus;
  readonly station: string;
  readonly notes: string;
  readonly fired_by_name: string;
  readonly fired_at: string;
  readonly items: readonly KitchenTicketItemRecord[];
}

export interface TableCheckSummary {
  readonly table_layout_id: string;
  readonly table_label: string;
  readonly guest_count: number;
  readonly ticket_count: number;
  readonly item_count: number;
  readonly oldest_fired_at: string;
}

export interface SeatSplitResult {
  readonly seat_number: number;
  readonly item_count: number;
  readonly subtotal: number;
  readonly tax: number;
  readonly total: number;
}

export interface SplitCheckResponse {
  readonly mode: 'by_seat' | 'even';
  readonly currency: string;
  readonly total: number;
  readonly seats: readonly SeatSplitResult[];
}

/** Fails when the server does not answer, so a till that lost its connection keeps the last answer. */
export async function fetchPosHospitalityEnabled(signal?: AbortSignal): Promise<boolean> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getPosFeatureSwitches',
    {},
    signal,
  );
  return res?.['hospitality_mode'] === true;
}

export async function listModifierCatalog(signal?: AbortSignal): Promise<{
  readonly groups: readonly PosModifierGroup[];
  readonly options: readonly PosModifierOption[];
}> {
  const [groupsPage, optsPage] = await Promise.all([
    listEntities('POSModifierGroup', {
      filter: { is_active: true },
      sort: 'display_order',
      size: 100,
      signal,
    }).catch(() => ({ items: [] as readonly ErpRecord[] })),
    listEntities('POSModifierOption', {
      filter: { is_active: true },
      sort: 'display_order',
      size: 200,
      signal,
    }).catch(() => ({ items: [] as readonly ErpRecord[] })),
  ]);
  const groups: PosModifierGroup[] = groupsPage.items.map((g) => ({
    id: String(g.id ?? ''),
    name: String(g['name'] ?? ''),
    selection_mode: g['selection_mode'] === 'single' ? 'single' : 'multiple',
    required: g['required'] === true,
    min_select: Math.max(0, Math.floor(Number(g['min_select']) || 0)),
    max_select:
      typeof g['max_select'] === 'number' && Number.isFinite(g['max_select'])
        ? Math.max(0, Math.floor(g['max_select']))
        : null,
    product_ids: Array.isArray(g['product_ids']) ? (g['product_ids'] as unknown[]).map(String) : [],
    category_ids: Array.isArray(g['category_ids'])
      ? (g['category_ids'] as unknown[]).map(String)
      : [],
  }));
  const options: PosModifierOption[] = optsPage.items.map((o) => ({
    id: String(o.id ?? ''),
    group_id: String(o['group_id'] ?? ''),
    name: String(o['name'] ?? ''),
    price_delta: Number(o['price_delta']) || 0,
  }));
  return { groups, options };
}

export async function fireKitchenTicket(input: {
  readonly registerId?: string | undefined;
  readonly sessionId?: string | undefined;
  readonly tableLayoutId?: string | undefined;
  readonly tableLabel?: string | undefined;
  readonly guestCount?: number | undefined;
  readonly course?: KitchenCourse | undefined;
  readonly station?: string | undefined;
  readonly orderType?: OrderType | undefined;
  readonly notes?: string | undefined;
  readonly firedByName?: string | undefined;
  readonly items: readonly {
    readonly product_id: string;
    readonly variant_id?: string | undefined;
    readonly product_name: string;
    readonly quantity: number;
    readonly seat_number?: number | undefined;
    readonly course?: KitchenCourse | undefined;
    readonly modifiers?: readonly {
      readonly id: string;
      readonly name: string;
      readonly price_delta?: number;
    }[];
    readonly kitchen_notes?: string | undefined;
  }[];
}): Promise<{ readonly ticket: ErpRecord; readonly items: readonly ErpRecord[] }> {
  const res = await callErpFunction<{ ticket?: ErpRecord; items?: ErpRecord[] } | null>(
    'fireKitchenTicket',
    {
      ...(input.registerId ? { register_id: input.registerId } : {}),
      ...(input.sessionId ? { session_id: input.sessionId } : {}),
      ...(input.tableLayoutId ? { table_layout_id: input.tableLayoutId } : {}),
      ...(input.tableLabel ? { table_label: input.tableLabel } : {}),
      ...(input.guestCount ? { guest_count: input.guestCount } : {}),
      ...(input.course ? { course: input.course } : {}),
      ...(input.station ? { station: input.station } : {}),
      ...(input.orderType ? { order_type: input.orderType } : {}),
      ...(input.notes ? { notes: input.notes } : {}),
      ...(input.firedByName ? { fired_by_name: input.firedByName } : {}),
      items: input.items,
    },
  );
  if (!res?.ticket) throw new Error('Kitchen ticket was not created.');
  return { ticket: res.ticket, items: res.items ?? [] };
}

export async function updateKitchenTicketStatus(
  ticketId: string,
  status: KitchenTicketStatus,
): Promise<void> {
  await callErpFunction('updateKitchenTicketStatus', { ticket_id: ticketId, status });
}

export async function bumpKitchenTicket(ticketId: string, complete = false): Promise<void> {
  await callErpFunction('bumpKitchenTicket', { ticket_id: ticketId, complete });
}

export async function recallKitchenTicket(ticketId: string): Promise<void> {
  await callErpFunction('recallKitchenTicket', { ticket_id: ticketId });
}

/** What paying a hospitality order closes: its fired tickets and its table's check. */
export interface KitchenSettlement {
  readonly ticketIds?: readonly string[] | undefined;
  readonly tableLayoutId?: string | undefined;
  readonly tableLabel?: string | undefined;
}

export async function settleKitchenTickets(
  input: KitchenSettlement & {
    readonly saleId: string;
    readonly markServed?: boolean | undefined;
  },
): Promise<{ readonly settled_count: number; readonly ticket_ids: readonly string[] }> {
  const res = await callErpFunction<{ settled_count?: number; ticket_ids?: string[] } | null>(
    'settleKitchenTickets',
    {
      sale_id: input.saleId,
      ...(input.ticketIds && input.ticketIds.length > 0 ? { ticket_ids: input.ticketIds } : {}),
      ...(input.tableLayoutId ? { table_layout_id: input.tableLayoutId } : {}),
      ...(input.tableLabel ? { table_label: input.tableLabel } : {}),
      ...(input.markServed !== undefined ? { mark_served: input.markServed } : {}),
    },
  );
  return {
    settled_count: Number(res?.settled_count) || 0,
    ticket_ids: Array.isArray(res?.ticket_ids) ? res.ticket_ids : [],
  };
}

export async function getActiveKitchenTickets(
  input: {
    readonly station?: string | undefined;
    readonly includeServed?: boolean | undefined;
  } = {},
  signal?: AbortSignal,
): Promise<readonly KitchenTicketRecord[]> {
  const res = await callErpFunction<{ tickets?: KitchenTicketRecord[] } | null>(
    'getActiveKitchenTickets',
    {
      ...(input.station ? { station: input.station } : {}),
      ...(input.includeServed ? { include_served: true } : {}),
    },
    signal,
  );
  return Array.isArray(res?.tickets) ? res.tickets : [];
}

export async function listTableChecks(signal?: AbortSignal): Promise<readonly TableCheckSummary[]> {
  const res = await callErpFunction<{ checks?: TableCheckSummary[] } | null>(
    'listTableChecks',
    {},
    signal,
  );
  return Array.isArray(res?.checks) ? res.checks : [];
}

export async function splitCheckBySeat(
  input: {
    readonly currency: string;
    readonly mode: 'by_seat' | 'even';
    readonly seats?: number | undefined;
    readonly pricesIncludeTax?: boolean | undefined;
    readonly items: readonly {
      readonly name: string;
      readonly quantity: number;
      readonly unit_price: number;
      readonly tax_rate?: number | undefined;
      readonly seat_number?: number | undefined;
    }[];
  },
  signal?: AbortSignal,
): Promise<SplitCheckResponse> {
  const res = await callErpFunction<SplitCheckResponse | null>(
    'splitCheckBySeat',
    {
      currency: input.currency,
      mode: input.mode,
      ...(input.seats ? { seats: input.seats } : {}),
      prices_include_tax: input.pricesIncludeTax === true,
      items: input.items,
    },
    signal,
  );
  if (!res || !Array.isArray(res.seats)) {
    throw new Error('Could not calculate split check.');
  }
  return res;
}
