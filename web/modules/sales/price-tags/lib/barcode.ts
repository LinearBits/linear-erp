import type { Symbology } from '../types';
import {
  CODE128_CODE_B,
  CODE128_CODE_C,
  CODE128_START_B,
  CODE128_START_C,
  CODE128_STOP,
  CODE128_WIDTHS,
  CODE39_CHARS,
  CODE39_PATTERNS,
  EAN13_PARITY,
  G_CODES,
  ITF_PATTERNS,
  L_CODES,
  R_CODES,
  SYMBOLOGY_LAYOUT,
  SYMBOLOGY_OPTIONS,
  type SymbologyLayout,
} from './barcodeTables';

export { SYMBOLOGY_LAYOUT, SYMBOLOGY_OPTIONS };
export type { SymbologyLayout };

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
