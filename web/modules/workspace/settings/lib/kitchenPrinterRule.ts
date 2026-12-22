/**
 * Where a kitchen station's tickets print (`kitchen_printer_*`): nowhere, on
 * the printer connected to the till, or on a printer on the shop's network.
 * The form keeps the choice and the address in one text (`network:192.168.1.60`),
 * so a network printer whose address is still blank is not read as none.
 */

export type PrinterPlace = 'none' | 'till' | 'network';

const TILL = 'till';
const NETWORK = 'network:';

export const PRINTER_PLACES: readonly { readonly value: PrinterPlace; readonly label: string }[] = [
  { value: 'none', label: 'Does not print' },
  { value: 'till', label: 'The till’s own printer' },
  { value: 'network', label: 'A network printer' },
];

/** The stored value as form text. */
export function printerInput(value: string): string {
  return value === '' || value === TILL ? value : `${NETWORK}${value}`;
}

export function printerChoice(input: string): {
  readonly place: PrinterPlace;
  readonly address: string;
} {
  if (input.startsWith(NETWORK)) return { place: 'network', address: input.slice(NETWORK.length) };
  return { place: input === TILL ? 'till' : 'none', address: '' };
}

export function choosePrinter(place: PrinterPlace, address = ''): string {
  if (place === 'network') return `${NETWORK}${address}`;
  return place === 'till' ? TILL : '';
}

/** Form text as the value to save, or what is wrong with the address (`kitchenPrinter`). */
export function printerRule(
  label: string,
  input: string,
): { readonly value: string } | { readonly error: string } {
  const { place, address } = printerChoice(input);
  if (place !== 'network') return { value: choosePrinter(place) };
  const typed = address.trim();
  const parts = /^([^\s:/\\@?#[\]]+)(?::(\d+))?$/.exec(typed);
  if (!parts || typed.length > 120) {
    return { error: `${label}: enter the printer’s address, such as 192.168.1.60.` };
  }
  const port = parts[2] === undefined ? undefined : Number(parts[2]);
  if (port !== undefined && (port < 9100 || port > 9109)) {
    return { error: `${label}: a printer’s port is between 9100 and 9109. Most use 9100.` };
  }
  return { value: typed.toLowerCase() === TILL ? TILL : typed };
}
