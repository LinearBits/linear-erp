import { useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { unfiredLines, type CartLine } from '../lib/cart';
import { errorText } from '../lib/errors';
import { kitchenTicketPrint, printKitchenTicket } from '../lib/hardware/kitchenTicket';
import { isLikelyOfflineError } from '../lib/offlineQueue';
import type { ParkedTable } from '../lib/parked';
import {
  fireKitchenTicket,
  settleKitchenTickets,
  type KitchenSettlement,
} from '../lib/posHospitalityApi';
import {
  orderTypeLabel,
  readTableService,
  serviceChargeOn,
  type OrderType,
} from '../lib/tableService';

export const KITCHEN_STATIONS = [
  { value: 'kitchen', label: 'Kitchen' },
  { value: 'grill', label: 'Grill' },
  { value: 'bar', label: 'Bar' },
  { value: 'pastry', label: 'Pastry' },
] as const;

export type KitchenStation = (typeof KITCHEN_STATIONS)[number]['value'];

function refreshKitchen() {
  invalidateErpResources('pos:kds:');
  invalidateErpResources('pos:hospitality-floor');
}

/**
 * The hospitality side of the sale in hand: its table and order type, the
 * station it fires to, and the kitchen tickets fired so far. Firing sends only
 * what the kitchen has not seen and prints it when the station has a printer;
 * paying the sale settles its tickets and closes the table's check.
 */
export function useKitchenOrder({
  enabled = false,
  session,
  registerId,
  lines,
  onFired,
}: {
  /** The till serves tables: only then has a sale an order type and a service charge. */
  readonly enabled?: boolean | undefined;
  readonly session: ErpRecord | null;
  readonly registerId: string;
  readonly lines: readonly CartLine[];
  /** The quantities a ticket carried, by line key (`markFired`). */
  readonly onFired: (sent: ReadonlyMap<string, number>) => void;
}) {
  const toast = useToast();
  const [table, setTable] = useState<ParkedTable | null>(null);
  const [station, setStation] = useState<KitchenStation>('kitchen');
  const [ticketIds, setTicketIds] = useState<readonly string[]>([]);
  const [firing, setFiring] = useState(false);
  /** Bumped when the order in hand changes, so a ticket still on its way is not pinned on the next one. */
  const order = useRef(0);
  const [chosenType, setChosenType] = useState<OrderType | null>(null);
  const service = useErpResource(
    enabled && registerId ? `pos:table-service:${registerId}` : null,
    (signal) => readTableService(registerId, signal),
  );
  const orderType: OrderType | undefined = enabled
    ? (chosenType ?? (table ? 'dine_in' : 'takeaway'))
    : undefined;
  const pending = unfiredLines(lines);
  /** What paying this order closes; nothing for a sale with no table and nothing fired. */
  const settlement: KitchenSettlement | undefined =
    ticketIds.length === 0 && !table
      ? undefined
      : { ticketIds, tableLayoutId: table?.id, tableLabel: table?.label };

  const print = async (ticket: ErpRecord, items: readonly ErpRecord[], number: string) => {
    try {
      const setup = service.data ?? (await readTableService(registerId));
      await printKitchenTicket(kitchenTicketPrint(ticket, items), setup);
    } catch (err) {
      toast.push(
        `The kitchen display has ticket ${number}, but it did not print: ${errorText(err, 'the printer did not answer')}. Print it again from Kitchen display.`,
        'warn',
      );
    }
  };

  const fire = async () => {
    if (!session || lines.length === 0 || firing) return;
    if (pending.length === 0) {
      toast.push('All cart items have already been fired to the kitchen.', 'info');
      return;
    }
    const firedFor = order.current;
    setFiring(true);
    try {
      const res = await fireKitchenTicket({
        registerId,
        sessionId: String(session.id ?? ''),
        tableLayoutId: table?.id,
        tableLabel: table?.label || orderTypeLabel(orderType ?? 'takeaway'),
        ...(orderType ? { orderType } : {}),
        guestCount: table?.guestCount ?? 1,
        course: pending[0]?.line.course ?? 'main',
        station,
        firedByName: String(session['cashier_name'] ?? ''),
        items: pending.map(({ line, quantity }) => ({
          product_id: line.productId,
          variant_id: line.variantId,
          product_name: line.name,
          quantity,
          seat_number: line.seatNumber ?? 1,
          course: line.course ?? 'main',
          modifiers: (line.modifiers ?? []).map((m) => ({
            id: m.id,
            name: m.name,
            price_delta: m.priceDelta,
          })),
          kitchen_notes: line.kitchenNotes ?? line.note,
        })),
      });
      refreshKitchen();
      const number = String(res.ticket['ticket_number'] ?? '');
      toast.push(`Sent to ${station}${number ? ` · ${number}` : ''}`, 'success');
      if (enabled) void print(res.ticket, res.items, number);
      if (firedFor !== order.current) return;
      const ticketId = String(res.ticket.id ?? '');
      if (ticketId) setTicketIds((ids) => (ids.includes(ticketId) ? ids : [...ids, ticketId]));
      onFired(new Map(pending.map(({ line, quantity }) => [line.key, quantity])));
    } catch (err) {
      toast.push(
        isLikelyOfflineError(err)
          ? 'Kitchen tickets need a connection. Tell the kitchen yourself, or send it again once the till is back online.'
          : errorText(err, 'Could not send ticket to kitchen.'),
        'error',
      );
    } finally {
      setFiring(false);
    }
  };

  /** Links the order's tickets to the booked sale and frees its table. */
  const settle = (saleId: string) => {
    if (!settlement) return;
    void settleKitchenTickets({ ...settlement, saleId })
      .catch((err: unknown) =>
        toast.push(
          `The sale is booked, but its kitchen tickets were not closed (${errorText(err, 'no reply')}). Ring or cancel what is missing, or mark them served on the kitchen display.`,
          'warn',
        ),
      )
      .finally(refreshKitchen);
  };

  /** The order in hand becomes this one: a resumed cart's, or none for a new sale. */
  const restore = (
    next: {
      readonly table?: ParkedTable | null | undefined;
      readonly ticketIds?: readonly string[] | undefined;
      readonly orderType?: OrderType | undefined;
    } = {},
  ) => {
    order.current += 1;
    setTable(next.table ?? null);
    setChosenType(next.orderType ?? null);
    setTicketIds(next.ticketIds ?? []);
  };

  return {
    table,
    /** Puts the order on a table, or takes it off: it is then dine in, or takeaway. */
    setTable: (next: ParkedTable | null) => {
      setTable(next);
      setChosenType(null);
    },
    orderType,
    setOrderType: setChosenType,
    /** What this order's type adds to the bill, or null for nothing. */
    serviceCharge: serviceChargeOn(service.data, orderType),
    reloadService: service.reload,
    station,
    setStation,
    ticketIds,
    firing,
    /** Lines (and quantities) the kitchen has not been sent yet. */
    pending,
    /** For a sale that is booked later (rung offline): what to settle once it is. */
    settlement,
    fire,
    settle,
    restore,
  };
}
