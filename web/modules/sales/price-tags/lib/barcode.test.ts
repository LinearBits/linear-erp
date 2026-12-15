import { describe, it, expect } from 'vitest';
import {
  encodeBarcode,
  isValidBarcode,
  repairCheckDigit,
  suggestSymbology,
  SYMBOLOGY_LAYOUT,
  SYMBOLOGY_OPTIONS,
} from './barcode';

describe('check digits', () => {
  it('appends and validates GTIN check digits', () => {
    for (const [data, symbology, full] of [
      ['400638133393', 'EAN13', '4006381333931'],
      ['590123412345', 'EAN13', '5901234123457'],
      ['03600029145', 'UPC', '036000291452'],
      ['9638507', 'EAN8', '96385074'],
    ] as const) {
      expect(encodeBarcode(data, symbology).pattern?.text).toBe(full);
      expect(isValidBarcode(full, symbology)).toBe(true);
      const wrong = (Number(full[full.length - 1]) + 1) % 10;
      expect(isValidBarcode(full.slice(0, -1) + wrong, symbology)).toBe(false);
    }
  });
});

describe('EAN-13', () => {
  it('encodes 4006381333931 into 95 modules', () => {
    const { pattern, error } = encodeBarcode('4006381333931', 'EAN13');
    expect(error).toBeNull();
    expect(pattern!.totalModules).toBe(95);
    expect(pattern!.text).toBe('4006381333931');
  });

  it('starts with the 101 left guard', () => {
    const { pattern } = encodeBarcode('4006381333931', 'EAN13');
    expect(pattern!.bars[0]).toEqual({ start: 0, width: 1 });
    expect(pattern!.bars[1]).toEqual({ start: 2, width: 1 });
  });

  it('ends with the 101 right guard', () => {
    const { pattern } = encodeBarcode('4006381333931', 'EAN13');
    const last = pattern!.bars[pattern!.bars.length - 1];
    expect(last).toEqual({ start: 94, width: 1 });
  });

  it('rejects a wrong check digit', () => {
    const { pattern, error } = encodeBarcode('4006381333930', 'EAN13');
    expect(pattern).toBeNull();
    expect(error).toMatch(/check digit/i);
  });

  it('appends the check digit to 12-digit input', () => {
    const { pattern, error } = encodeBarcode('400638133393', 'EAN13');
    expect(error).toBeNull();
    expect(pattern!.text).toBe('4006381333931');
  });

  it('rejects non-digit input', () => {
    expect(encodeBarcode('40063813339XY', 'EAN13').error).toMatch(/digits/i);
  });
});

describe('EAN-8', () => {
  it('encodes into 67 modules', () => {
    const { pattern, error } = encodeBarcode('96385074', 'EAN8');
    expect(error).toBeNull();
    expect(pattern!.totalModules).toBe(67);
  });
});

describe('UPC-A', () => {
  it('encodes as an EAN-13 with leading zero (95 modules)', () => {
    const { pattern, error } = encodeBarcode('036000291452', 'UPC');
    expect(error).toBeNull();
    expect(pattern!.totalModules).toBe(95);
    expect(pattern!.text).toBe('036000291452');
  });
});

describe('CODE128', () => {
  it('encodes ABC123 with 11 modules per symbol plus 2 for the stop', () => {
    const { pattern, error } = encodeBarcode('ABC123', 'CODE128');
    expect(error).toBeNull();
    const symbolCount = 1 + 6 + 1 + 1;
    expect(pattern!.totalModules).toBe(11 * symbolCount + 2);
  });

  it('has bars consistent with the summed widths', () => {
    const { pattern } = encodeBarcode('ABC123', 'CODE128');
    const last = pattern!.bars[pattern!.bars.length - 1];
    expect(last!.start + last!.width).toBe(pattern!.totalModules);
    for (let i = 1; i < pattern!.bars.length; i++) {
      expect(pattern!.bars[i]!.start).toBeGreaterThan(
        pattern!.bars[i - 1]!.start + pattern!.bars[i - 1]!.width,
      );
    }
  });

  it('uses set C for even all-digit payloads', () => {
    const { pattern, error } = encodeBarcode('12345678', 'CODE128');
    expect(error).toBeNull();
    const symbolCount = 1 + 4 + 1 + 1;
    expect(pattern!.totalModules).toBe(11 * symbolCount + 2);
  });

  it('switches to set C for digit runs of 4+', () => {
    const { pattern, error } = encodeBarcode('AB123456', 'CODE128');
    expect(error).toBeNull();
    const symbolCount = 1 + 2 + 1 + 3 + 1 + 1;
    expect(pattern!.totalModules).toBe(11 * symbolCount + 2);
  });

  it('rejects non-ASCII input', () => {
    expect(encodeBarcode('café', 'CODE128').error).toMatch(/ASCII/i);
  });
});

describe('CODE39', () => {
  it('keeps the human-readable text free of asterisks', () => {
    const { pattern, error } = encodeBarcode('A1', 'CODE39');
    expect(error).toBeNull();
    expect(pattern!.text).toBe('A1');
    expect(pattern!.text).not.toContain('*');
  });

  it('encodes chars as 6 narrow and 3 wide elements plus inter-character gaps', () => {
    const { pattern } = encodeBarcode('A1', 'CODE39');
    expect(pattern!.totalModules).toBe(4 * (6 + 3 * 2.5) + 3);
    expect(pattern!.bars[0]!.start).toBe(0);
  });

  it('keeps wide elements at least 2.2 times the narrow ones', () => {
    const { pattern } = encodeBarcode('SKU1042', 'CODE39');
    const widths = pattern!.bars.map((bar) => bar.width);
    const narrow = Math.min(...widths);
    const wide = Math.max(...widths);
    expect(narrow).toBe(1);
    expect(wide / narrow).toBeGreaterThanOrEqual(2.2);
    expect(wide / narrow).toBeLessThanOrEqual(3);
  });

  it('uppercases input', () => {
    expect(encodeBarcode('abc', 'CODE39').pattern!.text).toBe('ABC');
  });

  it('rejects unsupported characters', () => {
    expect(encodeBarcode('A#B', 'CODE39').error).toMatch(/not encodable/i);
  });
});

describe('ITF14', () => {
  it('auto-completes 13 digits with the GTIN check digit', () => {
    const { pattern, error } = encodeBarcode('1540014128876', 'ITF14');
    expect(error).toBeNull();
    expect(pattern!.text).toHaveLength(14);
    expect(pattern!.text.startsWith('1540014128876')).toBe(true);
  });

  it('accepts a valid 14-digit code and rejects a bad check digit', () => {
    const full = encodeBarcode('1540014128876', 'ITF14').pattern!.text;
    expect(encodeBarcode(full, 'ITF14').error).toBeNull();
    const badLast = (Number(full[13]) + 1) % 10;
    expect(encodeBarcode(full.slice(0, 13) + String(badLast), 'ITF14').error).toMatch(
      /check digit/i,
    );
  });

  it('has the expected module total', () => {
    const { pattern } = encodeBarcode('1540014128876', 'ITF14');
    expect(pattern!.totalModules).toBeCloseTo(4 + 7 * 16 + 4.5, 6);
  });
});

describe('repairCheckDigit', () => {
  it('replaces a wrong GTIN check digit with the computed one', () => {
    expect(repairCheckDigit('4006381333930', 'EAN13')).toBe('4006381333931');
    expect(repairCheckDigit('4006-3813-3393-0', 'EAN13')).toBe('4006381333931');
    expect(repairCheckDigit('036000291450', 'UPC')).toBe('036000291452');
    expect(repairCheckDigit('96385070', 'EAN8')).toBe('96385074');
    for (const [value, symbology] of [
      ['4006381333930', 'EAN13'],
      ['036000291450', 'UPC'],
      ['96385070', 'EAN8'],
      ['15400141288760', 'ITF14'],
    ] as const) {
      const repaired = repairCheckDigit(value, symbology);
      expect(repaired).not.toBeNull();
      expect(isValidBarcode(repaired!, symbology)).toBe(true);
    }
  });

  it('offers nothing when the check digit is not the problem', () => {
    expect(repairCheckDigit('4006381333931', 'EAN13')).toBeNull();
    expect(repairCheckDigit('400638133393', 'EAN13')).toBeNull();
    expect(repairCheckDigit('40063813339', 'EAN13')).toBeNull();
    expect(repairCheckDigit('40063813339X1', 'EAN13')).toBeNull();
    expect(repairCheckDigit('abc#', 'CODE39')).toBeNull();
    expect(repairCheckDigit('café', 'CODE128')).toBeNull();
  });
});

describe('SYMBOLOGY_LAYOUT', () => {
  it('uses the minimum quiet zones of each specification', () => {
    expect(SYMBOLOGY_LAYOUT.EAN13).toMatchObject({
      quietLeft: 11,
      quietRight: 7,
    });
    expect(SYMBOLOGY_LAYOUT.UPC).toMatchObject({ quietLeft: 9, quietRight: 9 });
    expect(SYMBOLOGY_LAYOUT.EAN8).toMatchObject({
      quietLeft: 7,
      quietRight: 7,
    });
    for (const id of ['CODE128', 'CODE39', 'ITF14'] as const) {
      expect(SYMBOLOGY_LAYOUT[id]).toMatchObject({
        quietLeft: 10,
        quietRight: 10,
      });
    }
  });

  it('gives only ITF-14 bearer bars', () => {
    for (const option of SYMBOLOGY_OPTIONS) {
      expect(SYMBOLOGY_LAYOUT[option.id].bearer > 0).toBe(option.id === 'ITF14');
    }
  });
});

describe('isValidBarcode', () => {
  it('mirrors encodeBarcode errors', () => {
    expect(isValidBarcode('4006381333931', 'EAN13')).toBe(true);
    expect(isValidBarcode('4006381333930', 'EAN13')).toBe(false);
    expect(isValidBarcode('', 'CODE128')).toBe(false);
  });
});

describe('suggestSymbology', () => {
  it('maps digit lengths to GTIN symbologies', () => {
    expect(suggestSymbology('4006381333931')).toBe('EAN13');
    expect(suggestSymbology('96385074')).toBe('EAN8');
    expect(suggestSymbology('036000291452')).toBe('UPC');
    expect(suggestSymbology('15400141288763')).toBe('ITF14');
    expect(suggestSymbology('SKU-99')).toBe('CODE128');
  });
});

describe('SYMBOLOGY_OPTIONS', () => {
  it('covers every symbology once', () => {
    const ids = SYMBOLOGY_OPTIONS.map((o) => o.id);
    expect(new Set(ids).size).toBe(6);
    expect(ids).toContain('EAN13');
    expect(ids).toContain('ITF14');
  });
});
