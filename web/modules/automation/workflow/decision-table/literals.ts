import {
  cellText,
  formulaOf,
  isExactNumber,
  isFormula,
  MAX_NUMBER_DIGITS,
  NUMBER_TEXT,
  unquoted,
} from './cells';

/**
 * Values and field names as the rule engine writes them. The engine reads no
 * escapes inside a text literal, so text is quoted with whichever of `"`, `'`
 * and `` ` `` it does not hold. It also takes a column's field as an
 * expression, so a name it would compute (`a-b`) or cannot read (`in`, `1st`)
 * is refused rather than stored as a column that never matches.
 */

export const FIELD = /^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$/;
const RESERVED: ReadonlySet<string> = new Set(['true', 'false', 'null', 'and', 'or', 'not', 'in']);
const KEYWORDS: ReadonlySet<string> = new Set(['true', 'false', 'null']);

export const reservedPart = (field: string) => field.split('.').find((part) => RESERVED.has(part));
export const isField = (field: string) => FIELD.test(field) && reservedPart(field) === undefined;

export function textSource(value: string): string {
  if (!value.includes('"')) return `"${value}"`;
  if (!value.includes("'")) return `'${value}'`;
  if (!value.includes('`') && !value.includes('${')) return `\`${value}\``;
  throw new Error('text holding every kind of quote mark cannot be stored.');
}

export function literalSource(raw: string): string {
  const value = raw.trim();
  if (KEYWORDS.has(value)) return value;
  if (!NUMBER_TEXT.test(value)) return textSource(unquoted(value));
  if (!isExactNumber(value)) {
    throw new Error(
      `${value} has more than ${MAX_NUMBER_DIGITS} digits, more than a number keeps exactly. Shorten it, or put it in double quotes if it is text, like an ID.`,
    );
  }
  return value;
}

/** The text inside a text literal of the engine, or null when `source` is not one. */
export function textOf(raw: string): string | null {
  const source = raw.trim();
  const quote = source.charAt(0);
  if (source.length < 2 || !`"'\``.includes(quote) || !source.endsWith(quote)) return null;
  const inner = source.slice(1, -1);
  return inner.includes(quote) || (quote === '`' && inner.includes('${')) ? null : inner;
}

/** The cell text for a literal of the engine, or null when `source` is anything else. */
export function literalText(raw: string): string | null {
  const source = raw.trim();
  if (KEYWORDS.has(source) || NUMBER_TEXT.test(source)) return source;
  const value = textOf(source);
  return value === null ? null : cellText(value);
}

const LIST_ITEM = /^\s*("[^"]*"|'[^']*'|`[^`]*`|[^,"'`\s][^,"'`]*?)\s*(,|$)/s;

/** The cell texts of a list of literals, or null when an item is anything else. */
export function literalList(source: string): string[] | null {
  const items: string[] = [];
  let rest = source;
  while (rest.trim() !== '') {
    const match = LIST_ITEM.exec(rest);
    const item = match ? literalText(match[1] ?? '') : null;
    if (!match || item === null) return null;
    items.push(item);
    rest = rest.slice(match[0].length);
    if (match[2] === ',' && rest.trim() === '') return null;
  }
  return items;
}

/** The engine's expression for an answer cell: a literal, or the formula after its `=`. */
export function answerSource(raw: string): string {
  if (isFormula(raw)) {
    const formula = formulaOf(raw);
    if (formula.trim() === '') throw new Error('type the formula after =, or clear the cell.');
    return formula;
  }
  return raw.trim() === '' ? '' : literalSource(raw);
}

/** What `read` throws, as a sentence, or null. */
export function problemOf(read: () => unknown): string | null {
  try {
    read();
    return null;
  } catch (err) {
    return err instanceof Error ? err.message : String(err);
  }
}

/** Why an answer cell cannot be stored as it stands, or null. */
export const answerProblem = (raw: string) => problemOf(() => answerSource(raw));
