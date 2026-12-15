import assert from 'node:assert/strict';
import { test } from 'vitest';

import {
  collisionProbability,
  countForProbability,
  formatBigCount,
  formatProbability,
  fuzzyScore,
  hexToken,
  nanoId,
  sanitizeHistory,
  sanitizePins,
  ulid,
  ulidTime,
  validateBatch,
} from './sidebar-tools';

const VALID = 'b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2e';

test("sanitizePins drops anything that isn't a real pin", () => {
  const pins = sanitizePins([
    { id: 'a', label: 'Keep', uuid: VALID },
    { id: 'b', label: 'Bad uuid', uuid: 'nope' },
    { id: 'c', uuid: VALID },
    null,
    'string',
    { id: 1, label: 'Numeric id', uuid: VALID },
  ]);
  assert.equal(pins.length, 1);
  assert.equal(pins[0]?.label, 'Keep');
  assert.deepEqual(sanitizePins('not an array'), []);
  assert.equal(
    sanitizePins(Array.from({ length: 90 }, (_, i) => ({ id: String(i), label: 'x', uuid: VALID })))
      .length,
    40,
  );
});

test('sanitizeHistory enforces the full entry shape', () => {
  const history = sanitizeHistory([
    { id: 'a', uuid: VALID, version: 'v4', at: 1 },
    { id: 'b', uuid: VALID, version: 'v4', at: 'soon' },
    { id: 'c', uuid: 'bad', version: 'v4', at: 1 },
  ]);
  assert.equal(history.length, 1);
  assert.equal(history[0]?.id, 'a');
  assert.equal(
    sanitizeHistory(
      Array.from({ length: 150 }, (_, i) => ({ id: String(i), uuid: VALID, version: 'v4', at: i })),
    ).length,
    100,
  );
});

test('validateBatch reports validity, canonical form, and repeats', () => {
  const rows = validateBatch(`
    ${VALID}
    {${VALID.toUpperCase()}}
    urn:uuid:${VALID}
    not-a-uuid
  `);
  assert.equal(rows.length, 4);
  assert.equal(rows[0]?.valid, true);
  assert.equal(rows[0]?.duplicate, false);
  // Different spellings of one identifier normalize to the same canonical form.
  assert.equal(rows[1]?.canonical, VALID);
  assert.equal(rows[1]?.duplicate, true);
  assert.equal(rows[2]?.duplicate, true);
  assert.equal(rows[3]?.valid, false);
  assert.equal(rows[3]?.canonical, null);
  assert.equal(validateBatch('').length, 0);
});

test('validateBatch caps its work at 500 lines', () => {
  assert.equal(validateBatch(Array.from({ length: 900 }, () => VALID).join('\n')).length, 500);
});

test('collision probability follows the birthday bound', () => {
  assert.equal(collisionProbability(1, 122), 0);
  assert.equal(collisionProbability(0, 122), 0);
  // Two draws from a 1-bit space: 1 - e^(-1/2) ≈ 0.393.
  assert.ok(Math.abs(collisionProbability(2, 1) - 0.3934693) < 1e-6);
  assert.ok(collisionProbability(1e12, 122) > 0, 'must not underflow to zero at realistic scale');
  assert.ok(collisionProbability(1e6, 122) < collisionProbability(1e9, 122));
});

test('countForProbability inverts the birthday bound', () => {
  const count = countForProbability(0.5, 122);
  // ~2.71e18 identifiers for even odds across 2^122.
  assert.ok(count > 2.6e18 && count < 2.8e18, `unexpected count ${count}`);
  assert.ok(Math.abs(collisionProbability(count, 122) - 0.5) < 1e-3);
  assert.equal(countForProbability(0, 122), 0);
  assert.equal(countForProbability(1, 122), 0);
});

test('number formatting stays readable at both extremes', () => {
  assert.equal(formatBigCount(999), '999');
  assert.equal(formatBigCount(1500), '1.50 thousand');
  assert.equal(formatBigCount(2.71e18), '2.71 quintillion');
  assert.match(formatBigCount(3.4e38), /^3\.40×10³⁸$/);
  assert.equal(formatBigCount(Number.NaN), '—');
  assert.equal(formatProbability(0), '0');
  assert.match(formatProbability(0.5), /^50\.0%$/);
  assert.match(formatProbability(1.4e-15), /^1\.4×10⁻¹⁵$/);
});

test('fuzzyScore matches subsequences and ranks tighter hits first', () => {
  assert.equal(fuzzyScore('', 'anything'), 0);
  assert.equal(fuzzyScore('zzz', 'abc'), null);
  const tight = fuzzyScore('mint', 'Mint a new identifier')!;
  const loose = fuzzyScore('mint', 'Move it into the next tier')!;
  assert.ok(tight < loose, `expected ${tight} < ${loose}`);
});

test('ULID is sortable and round-trips its timestamp', () => {
  const early = ulid(1000000000000);
  const late = ulid(1900000000000);
  assert.equal(early.length, 26);
  assert.ok(early < late, 'ULIDs must sort by time');
  assert.equal(ulidTime(early), 1000000000000);
  assert.equal(ulidTime(early.toLowerCase()), 1000000000000);
  assert.equal(ulidTime('not-a-ulid'), null);
  // I, L, O, and U are excluded from Crockford base32.
  assert.equal(ulidTime('I'.repeat(26)), null);
});

test('nanoId and hexToken honor their length bounds', () => {
  assert.equal(nanoId(21).length, 21);
  assert.equal(nanoId(1).length, 2, 'clamps up to the minimum');
  assert.equal(nanoId(500).length, 64, 'clamps down to the maximum');
  assert.match(nanoId(21), /^[A-Za-z0-9_-]+$/);
  assert.equal(hexToken(32).length, 64);
  assert.match(hexToken(16), /^[0-9a-f]{32}$/);
  assert.notEqual(nanoId(21), nanoId(21));
});
