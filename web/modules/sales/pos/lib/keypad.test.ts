import { describe, expect, it } from 'vitest';
import { pressPad } from './keypad';

describe('pressPad', () => {
  it('builds a number, one point at most, with no more decimals than allowed', () => {
    expect(pressPad('', '5', 2)).toBe('5');
    expect(pressPad('0', '5', 2)).toBe('5');
    expect(pressPad('', '.', 2)).toBe('0.');
    expect(pressPad('1.2', '.', 2)).toBe('1.2');
    expect(pressPad('1.25', '5', 2)).toBe('1.25');
    expect(pressPad('12', '.', 0)).toBe('12');
    expect(pressPad('123456789', '1', 0)).toBe('123456789');
    expect(pressPad('12', 'back', 2)).toBe('1');
  });
});
