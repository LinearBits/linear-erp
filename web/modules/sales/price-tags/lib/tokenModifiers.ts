import { once } from '@/lib/utils/pureMemo';
import {
  ARABIC_DECIMAL,
  ARABIC_THOUSANDS,
  decimalSeparatorFor,
  toArabicDigits,
  toLatinNumeric,
  toWesternDigits,
} from './pricing';

/**
 * Pipe modifiers after a binding token: {name|title|truncate:24}.
 * Everything after the first ':' of a modifier is its argument, spaces and
 * Arabic text included; an argument cannot contain '|', '{', '}' or a line
 * break, because those end the token.
 */
export interface TokenModifier {
  name: string;
  arg?: string | undefined;
}

export interface ModifierHelp {
  id: string;
  /** What gets inserted after the pipe. */
  snippet: string;
  /** The part of the snippet selected after inserting, for typing over. */
  placeholder?: string | undefined;
  description: string;
}

export const TOKEN_MODIFIERS: readonly ModifierHelp[] = [
  { id: 'upper', snippet: 'upper', description: 'CAPITAL LETTERS' },
  { id: 'lower', snippet: 'lower', description: 'lower-case letters' },
  { id: 'title', snippet: 'title', description: 'Capitalise Each Word' },
  {
    id: 'truncate',
    snippet: 'truncate:20',
    placeholder: '20',
    description: 'Cut to N characters and add …',
  },
  {
    id: 'default',
    snippet: 'default:text',
    placeholder: 'text',
    description: 'Print this when the field is empty',
  },
  {
    id: 'prefix',
    snippet: 'prefix:text',
    placeholder: 'text',
    description: 'Put text before a filled field',
  },
  {
    id: 'suffix',
    snippet: 'suffix:text',
    placeholder: 'text',
    description: 'Put text after a filled field',
  },
  {
    id: 'digits:latin',
    snippet: 'digits:latin',
    description: 'Write numbers as 123',
  },
  {
    id: 'digits:arabic',
    snippet: 'digits:arabic',
    description: 'Write numbers as ١٢٣',
  },
  {
    id: 'plusDays',
    snippet: 'plusDays:7',
    placeholder: '7',
    description: 'Move a date field by N days',
  },
];

const MAX_DAY_SHIFT = 36_500;

/** Splits "|upper|truncate:20" into its modifiers. */
export function parseModifiers(chain: string): TokenModifier[] {
  if (!chain) return [];
  return chain
    .split('|')
    .slice(1)
    .map((segment) => {
      const colon = segment.indexOf(':');
      if (colon < 0) return { name: segment.trim() };
      return {
        name: segment.slice(0, colon).trim(),
        arg: segment.slice(colon + 1),
      };
    });
}

function key(modifier: TokenModifier): string {
  return modifier.name.toLowerCase();
}

function wholeNumber(arg: string | undefined, signed: boolean): number | null {
  const text = toWesternDigits(arg ?? '')
    .trim()
    .replace(/^[−‒–]/, '-');
  if (!(signed ? /^[-+]?\d+$/ : /^\+?\d+$/).test(text)) return null;
  const value = Number(text);
  return Number.isSafeInteger(value) ? value : null;
}

function truncateLength(arg: string | undefined): number | null {
  const length = wholeNumber(arg, false);
  return length !== null && length >= 1 ? length : null;
}

function dayCount(arg: string | undefined): number | null {
  const days = wholeNumber(arg, true);
  return days !== null && Math.abs(days) <= MAX_DAY_SHIFT ? days : null;
}

function digitsScript(arg: string | undefined): 'latin' | 'arabic' | null {
  const script = arg?.trim().toLowerCase();
  return script === 'latin' || script === 'arabic' ? script : null;
}

/** Total days the plusDays modifiers move a date token by. */
export function dayShift(modifiers: readonly TokenModifier[]): number {
  let total = 0;
  for (const modifier of modifiers) {
    if (key(modifier) !== 'plusdays') continue;
    total += dayCount(modifier.arg) ?? 0;
  }
  return Math.max(-MAX_DAY_SHIFT, Math.min(MAX_DAY_SHIFT, total));
}

function caseLocale(locale: string): string | undefined {
  try {
    return new Intl.Locale(locale).language;
  } catch {
    return undefined;
  }
}

const getSegmenter = once((): Intl.Segmenter | null =>
  typeof Intl.Segmenter === 'function'
    ? new Intl.Segmenter(undefined, { granularity: 'grapheme' })
    : null,
);

function graphemes(text: string): string[] {
  const seg = getSegmenter();
  return seg ? Array.from(seg.segment(text), (part) => part.segment) : Array.from(text);
}

function titleCase(text: string, locale: string | undefined): string {
  return text
    .toLocaleLowerCase(locale)
    .replace(
      /(^|[\s\-/([{«“"])(\p{Ll})/gu,
      (_, lead: string, letter: string) => lead + letter.toLocaleUpperCase(locale),
    );
}

/** A number's only "." is its decimal point unless exactly three digits follow it. */
const PLAIN_DECIMAL = /^[٠-٩]+\.(?![٠-٩]{3}$)[٠-٩]+$/;

/**
 * Which of "." and "," is the decimal mark depends on the locale: "49,99" is
 * not 4,999. A plain number such as a pack of 2.5 has a "." in every locale.
 */
function arabicDigits(text: string, decimal: string): string {
  return toArabicDigits(toWesternDigits(text)).replace(/[٠-٩]+(?:[.,][٠-٩]+)+/g, (number) => {
    const plain = PLAIN_DECIMAL.test(number);
    return number.replace(/[.,]/g, (mark) =>
      plain || mark === decimal ? ARABIC_DECIMAL : ARABIC_THOUSANDS,
    );
  });
}

/** Braces close a token, so an argument holding one was never meant as text. */
const BRACES = /[{}]/;

function bracedArgument(modifier: TokenModifier): boolean {
  return modifier.arg !== undefined && BRACES.test(modifier.arg);
}

function applyOne(
  value: string,
  modifier: TokenModifier,
  locale: string | undefined,
  decimal: string,
): string {
  if (bracedArgument(modifier)) return value;
  const filled = value.trim() !== '';
  switch (key(modifier)) {
    case 'upper':
      return value.toLocaleUpperCase(locale);
    case 'lower':
      return value.toLocaleLowerCase(locale);
    case 'title':
      return titleCase(value, locale);
    case 'truncate': {
      const length = truncateLength(modifier.arg);
      if (length === null) return value;
      const parts = graphemes(value);
      if (parts.length <= length) return value;
      return `${parts.slice(0, length).join('').trimEnd()}…`;
    }
    case 'default':
      return filled || modifier.arg === undefined ? value : modifier.arg;
    case 'prefix':
      return filled && modifier.arg !== undefined ? modifier.arg + value : value;
    case 'suffix':
      return filled && modifier.arg !== undefined ? value + modifier.arg : value;
    case 'digits': {
      const script = digitsScript(modifier.arg);
      if (script === 'arabic') return arabicDigits(value, decimal);
      if (script === 'latin') return toLatinNumeric(value);
      return value;
    }
    default:
      return value;
  }
}

/**
 * Runs the text modifiers left to right. Unknown modifiers and bad arguments
 * leave the value unchanged; plusDays is applied to the date itself instead.
 */
export function applyModifiers(
  value: string,
  modifiers: readonly TokenModifier[],
  locale: string,
): string {
  if (modifiers.length === 0) return value;
  const language = caseLocale(locale);
  const decimal = decimalSeparatorFor(locale);
  return modifiers.reduce((text, modifier) => applyOne(text, modifier, language, decimal), value);
}

function written(modifier: TokenModifier): string {
  return modifier.arg === undefined ? modifier.name : `${modifier.name}:${modifier.arg}`;
}

/** Why a modifier does nothing, or null when it works. */
export function modifierProblem(modifier: TokenModifier, isDateToken: boolean): string | null {
  const name = modifier.name;
  if (bracedArgument(modifier))
    return `“${written(modifier)}” cannot use { or }, so it is ignored.`;
  switch (key(modifier)) {
    case 'upper':
    case 'lower':
    case 'title':
      return null;
    case 'truncate':
      return truncateLength(modifier.arg) === null
        ? `“${written(modifier)}” needs a whole number, like truncate:20.`
        : null;
    case 'default':
    case 'prefix':
    case 'suffix':
      return modifier.arg === undefined
        ? `“${name}” needs text after a colon, like ${name.toLowerCase()}:text.`
        : null;
    case 'digits':
      return digitsScript(modifier.arg) === null
        ? `“${written(modifier)}” should be digits:latin or digits:arabic.`
        : null;
    case 'plusdays':
      if (!isDateToken) return `“${name}” only moves date fields.`;
      return dayCount(modifier.arg) === null
        ? `“${written(modifier)}” needs a number of days, like plusDays:7.`
        : null;
    default:
      return name === ''
        ? 'An empty modifier is ignored.'
        : `“${name}” is not a modifier, so it is ignored.`;
  }
}
