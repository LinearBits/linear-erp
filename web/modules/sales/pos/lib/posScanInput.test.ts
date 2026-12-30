import { describe, expect, it } from 'vitest';
import { formatPairingCode, pairingAbsoluteUrl } from './posDeviceApi';
import { parseBadgeScan, parsePairingInput } from './posScanInput';

describe('parsePairingInput', () => {
  it('normalizes numeric codes, URLs, and NFC payloads', () => {
    expect(parsePairingInput('1234 5678')).toBe('12345678');
    expect(parsePairingInput('lb-pair:abc123def')).toBe('abc123def');
    expect(parsePairingInput('LB-PAIR:xyz')).toBe('xyz');
    expect(parsePairingInput('/erp/pos/pair?token=tok_99')).toBe('tok_99');
    expect(parsePairingInput('/erp/pos/pair#pair=abc123')).toBe('abc123');
    expect(parsePairingInput('https://shop.example.com/pos/pair?code=87654321')).toBe('87654321');
    expect(parsePairingInput('   ')).toBe('');
  });
});

describe('parseBadgeScan', () => {
  it('extracts badge IDs from raw scans, lb-badge URIs, and URLs', () => {
    expect(parseBadgeScan('B-102')).toBe('B-102');
    expect(parseBadgeScan('lb-badge:B-102')).toBe('B-102');
    expect(parseBadgeScan('https://shop.example.com/staff?badge=B-77')).toBe('B-77');
    expect(parseBadgeScan('')).toBe('');
  });
});

describe('posDeviceApi helpers', () => {
  it('formats 8-digit pairing codes with a visual break', () => {
    expect(formatPairingCode('12345678')).toBe('1234 5678');
    expect(formatPairingCode('1234 5678')).toBe('1234 5678');
    expect(formatPairingCode('ABC')).toBe('ABC');
  });

  it('keeps pairing credentials in the fragment and preserves old server responses', () => {
    expect(pairingAbsoluteUrl('/pos/pair?token=t1', '')).toContain('/erp/pos/pair#pair=t1');
    expect(pairingAbsoluteUrl('', 't2')).toContain('/erp/pos/pair#pair=t2');
    expect(parsePairingInput(pairingAbsoluteUrl('', 't+3'))).toBe('t+3');
  });
});
