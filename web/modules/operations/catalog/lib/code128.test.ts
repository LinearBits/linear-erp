import { describe, expect, it } from 'vitest';
import {
  CODE128_PATTERNS,
  code128Bars,
  code128Checksum,
  code128Modules,
  code128Values,
  isCode128Encodable,
} from './code128';

const widthOf = (pattern: string) => [...pattern].reduce((sum, d) => sum + Number(d), 0);

describe('code128', () => {
  it('has 107 distinct symbols of 11 modules (the stop 13)', () => {
    expect(CODE128_PATTERNS).toHaveLength(107);
    expect(new Set(CODE128_PATTERNS).size).toBe(107);
    CODE128_PATTERNS.slice(0, 106).forEach((p) => {
      expect(p).toHaveLength(6);
      expect(widthOf(p)).toBe(11);
    });
    expect(widthOf(CODE128_PATTERNS[106]!)).toBe(13);
  });

  it('encodes text in set B with its check symbol', () => {
    // 104 + 48·1 + 42·2 + 42·3 + 17·4 + 18·5 + 19·6 + 35·7 = 879; 879 mod 103 = 55
    expect(code128Values('PJJ123C')).toEqual([104, 48, 42, 42, 17, 18, 19, 35, 55]);
  });

  it('pairs digits in set C', () => {
    // 105 + 12 + 34·2 + 56·3 = 353; 353 mod 103 = 44
    expect(code128Values('123456')).toEqual([105, 12, 34, 56, 44]);
  });

  it('switches to set C for a long digit run, leaving an odd digit in set B', () => {
    const values = code128Values('AB12345');
    expect(values.slice(0, -1)).toEqual([104, 33, 34, 17, 99, 23, 45]);
    expect(values.at(-1)).toBe(code128Checksum(values.slice(0, -1)));
  });

  it('keeps short digit runs in set B', () => {
    expect(code128Values('A12')).toEqual([104, 33, 17, 18, code128Checksum([104, 33, 17, 18])]);
  });

  it('draws modules that start with a bar and end with the stop bar', () => {
    const modules = code128Modules('PJJ123C');
    expect(modules).toHaveLength(9 * 11 + 13);
    expect(modules.startsWith('11010010000')).toBe(true);
    expect(modules.endsWith('1100011101011')).toBe(true);
    const bars = code128Bars(modules);
    expect(bars[0]).toEqual({ x: 0, width: 2 });
    expect(bars.reduce((s, b) => s + b.width, 0)).toBe(
      [...modules].filter((m) => m === '1').length,
    );
  });

  it('refuses what Code 128 cannot carry', () => {
    expect(isCode128Encodable('قهوة')).toBe(false);
    expect(isCode128Encodable('')).toBe(false);
    expect(isCode128Encodable('TEE-M-RED')).toBe(true);
    expect(() => code128Values('é')).toThrow();
  });
});
