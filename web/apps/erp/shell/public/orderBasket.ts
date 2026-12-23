import type { MenuGroup, MenuItem, OnlineOrderType, OrderPage, QuoteLine } from './orderApi';

/** The server takes no more of one thing, and no more different things, in one order. */
export const MAX_QUANTITY = 50;
export const MAX_LINES = 40;

export interface BasketLine extends QuoteLine {
  readonly key: string;
}

export interface Basket {
  readonly lines: readonly BasketLine[];
  readonly orderType: OnlineOrderType;
  /**
   * One per order, kept until it is known to be made: sent again after a lost
   * answer, or after the page was reloaded, it is the same order.
   */
  readonly requestId: string;
}

export function groupsOf(page: OrderPage, item: MenuItem): readonly MenuGroup[] {
  const ids = new Set(item.group_ids ?? []);
  return page.groups.filter((group) => ids.has(group.id));
}

/** What one of `item` costs with these choices, for display: the server prices the order. */
export function unitPrice(
  page: OrderPage,
  item: MenuItem,
  choice: Pick<QuoteLine, 'variant_id' | 'option_ids'>,
): number {
  const base = item.variants?.find((v) => v.id === choice.variant_id)?.price ?? item.price;
  return groupsOf(page, item)
    .flatMap((group) => group.options)
    .filter((option) => choice.option_ids.includes(option.id))
    .reduce((sum, option) => sum + option.price, base);
}

/** The first thing still to choose for `item`, or "". */
export function choiceProblem(
  page: OrderPage,
  item: MenuItem,
  choice: Pick<QuoteLine, 'variant_id' | 'option_ids'>,
): string {
  if (item.variants?.length && !item.variants.some((v) => v.id === choice.variant_id))
    return 'Choose which one you want.';
  for (const group of groupsOf(page, item)) {
    const picked = group.options.filter((o) => choice.option_ids.includes(o.id)).length;
    if (picked < group.min) return `Choose at least ${group.min} of ${group.name}.`;
    if (group.max > 0 && picked > group.max) return `Choose at most ${group.max} of ${group.name}.`;
  }
  return '';
}

/** Ticks or unticks an option. In a group of one, another choice takes the place of the last. */
export function toggleOption(
  chosen: readonly string[],
  group: MenuGroup,
  id: string,
): readonly string[] {
  if (chosen.includes(id)) return chosen.filter((other) => other !== id);
  const rest =
    group.max === 1 ? chosen.filter((other) => !group.options.some((o) => o.id === other)) : chosen;
  return [...rest, id];
}

export function lineKey(line: QuoteLine): string {
  return [line.product_id, line.variant_id, [...line.option_ids].sort().join(','), line.note].join(
    '|',
  );
}

/** Adds to the line that is the same in every way, else as a new one. */
export function addLine(lines: readonly BasketLine[], line: QuoteLine): readonly BasketLine[] {
  const key = lineKey(line);
  return lines.some((l) => l.key === key)
    ? lines.map((l) =>
        l.key === key ? { ...l, quantity: Math.min(MAX_QUANTITY, l.quantity + line.quantity) } : l,
      )
    : [...lines, { ...line, key }];
}

export function setQuantity(
  lines: readonly BasketLine[],
  key: string,
  quantity: number,
): readonly BasketLine[] {
  return quantity <= 0
    ? lines.filter((l) => l.key !== key)
    : lines.map((l) => (l.key === key ? { ...l, quantity: Math.min(MAX_QUANTITY, quantity) } : l));
}

/** The lines the menu still has, with the choices it still offers. */
export function onTheMenu(page: OrderPage, lines: readonly BasketLine[]): readonly BasketLine[] {
  return lines.filter((line) => {
    const item = page.items.find((i) => i.id === line.product_id);
    if (!item || item.sold_out) return false;
    const offered = new Set(groupsOf(page, item).flatMap((g) => g.options.map((o) => o.id)));
    return (
      choiceProblem(page, item, line) === '' &&
      (line.variant_id === '' || !!item.variants?.length) &&
      line.option_ids.every((id) => offered.has(id))
    );
  });
}

const storageKey = (link: string) => `erp-order:${link}`;
const list = (value: unknown): readonly unknown[] => (Array.isArray(value) ? value : []);
const text = (value: unknown) => (typeof value === 'string' ? value : '');

/** The guest's link to the order is made from this, so it has to be hard to guess. */
const newRequestId = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(24)), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('');

export function newBasket(orderType: OnlineOrderType): Basket {
  return { lines: [], orderType, requestId: newRequestId() };
}

/** The basket this tab was filling, or null; junk is dropped, never thrown. */
export function readBasket(link: string): Basket | null {
  try {
    const row = JSON.parse(sessionStorage.getItem(storageKey(link)) ?? 'null') as Record<
      string,
      unknown
    > | null;
    const requestId = text(row?.['requestId']);
    if (!row || requestId.length < 32) return null;
    const lines = list(row['lines']).flatMap((raw): BasketLine[] => {
      const l = (raw ?? {}) as Record<string, unknown>;
      const quantity = Number(l['quantity']);
      const line: QuoteLine = {
        product_id: text(l['product_id']),
        variant_id: text(l['variant_id']),
        quantity,
        option_ids: list(l['option_ids']).map(text).filter(Boolean),
        note: text(l['note']),
      };
      return line.product_id && Number.isInteger(quantity) && quantity > 0
        ? [{ ...line, key: lineKey(line) }]
        : [];
    });
    return {
      lines,
      orderType: row['orderType'] === 'delivery' ? 'delivery' : 'takeaway',
      requestId,
    };
  } catch {
    return null;
  }
}

/** Keeps the basket for a reload; null forgets it. A full or blocked store only loses that. */
export function keepBasket(link: string, basket: Basket | null): void {
  try {
    if (basket) sessionStorage.setItem(storageKey(link), JSON.stringify(basket));
    else sessionStorage.removeItem(storageKey(link));
  } catch {
    /* The order in hand is untouched. */
  }
}
