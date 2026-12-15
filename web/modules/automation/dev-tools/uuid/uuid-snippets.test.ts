import { describe, expect, it } from 'vitest';
import { codeFor, formatBulkLine, formatTimestamp, mintBulk } from './uuid-snippets';

const SAMPLE = '550e8400-e29b-41d4-a716-446655440000';

describe('uuid snippet helpers', () => {
  it('shapes a bulk line from its options', () => {
    expect(
      formatBulkLine(SAMPLE, { upper: true, hyphens: false, braces: true, quotes: true }),
    ).toBe('"{550E8400E29B41D4A716446655440000}"');
    expect(
      formatBulkLine(SAMPLE, { upper: false, hyphens: true, braces: false, quotes: false }),
    ).toBe(SAMPLE);
  });

  it('prints an embedded timestamp, or says when it is out of range', () => {
    expect(formatTimestamp(0)).toBe('1970-01-01 00:00:00.000 UTC');
    expect(formatTimestamp(Number.POSITIVE_INFINITY)).toBe('out of range');
  });

  it('mints a batch of the requested version', () => {
    const batch = mintBulk('v7', 3);
    expect(batch).toHaveLength(3);
    for (const uuid of batch) expect(uuid).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-/);
    expect(new Set(batch).size).toBe(3);
  });

  it('imports the version it calls in the JavaScript snippet', () => {
    expect(codeFor('JavaScript', 'v7', SAMPLE)).toContain('import { v7 } from "uuid"');
    expect(codeFor('JavaScript', 'v7', SAMPLE)).toContain('const value = v7();');
    expect(codeFor('JavaScript', 'v5', SAMPLE)).toContain('v5("example.com", v5.DNS)');
    expect(codeFor('JavaScript', 'v4', SAMPLE)).toContain('crypto.randomUUID()');
    expect(codeFor('SQL', 'v4', SAMPLE)).toContain('gen_random_uuid()');
    expect(codeFor('Go', 'nil', SAMPLE)).toContain(`// ${SAMPLE}`);
  });
});
