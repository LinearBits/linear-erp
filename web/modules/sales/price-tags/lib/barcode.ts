import type { Symbology } from '../types';

interface BarcodePattern {
  bars: Array<{ start: number; width: number }>;
  totalModules: number;
  text: string;
  symbology: Symbology;
}

export interface BarcodeResult {
  pattern: BarcodePattern | null;
  error: string | null;
}

const L_CODES = [
  '0001101',
  '0011001',
  '0010011',
  '0111101',
  '0100011',
  '0110001',
  '0101111',
  '0111011',
  '0110111',
  '0001011',
];

const R_CODES = L_CODES.map((code) =>
  code
    .split('')
    .map((bit) => (bit === '0' ? '1' : '0'))
    .join(''),
);

const G_CODES = R_CODES.map((code) => code.split('').reverse().join(''));

const EAN13_PARITY = [
  'LLLLLL',
  'LLGLGG',
  'LLGGLG',
  'LLGGGL',
  'LGLLGG',
  'LGGLLG',
  'LGGGLL',
  'LGLGLG',
  'LGLGGL',
  'LGGLGL',
];

const CODE128_WIDTHS = [
  '212222',
  '222122',
  '222221',
  '121223',
  '121322',
  '131222',
  '122213',
  '122312',
  '132212',
  '221213',
  '221312',
  '231212',
  '112232',
  '122132',
  '122231',
  '113222',
  '123122',
  '123221',
  '223211',
  '221132',
  '221231',
  '213212',
  '223112',
  '312131',
  '311222',
  '321122',
  '321221',
  '312212',
  '322112',
  '322211',
  '212123',
  '212321',
  '232121',
  '111323',
  '131123',
  '131321',
  '112313',
  '132113',
  '132311',
  '211313',
  '231113',
  '231311',
  '112133',
  '112331',
  '132131',
  '113123',
  '113321',
  '133121',
  '313121',
  '211331',
  '231131',
  '213113',
  '213311',
  '213131',
  '311123',
  '311321',
  '331121',
  '312113',
  '312311',
  '332111',
  '314111',
  '221411',
  '431111',
  '111224',
  '111422',
  '121124',
  '121421',
  '141122',
  '141221',
  '112214',
  '112412',
  '122114',
  '122411',
  '142112',
  '142211',
  '241211',
  '221114',
  '413111',
  '241112',
  '134111',
  '111242',
  '121142',
  '121241',
  '114212',
  '124112',
  '124211',
  '411212',
  '421112',
  '421211',
  '212141',
  '214121',
  '412121',
  '111143',
  '111341',
  '131141',
  '114113',
  '114311',
  '411113',
  '411311',
  '113141',
  '114131',
  '311141',
  '411131',
  '211412',
  '211214',
  '211232',
  '2331112',
];

const CODE128_START_B = 104;
const CODE128_START_C = 105;
const CODE128_CODE_B = 100;
const CODE128_CODE_C = 99;
const CODE128_STOP = 106;

const CODE39_CHARS = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%';

const CODE39_PATTERNS: Record<string, string> = {
  '0': '000110100',
  '1': '100100001',
  '2': '001100001',
  '3': '101100000',
  '4': '000110001',
  '5': '100110000',
  '6': '001110000',
  '7': '000100101',
  '8': '100100100',
  '9': '001100100',
  A: '100001001',
  B: '001001001',
  C: '101001000',
  D: '000011001',
  E: '100011000',
  F: '001011000',
  G: '000001101',
  H: '100001100',
  I: '001001100',
  J: '000011100',
  K: '100000011',
  L: '001000011',
  M: '101000010',
  N: '000010011',
  O: '100010010',
  P: '001010010',
  Q: '000000111',
  R: '100000110',
  S: '001000110',
  T: '000010110',
  U: '110000001',
  V: '011000001',
  W: '111000000',
  X: '010010001',
  Y: '110010000',
  Z: '011010000',
  '-': '010000101',
  '.': '110000100',
  ' ': '011000100',
  $: '010101000',
  '/': '010100010',
  '+': '010001010',
  '%': '000101010',
  '*': '010010100',
};

const ITF_PATTERNS = [
  '00110',
  '10001',
  '01001',
  '11000',
  '00101',
  '10100',
  '01100',
  '00011',
  '10010',
  '01010',
];

interface Run {
  dark: boolean;
  width: number;
}

function runsToPattern(runs: Run[], text: string, symbology: Symbology): BarcodePattern {
  const bars: Array<{ start: number; width: number }> = [];
  let x = 0;
  for (const run of runs) {
    if (run.dark && run.width > 0) {
      const last = bars[bars.length - 1];
      if (last && last.start + last.width === x) {
        last.width += run.width;
      } else {
        bars.push({ start: x, width: run.width });
      }
    }
    x += run.width;
  }
  return { bars, totalModules: x, text, symbology };
}

function bitsToRuns(bits: string): Run[] {
  const runs: Run[] = [];
  for (const bit of bits) {
    const dark = bit === '1';
    const last = runs[runs.length - 1];
    if (last && last.dark === dark) {
      last.width += 1;
    } else {
      runs.push({ dark, width: 1 });
    }
  }
  return runs;
}

function gtinCheckDigit(dataDigits: string): number {
  let sum = 0;
  for (let i = 0; i < dataDigits.length; i++) {
    const digit = dataDigits.charCodeAt(dataDigits.length - 1 - i) - 48;
    sum += digit * (i % 2 === 0 ? 3 : 1);
  }
  return (10 - (sum % 10)) % 10;
}

function stripSeparators(value: string): string {
  return value.replace(/[\s-]/g, '');
}

function isDigits(value: string): boolean {
  return /^[0-9]+$/.test(value);
}

interface GtinSpec {
  name: string;
  dataLength: number;
}

const GTIN_SPECS: Partial<Record<Symbology, GtinSpec>> = {
  EAN13: { name: 'EAN-13', dataLength: 12 },
  EAN8: { name: 'EAN-8', dataLength: 7 },
  UPC: { name: 'UPC-A', dataLength: 11 },
  ITF14: { name: 'ITF-14', dataLength: 13 },
};

function resolveGtin(
  value: string,
  spec: GtinSpec,
): { digits: string | null; error: string | null } {
  const cleaned = stripSeparators(value);
  if (cleaned.length === 0) {
    return { digits: null, error: `${spec.name} value is empty.` };
  }
  if (!isDigits(cleaned)) {
    return { digits: null, error: `${spec.name} accepts digits only.` };
  }
  if (cleaned.length === spec.dataLength) {
    return { digits: cleaned + String(gtinCheckDigit(cleaned)), error: null };
  }
  if (cleaned.length === spec.dataLength + 1) {
    const expected = gtinCheckDigit(cleaned.slice(0, spec.dataLength));
    if (expected !== cleaned.charCodeAt(spec.dataLength) - 48) {
      return {
        digits: null,
        error: `${spec.name} check digit is wrong: expected ${expected}, got ${cleaned[spec.dataLength]}.`,
      };
    }
    return { digits: cleaned, error: null };
  }
  return {
    digits: null,
    error: `${spec.name} needs ${spec.dataLength} or ${spec.dataLength + 1} digits, got ${cleaned.length}.`,
  };
}

function encodeEanBits(digits13: string): string {
  const parity = EAN13_PARITY[digits13.charCodeAt(0) - 48];
  let bits = '101';
  for (let i = 1; i <= 6; i++) {
    const digit = digits13.charCodeAt(i) - 48;
    bits += parity![i - 1] === 'L' ? L_CODES[digit] : G_CODES[digit];
  }
  bits += '01010';
  for (let i = 7; i <= 12; i++) {
    bits += R_CODES[digits13.charCodeAt(i) - 48];
  }
  bits += '101';
  return bits;
}

function encodeEan8Bits(digits8: string): string {
  let bits = '101';
  for (let i = 0; i < 4; i++) {
    bits += L_CODES[digits8.charCodeAt(i) - 48];
  }
  bits += '01010';
  for (let i = 4; i < 8; i++) {
    bits += R_CODES[digits8.charCodeAt(i) - 48];
  }
  bits += '101';
  return bits;
}

function digitRunLength(value: string, from: number): number {
  let i = from;
  while (i < value.length && value[i]! >= '0' && value[i]! <= '9') i++;
  return i - from;
}

function code128Symbols(value: string): {
  symbols: number[] | null;
  error: string | null;
} {
  for (const ch of value) {
    const code = ch.charCodeAt(0);
    if (code < 32 || code > 126) {
      return {
        symbols: null,
        error: `Code 128 supports printable ASCII only; "${ch}" is not encodable.`,
      };
    }
  }
  const symbols: number[] = [];
  const allDigits = isDigits(value);
  let setC = allDigits && value.length >= 2 && value.length % 2 === 0;
  symbols.push(setC ? CODE128_START_C : CODE128_START_B);
  let i = 0;
  while (i < value.length) {
    if (setC) {
      if (digitRunLength(value, i) >= 2) {
        symbols.push(Number(value.slice(i, i + 2)));
        i += 2;
      } else {
        symbols.push(CODE128_CODE_B);
        setC = false;
      }
    } else {
      const run = digitRunLength(value, i);
      if (run >= 4) {
        if (run % 2 === 1) {
          symbols.push(value.charCodeAt(i) - 32);
          i += 1;
        }
        symbols.push(CODE128_CODE_C);
        setC = true;
      } else {
        symbols.push(value.charCodeAt(i) - 32);
        i += 1;
      }
    }
  }
  let sum = symbols[0];
  for (let pos = 1; pos < symbols.length; pos++) {
    sum! += symbols[pos]! * pos;
  }
  symbols.push(sum! % 103);
  symbols.push(CODE128_STOP);
  return { symbols, error: null };
}

function code128Runs(symbols: number[]): Run[] {
  const runs: Run[] = [];
  for (const symbol of symbols) {
    const widths = CODE128_WIDTHS[symbol];
    for (let i = 0; i < widths!.length; i++) {
      runs.push({ dark: i % 2 === 0, width: widths!.charCodeAt(i) - 48 });
    }
  }
  return runs;
}

/** ISO/IEC 16388 needs 2.2:1 or more once the narrow element is under 0.5 mm. */
const CODE39_WIDE = 2.5;

function code39Runs(value: string): Run[] {
  const runs: Run[] = [];
  const chars = `*${value}*`;
  for (let c = 0; c < chars.length; c++) {
    if (c > 0) runs.push({ dark: false, width: 1 });
    const pattern = CODE39_PATTERNS[chars[c]!];
    for (let i = 0; i < 9; i++) {
      runs.push({
        dark: i % 2 === 0,
        width: pattern![i] === '1' ? CODE39_WIDE : 1,
      });
    }
  }
  return runs;
}

const ITF_WIDE = 2.5;

function itfRuns(digits14: string): Run[] {
  const runs: Run[] = [
    { dark: true, width: 1 },
    { dark: false, width: 1 },
    { dark: true, width: 1 },
    { dark: false, width: 1 },
  ];
  for (let pair = 0; pair < 7; pair++) {
    const barPattern = ITF_PATTERNS[digits14.charCodeAt(pair * 2) - 48];
    const spacePattern = ITF_PATTERNS[digits14.charCodeAt(pair * 2 + 1) - 48];
    for (let i = 0; i < 5; i++) {
      runs.push({ dark: true, width: barPattern![i] === '1' ? ITF_WIDE : 1 });
      runs.push({ dark: false, width: spacePattern![i] === '1' ? ITF_WIDE : 1 });
    }
  }
  runs.push({ dark: true, width: ITF_WIDE });
  runs.push({ dark: false, width: 1 });
  runs.push({ dark: true, width: 1 });
  return runs;
}

export function encodeBarcode(value: string, symbology: Symbology): BarcodeResult {
  switch (symbology) {
    case 'EAN13': {
      const { digits, error } = resolveGtin(value, GTIN_SPECS.EAN13!);
      if (!digits) return { pattern: null, error };
      return {
        pattern: runsToPattern(bitsToRuns(encodeEanBits(digits)), digits, symbology),
        error: null,
      };
    }
    case 'UPC': {
      const { digits, error } = resolveGtin(value, GTIN_SPECS.UPC!);
      if (!digits) return { pattern: null, error };
      return {
        pattern: runsToPattern(bitsToRuns(encodeEanBits(`0${digits}`)), digits, symbology),
        error: null,
      };
    }
    case 'EAN8': {
      const { digits, error } = resolveGtin(value, GTIN_SPECS.EAN8!);
      if (!digits) return { pattern: null, error };
      return {
        pattern: runsToPattern(bitsToRuns(encodeEan8Bits(digits)), digits, symbology),
        error: null,
      };
    }
    case 'CODE128': {
      if (value.length === 0) return { pattern: null, error: 'Code 128 value is empty.' };
      const { symbols, error } = code128Symbols(value);
      if (!symbols) return { pattern: null, error };
      return {
        pattern: runsToPattern(code128Runs(symbols), value, symbology),
        error: null,
      };
    }
    case 'CODE39': {
      const upper = value.toUpperCase();
      if (upper.length === 0) return { pattern: null, error: 'Code 39 value is empty.' };
      for (const ch of upper) {
        if (!CODE39_CHARS.includes(ch)) {
          return {
            pattern: null,
            error: `Code 39 supports 0-9, A-Z, space and -.$/+% only; "${ch}" is not encodable.`,
          };
        }
      }
      return {
        pattern: runsToPattern(code39Runs(upper), upper, symbology),
        error: null,
      };
    }
    case 'ITF14': {
      const { digits, error } = resolveGtin(value, GTIN_SPECS.ITF14!);
      if (!digits) return { pattern: null, error };
      return {
        pattern: runsToPattern(itfRuns(digits), digits, symbology),
        error: null,
      };
    }
  }
}

export function isValidBarcode(value: string, symbology: Symbology): boolean {
  return encodeBarcode(value, symbology).error === null;
}

/** The full GTIN with its check digit recomputed, when only that digit is wrong. */
export function repairCheckDigit(value: string, symbology: Symbology): string | null {
  const spec = GTIN_SPECS[symbology];
  if (!spec) return null;
  const cleaned = stripSeparators(value);
  if (!isDigits(cleaned) || cleaned.length !== spec.dataLength + 1) {
    return null;
  }
  const data = cleaned.slice(0, spec.dataLength);
  const repaired = data + String(gtinCheckDigit(data));
  return repaired === cleaned ? null : repaired;
}

export interface SymbologyLayout {
  /** Minimum light margins, in modules, either side of the bars. */
  quietLeft: number;
  quietRight: number;
  /** Bearer bar thickness above and below the bars, in modules. */
  bearer: number;
}

export const SYMBOLOGY_LAYOUT: Readonly<Record<Symbology, SymbologyLayout>> = {
  EAN13: { quietLeft: 11, quietRight: 7, bearer: 0 },
  EAN8: { quietLeft: 7, quietRight: 7, bearer: 0 },
  UPC: { quietLeft: 9, quietRight: 9, bearer: 0 },
  CODE128: { quietLeft: 10, quietRight: 10, bearer: 0 },
  CODE39: { quietLeft: 10, quietRight: 10, bearer: 0 },
  ITF14: { quietLeft: 10, quietRight: 10, bearer: 2 },
};

export function suggestSymbology(value: string): Symbology {
  const cleaned = stripSeparators(value);
  if (isDigits(cleaned) && cleaned.length > 0) {
    if (cleaned.length === 13) return 'EAN13';
    if (cleaned.length === 14) return 'ITF14';
    if (cleaned.length === 12 || cleaned.length === 11) return 'UPC';
    if (cleaned.length === 8 || cleaned.length === 7) return 'EAN8';
  }
  return 'CODE128';
}

export const SYMBOLOGY_OPTIONS: ReadonlyArray<{
  id: Symbology;
  name: string;
  hint: string;
}> = [
  {
    id: 'EAN13',
    name: 'EAN-13',
    hint: '13-digit retail code used worldwide; enter 12 digits and the check digit is added.',
  },
  {
    id: 'EAN8',
    name: 'EAN-8',
    hint: '8-digit code for small packages; enter 7 digits and the check digit is added.',
  },
  {
    id: 'UPC',
    name: 'UPC-A',
    hint: '12-digit North American retail code; enter 11 digits and the check digit is added.',
  },
  {
    id: 'CODE128',
    name: 'Code 128',
    hint: 'Compact code for any text or numbers (SKUs, serials, internal codes).',
  },
  {
    id: 'CODE39',
    name: 'Code 39',
    hint: 'Simple code for uppercase letters and digits; wide but very tolerant.',
  },
  {
    id: 'ITF14',
    name: 'ITF-14',
    hint: '14-digit carton/case code; enter 13 digits and the check digit is added.',
  },
];
