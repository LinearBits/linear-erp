import { formatTime } from '@erp/kit/format';
import { orderTypeLabel, type TableService } from '../tableService';
import { DOTS_PER_COLUMN, EscPosBuilder } from './escpos';
import { sendToShopPrinter } from './network';
import { printerManager } from './printerManager';
import type { RasterRenderer } from './raster';

/**
 * The paper ticket a kitchen station cooks from: what to make and for whom,
 * with no prices, in type large enough to read from the pass.
 */
export interface KitchenTicketPrint {
  readonly number: string;
  readonly station: string;
  readonly orderType: string;
  readonly table: string;
  readonly guests: number;
  readonly firedAt: string;
  readonly firedBy: string;
  readonly notes: string;
  readonly items: readonly {
    readonly name: string;
    readonly quantity: number;
    readonly seat: number;
    readonly course: string;
    readonly modifiers: readonly string[];
    readonly notes: string;
  }[];
}

type Row = Readonly<Record<string, unknown>>;

const text = (raw: unknown) => (raw == null ? '' : String(raw).trim());

const rows = (raw: unknown): readonly Row[] => {
  let list = raw;
  if (typeof raw === 'string') {
    try {
      list = JSON.parse(raw) as unknown;
    } catch {
      return [];
    }
  }
  return Array.isArray(list) ? list.filter((r): r is Row => !!r && typeof r === 'object') : [];
};

/** The ticket as `fireKitchenTicket` or the kitchen display's queue gives it. */
export function kitchenTicketPrint(ticket: object, items: readonly object[]): KitchenTicketPrint {
  const row = ticket as Row;
  return {
    number: text(row['ticket_number']),
    station: text(row['station']) || 'kitchen',
    orderType: orderTypeLabel(row['order_type']),
    table: text(row['table_label']),
    guests: Number(row['guest_count']) || 0,
    firedAt: text(row['fired_at']),
    firedBy: text(row['fired_by_name']),
    notes: text(row['notes']),
    items: (items as readonly Row[]).map((item) => ({
      name: text(item['product_name']) || 'Item',
      quantity: Number(item['quantity']) || 0,
      seat: Number(item['seat_number']) || 1,
      course: text(item['course']),
      modifiers: rows(item['modifiers'])
        .map((m) => text(m['name']))
        .filter(Boolean),
      notes: text(item['kitchen_notes']),
    })),
  };
}

const capital = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

export function buildKitchenTicket(
  ticket: KitchenTicketPrint,
  options: {
    readonly columns: 32 | 48;
    /** Printed before: the kitchen must not cook it twice. */
    readonly copy?: boolean | undefined;
    readonly raster?: RasterRenderer | null | undefined;
  },
): Uint8Array {
  const { columns, copy = false } = options;
  const b = new EscPosBuilder({ dots: columns * DOTS_PER_COLUMN, raster: options.raster });
  b.align('center').bold();
  if (copy) b.line('*** COPY ***');
  b.size('double').line(ticket.station.toUpperCase());
  if (ticket.number) b.line(ticket.number);
  // A counter order's ticket is labelled with its order type, so it is said once.
  const heading = [...new Set([ticket.orderType, ticket.table].filter(Boolean))].join(' - ');
  b.size('double-height');
  if (heading) b.line(heading);
  b.size('normal').bold(false);
  if (ticket.guests > 1) b.line(`${ticket.guests} guests`);
  b.align('left').separator('-', columns);
  b.twoColumns(ticket.firedAt ? formatTime(ticket.firedAt) : '', ticket.firedBy, columns);
  b.separator('-', columns);
  const seated = ticket.items.some((item) => item.seat > 1);
  const courses = new Set(ticket.items.map((item) => item.course)).size > 1;
  for (const item of ticket.items) {
    b.size('double-height').bold().line(`${item.quantity} x ${item.name}`);
    b.size('normal').bold(false);
    const place = [
      seated ? `Seat ${item.seat}` : '',
      courses && item.course ? capital(item.course) : '',
    ].filter(Boolean);
    if (place.length > 0) b.line(`  ${place.join(' - ')}`);
    for (const modifier of item.modifiers) b.line(`  + ${modifier}`);
    if (item.notes) b.bold().line(`  ! ${item.notes}`).bold(false);
  }
  b.separator('-', columns);
  if (ticket.notes) b.bold().line(ticket.notes).bold(false);
  return b.cut().build();
}

/** The printer connected to the till itself (`kitchen_printer_*` = "till"). */
const TILL_PRINTER = 'till';

/**
 * Prints a ticket on its station's printer. Resolves false for a station that
 * has none, whose tickets are only on the kitchen display. A copy asked for
 * there falls back to the printer of the device in hand.
 */
export async function printKitchenTicket(
  ticket: KitchenTicketPrint,
  service: TableService,
  { copy = false }: { readonly copy?: boolean } = {},
): Promise<boolean> {
  const printer = service.kitchenPrinters[ticket.station] ?? (copy ? TILL_PRINTER : '');
  if (!printer) return false;
  if (printer !== TILL_PRINTER) {
    await sendToShopPrinter(
      printer,
      buildKitchenTicket(ticket, { columns: service.kitchenColumns, copy }),
    );
    return true;
  }
  if (!(await printerManager.reconnectSaved())) {
    throw new Error('no receipt printer is connected to this device');
  }
  const columns = printerManager.paperColumns() === 32 ? 32 : 48;
  await printerManager.sendRaw(buildKitchenTicket(ticket, { columns, copy }));
  return true;
}
