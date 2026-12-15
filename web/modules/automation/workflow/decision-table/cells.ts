/**
 * How the text typed in a value cell is read. The rule engine compares values
 * exactly, so the kind matters: `15` is a number and never equals the text
 * "15". A cell reads as a number, `true`, `false` or `null` when it is one,
 * and as text otherwise; text in double quotes is taken as typed, which is how
 * a cell holds empty text (`""`), text with outer spaces, or text that would
 * read as one of the others (`"15"`).
 */

export const NUMBER_TEXT = /^-?\d+(\.\d+)?$/;

/**
 * The most digits a number cell may have, not counting zeros in front. Up to
 * here the rule engine and the preview read the same number; a longer one
 * loses its last digits in the preview and, far enough, is no number to the
 * engine at all, so its row would never match.
 */
export const MAX_NUMBER_DIGITS = 15;

/** Whether the number typed in a cell is one the engine and the preview both keep exactly. */
export const isExactNumber = (number: string) =>
  number.replace(/^-?0*/, '').replace('.', '').length <= MAX_NUMBER_DIGITS;

/**
 * An output cell that starts with `=` holds a formula of the rule engine
 * (`= amount * 0.02`), stored as typed after the sign and never read here.
 * Text that starts with `=` goes in double quotes.
 */
export const isFormula = (raw: string) => raw.trimStart().startsWith('=');

export const formulaOf = (raw: string) => raw.trimStart().slice(1);

export const formulaText = (source: string) => `=${source}`;

export const isQuoted = (text: string) =>
  text.length >= 2 && text.startsWith('"') && text.endsWith('"');

export const unquoted = (text: string) => (isQuoted(text) ? text.slice(1, -1) : text);

/** The value a cell's text stands for. A blank cell is the caller's to treat as unset. */
export function cellValue(raw: string): string | number | boolean | null {
  const text = raw.trim();
  if (text === 'true') return true;
  if (text === 'false') return false;
  if (text === 'null') return null;
  return NUMBER_TEXT.test(text) ? Number(text) : unquoted(text);
}

/** The cell text that reads back as `value`. */
export function cellText(value: unknown): string {
  if (typeof value !== 'string') {
    return value !== null && typeof value === 'object' ? JSON.stringify(value) : String(value);
  }
  const plain = value !== '' && cellValue(value) === value && !value.startsWith('=');
  return plain ? value : `"${value}"`;
}

/** The text of a `contains` cell, which is always text: `15` is the text "15". */
export const searchText = (value: string) =>
  value !== '' && value === value.trim() && !isQuoted(value) ? value : `"${value}"`;

/** An item's text inside a comma-separated list cell: quoted when it holds a comma. */
export const listItem = (text: string) =>
  text.includes(',') && !isQuoted(text) ? `"${text}"` : text;

export const listText = (values: readonly unknown[]) =>
  values.map((value) => listItem(cellText(value))).join(', ');

/** The items of a list cell, split at the commas outside double quotes; blanks are dropped. */
export function splitList(raw: string): string[] {
  const items: string[] = [];
  let rest = raw;
  while (rest.trim() !== '') {
    const match = /^\s*(".*?")\s*(?:,|$)/s.exec(rest) ?? /^([^,]*)(?:,|$)/s.exec(rest);
    if (!match) break;
    const item = (match[1] ?? '').trim();
    if (item !== '') items.push(item);
    rest = rest.slice(match[0].length);
  }
  return items;
}
