import { describe, expect, it } from 'vitest';
import {
  TOKEN_MODIFIERS,
  applyModifiers,
  dayShift,
  modifierProblem,
  parseModifiers,
} from './tokenModifiers';

const run = (value: string, chain: string, locale = 'en-EG') =>
  applyModifiers(value, parseModifiers(chain), locale);

describe('parseModifiers', () => {
  it('splits names from arguments at the first colon', () => {
    expect(parseModifiers('')).toEqual([]);
    expect(parseModifiers('|upper|truncate:20')).toEqual([
      { name: 'upper' },
      { name: 'truncate', arg: '20' },
    ]);
    expect(parseModifiers('|suffix: · |default:Time: now')).toEqual([
      { name: 'suffix', arg: ' · ' },
      { name: 'default', arg: 'Time: now' },
    ]);
  });

  it('trims names but keeps argument spaces and Arabic text', () => {
    expect(parseModifiers('| upper |prefix:السعر ')).toEqual([
      { name: 'upper' },
      { name: 'prefix', arg: 'السعر ' },
    ]);
  });
});

describe('applyModifiers', () => {
  it('upper and lower case with the project language', () => {
    expect(run('Basmati Rice', '|upper')).toBe('BASMATI RICE');
    expect(run('Basmati Rice', '|lower')).toBe('basmati rice');
    expect(run('istanbul', '|upper', 'tr-TR')).toBe('İSTANBUL');
    expect(run('ISPARTA', '|lower', 'tr-TR')).toBe('ısparta');
    expect(run('Straße', '|upper', 'de-DE')).toBe('STRASSE');
  });

  it('title cases each word and lowers the rest', () => {
    expect(run('BASMATI RICE 1KG', '|title')).toBe('Basmati Rice 1kg');
    expect(run('extra-virgin olive oil', '|title')).toBe('Extra-Virgin Olive Oil');
    expect(run("women's (large) t-shirt", '|title')).toBe("Women's (Large) T-Shirt");
    expect(run('éclair au café', '|title', 'fr-FR')).toBe('Éclair Au Café');
  });

  it('leave Arabic text alone when changing case', () => {
    expect(run('أرز بسمتي', '|upper')).toBe('أرز بسمتي');
    expect(run('أرز بسمتي Sunrise', '|title')).toBe('أرز بسمتي Sunrise');
  });

  it('truncate to N characters with an ellipsis', () => {
    expect(run('Basmati Rice 1kg', '|truncate:7')).toBe('Basmati…');
    expect(run('Basmati Rice 1kg', '|truncate:8')).toBe('Basmati…');
    expect(run('Basmati', '|truncate:7')).toBe('Basmati');
    expect(run('Rice', '|truncate:٣')).toBe('Ric…');
    expect(run('', '|truncate:3')).toBe('');
  });

  it('truncate whole characters, not UTF-16 units', () => {
    expect(run('🍎🍌🍇', '|truncate:2')).toBe('🍎🍌…');
    expect(run('👨‍👩‍👧 family', '|truncate:1')).toBe('👨‍👩‍👧…');
    expect(run('أُرْزٌ بَسْمَتِي', '|truncate:4')).toBe('أُرْزٌ…');
    expect(run('أرز بسمتي', '|truncate:3')).toBe('أرز…');
  });

  it('ignore a truncate without a positive whole number', () => {
    for (const chain of [
      '|truncate',
      '|truncate:',
      '|truncate:0',
      '|truncate:-2',
      '|truncate:2.5',
      '|truncate:ten',
    ]) {
      expect(run('Basmati', chain), chain).toBe('Basmati');
    }
  });

  it('use default text only when the value is empty', () => {
    expect(run('', '|default:While stocks last')).toBe('While stocks last');
    expect(run('   ', '|default:حتى نفاد الكمية')).toBe('حتى نفاد الكمية');
    expect(run('31 Aug', '|default:soon')).toBe('31 Aug');
    expect(run('', '|default')).toBe('');
  });

  it('add prefix and suffix only around a value', () => {
    expect(run('Sunrise', '|prefix:By ')).toBe('By Sunrise');
    expect(run('Sunrise', '|suffix: · ')).toBe('Sunrise · ');
    expect(run('', '|prefix:By ')).toBe('');
    expect(run(' ', '|suffix: · ')).toBe(' ');
    expect(run('مصر', '|prefix:بلد المنشأ: ')).toBe('بلد المنشأ: مصر');
    expect(run('Sunrise', '|prefix')).toBe('Sunrise');
  });

  it('write digits in Latin or Arabic', () => {
    expect(run('E£ 1,049.99', '|digits:arabic')).toBe('E£ ١٬٠٤٩٫٩٩');
    expect(run('١٬٠٤٩٫٩٩ ج.م', '|digits:latin')).toBe('1,049.99 ج.م');
    expect(run('۱۲ مهر', '|digits:latin')).toBe('12 مهر');
    expect(run('۱۲', '|digits:arabic')).toBe('١٢');
    expect(run('Rice, 1kg. Pack of 2', '|digits:arabic')).toBe('Rice, ١kg. Pack of ٢');
    expect(run('١٢–١٨ سبتمبر', '|digits: LATIN ')).toBe('12–18 سبتمبر');
  });

  it('read the comma of a comma-decimal locale as the decimal mark', () => {
    expect(run('DH 49,99', '|digits:arabic', 'ar-MA')).toBe('DH \u0664\u0669\u066b\u0669\u0669');
    expect(run('1.234,56 €', '|digits:arabic', 'de-DE')).toBe(
      '\u0661\u066c\u0662\u0663\u0664\u066b\u0665\u0666 €',
    );
  });

  it('keep the point of a plain number in a comma-decimal locale', () => {
    expect(run('2.5', '|digits:arabic', 'de-DE')).toBe('٢٫٥');
    expect(run('2.5', '|digits:arabic', 'ar-MA')).toBe('٢٫٥');
    expect(run('12.75 kg', '|digits:arabic', 'ar-MA')).toBe('١٢٫٧٥ kg');
    expect(run('1.234', '|digits:arabic', 'de-DE')).toBe('١٬٢٣٤');
    expect(run('1.234', '|digits:arabic')).toBe('١٫٢٣٤');
  });

  it('ignore digits without a known script', () => {
    expect(run('١٢', '|digits')).toBe('١٢');
    expect(run('12', '|digits:hindi')).toBe('12');
  });

  it('chain left to right', () => {
    expect(run('basmati rice premium', '|title|truncate:12')).toBe('Basmati Rice…');
    expect(run('basmati rice premium', '|truncate:12|upper')).toBe('BASMATI RICE…');
    expect(run('', '|default:generic|upper')).toBe('GENERIC');
    expect(run('', '|upper|default:generic')).toBe('generic');
    expect(run('', '|prefix:By |default:—')).toBe('—');
    expect(run('', '|default:—|prefix:By ')).toBe('By —');
    expect(run('sunrise', '|suffix: brand|title')).toBe('Sunrise Brand');
    expect(run('sunrise', '|title|suffix: brand')).toBe('Sunrise brand');
  });

  it('ignore unknown modifiers and match names without case', () => {
    expect(run('Rice', '|uper')).toBe('Rice');
    expect(run('Rice', '||upper')).toBe('RICE');
    expect(run('Rice', '|UPPER')).toBe('RICE');
    expect(run('Rice', '|bold|upper|shout:loud')).toBe('RICE');
  });

  it('leave plusDays to the date itself', () => {
    expect(run('31 Aug', '|plusDays:7')).toBe('31 Aug');
  });

  it('survive a malformed locale', () => {
    expect(run('rice', '|upper', 'not a locale!')).toBe('RICE');
  });
});

describe('dayShift', () => {
  it('adds up every plusDays in the chain', () => {
    expect(dayShift(parseModifiers('|upper'))).toBe(0);
    expect(dayShift(parseModifiers('|plusDays:7'))).toBe(7);
    expect(dayShift(parseModifiers('|plusdays:-1|upper|plusDays:+3'))).toBe(2);
    expect(dayShift(parseModifiers('|plusDays:٧'))).toBe(7);
    expect(dayShift(parseModifiers('|plusDays:−2'))).toBe(-2);
  });

  it('ignores bad or absurd day counts', () => {
    expect(dayShift(parseModifiers('|plusDays'))).toBe(0);
    expect(dayShift(parseModifiers('|plusDays:week'))).toBe(0);
    expect(dayShift(parseModifiers('|plusDays:1.5'))).toBe(0);
    expect(dayShift(parseModifiers('|plusDays:99999999'))).toBe(0);
  });
});

describe('modifierProblem', () => {
  const problem = (chain: string, isDate = false) =>
    parseModifiers(chain).map((modifier) => modifierProblem(modifier, isDate));

  it('accepts every modifier in the cheat sheet', () => {
    for (const help of TOKEN_MODIFIERS) {
      expect(problem(`|${help.snippet}`, true), help.id).toEqual([null]);
    }
  });

  it('explains unknown modifiers and bad arguments', () => {
    expect(problem('|uper')).toEqual(['“uper” is not a modifier, so it is ignored.']);
    expect(problem('|')).toEqual(['An empty modifier is ignored.']);
    expect(problem('|truncate:abc')).toEqual([
      '“truncate:abc” needs a whole number, like truncate:20.',
    ]);
    expect(problem('|prefix')).toEqual(['“prefix” needs text after a colon, like prefix:text.']);
    expect(problem('|digits')).toEqual(['“digits” should be digits:latin or digits:arabic.']);
    expect(problem('|plusDays:7')).toEqual(['“plusDays” only moves date fields.']);
    expect(problem('|plusDays:soon', true)).toEqual([
      '“plusDays:soon” needs a number of days, like plusDays:7.',
    ]);
  });

  it('explains a braced argument, which the resolver leaves alone', () => {
    expect(problem('|default:{brand}')).toEqual([
      '“default:{brand}” cannot use { or }, so it is ignored.',
    ]);
    expect(problem('|prefix:{')).toEqual(['“prefix:{” cannot use { or }, so it is ignored.']);
    expect(run('', '|default:{brand}')).toBe('');
    expect(run('Olive Oil', '|suffix: {sku}')).toBe('Olive Oil');
  });
});
