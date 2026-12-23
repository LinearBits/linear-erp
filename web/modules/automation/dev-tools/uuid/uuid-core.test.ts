import assert from 'node:assert/strict';
import { test } from 'vitest';

import {
  bytesToBase58,
  bytesToBase64,
  bytesToUuid,
  createUuidGenerator,
  inspectUuid,
  isValidUuid,
  MAX_UUID,
  md5,
  mintUuid,
  NAMESPACES,
  NIL_UUID,
  parseUuid,
  sha1,
  uuidFormats,
  uuidToBigInt,
  uuidV1,
  uuidV3,
  uuidV4,
  uuidV5,
  uuidV6,
  uuidV7,
  variantLabel,
} from './uuid-core';
import { EXAMPLE_UUID, FORMAT_EXAMPLES } from './guide-content';

const CANONICAL = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

const hex = (bytes: Uint8Array) =>
  Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');

test('md5 matches the RFC 1321 test vectors', () => {
  const digest = (text: string) => hex(md5(new TextEncoder().encode(text)));
  assert.equal(digest(''), 'd41d8cd98f00b204e9800998ecf8427e');
  assert.equal(digest('abc'), '900150983cd24fb0d6963f7d28e17f72');
  assert.equal(digest('message digest'), 'f96b697d7cb7938d525a2f31aaf161d0');
  assert.equal(
    digest('12345678901234567890123456789012345678901234567890123456789012345678901234567890'),
    '57edf4a22be3c955ac49da2e2107b67a',
  );
});

test('sha1 matches the RFC 3174 test vectors', () => {
  const digest = (text: string) => hex(sha1(new TextEncoder().encode(text)));
  assert.equal(digest(''), 'da39a3ee5e6b4b0d3255bfef95601890afd80709');
  assert.equal(digest('abc'), 'a9993e364706816aba3e25717850c26c9cd0d89d');
  assert.equal(
    digest('abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq'),
    '84983e441c3bd26ebaae4aa1f95129e5e54670f1',
  );
  // Spans multiple 64-byte blocks, exercising the message-schedule expansion.
  assert.equal(digest('a'.repeat(1000000)).length, 40);
});

test('v3 and v5 reproduce the published namespace vectors', () => {
  const dns = NAMESPACES[0].uuid;
  assert.equal(uuidV3(dns, 'www.example.com'), '5df41881-3aed-3515-88a7-2f4a814cf09e');
  assert.equal(uuidV5(dns, 'www.example.com'), '2ed6657d-e927-568b-95e1-2665a8aea6a2');
  assert.equal(
    uuidV5(NAMESPACES[1].uuid, 'http://example.com/'),
    '0a300ee9-f9e4-5697-a51a-efc7fafaba67',
  );
});

test('hash versions are deterministic and namespace-sensitive', () => {
  const dns = NAMESPACES[0].uuid;
  assert.equal(uuidV5(dns, 'example.com'), uuidV5(dns, 'example.com'));
  assert.notEqual(uuidV5(dns, 'example.com'), uuidV5(NAMESPACES[1].uuid, 'example.com'));
  assert.notEqual(uuidV3(dns, 'example.com'), uuidV5(dns, 'example.com'));
  assert.equal(uuidV5('not-a-uuid', 'example.com'), null);
});

test('v4 sets the version and variant bits and stays unique', () => {
  const seen = new Set<string>();
  for (let index = 0; index < 500; index += 1) {
    const value = uuidV4();
    assert.match(value, CANONICAL);
    assert.equal(value[14], '4');
    assert.ok('89ab'.includes(value[19] ?? ''), `unexpected variant nibble ${value[19]}`);
    assert.equal(seen.has(value), false);
    seen.add(value);
  }
});

test('v7 encodes its millisecond and sorts lexically by time', () => {
  const early = uuidV7(1000000000000);
  const late = uuidV7(1900000000000);
  assert.equal(early[14], '7');
  assert.ok(early < late, 'v7 must sort by embedded time');
  assert.equal(inspectUuid(parseUuid(early)!).timestampMs, 1000000000000);
});

test('v7 minted within one millisecond still sorts in mint order', () => {
  const generator = createUuidGenerator();
  const batch = Array.from({ length: 64 }, () => generator.uuidV7(1700000000000));
  assert.deepEqual([...batch].sort(), batch);
  assert.equal(new Set(batch).size, batch.length);
  for (const value of batch) {
    const info = inspectUuid(parseUuid(value)!);
    assert.equal(info.version, 7);
    assert.equal(info.variant, 'rfc');
    assert.equal(info.timestampMs, 1700000000000);
  }
});

test('v1 and v6 round-trip their Gregorian timestamps', () => {
  const when = Date.UTC(2026, 6, 4, 12, 30, 15);
  const v1 = inspectUuid(parseUuid(uuidV1(when))!);
  const v6 = inspectUuid(parseUuid(uuidV6(when))!);
  assert.equal(v1.version, 1);
  assert.equal(v6.version, 6);
  assert.equal(v1.timestampMs, when);
  assert.equal(v6.timestampMs, when);
  // Multicast bit is set so a generated node id can never look like a real MAC.
  assert.equal(parseInt(v1.node!.slice(0, 2), 16) & 0x01, 1);
});

test('v6 is lexically sortable where v1 is not', () => {
  const first = uuidV6(1700000000000);
  const second = uuidV6(1800000000000);
  assert.ok(first < second, 'v6 must sort by time');
});

test('parseUuid accepts every common spelling and rejects junk', () => {
  const canonical = 'b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2e';
  const compact = canonical.replace(/-/g, '');
  for (const spelling of [
    canonical,
    canonical.toUpperCase(),
    compact,
    `{${canonical}}`,
    `urn:uuid:${canonical}`,
    `  ${canonical}  `,
  ]) {
    assert.equal(bytesToUuid(parseUuid(spelling)!), canonical, `failed on ${spelling}`);
  }
  for (const bad of [
    '',
    'not-a-uuid',
    compact.slice(0, 31),
    `${compact}ff`,
    'b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2g',
    'b3b1c1c0-5e6-f4a2d-9c3e-7f8a9b0c1d2e',
  ]) {
    assert.equal(parseUuid(bad), null, `should reject ${bad}`);
  }
  assert.equal(isValidUuid(canonical), true);
  assert.equal(isValidUuid('nope'), false);
});

test('inspect reports variants, nil, and max correctly', () => {
  const nil = inspectUuid(parseUuid(NIL_UUID)!);
  assert.equal(nil.isNil, true);
  assert.equal(nil.version, null);
  assert.equal(nil.versionLabel, 'Nil UUID');

  const max = inspectUuid(parseUuid(MAX_UUID)!);
  assert.equal(max.isMax, true);
  assert.equal(max.versionLabel, 'Max UUID');

  assert.equal(inspectUuid(parseUuid('00000000-0000-1000-0000-000000000000')!).variant, 'ncs');
  assert.equal(inspectUuid(parseUuid(uuidV4())!).variant, 'rfc');
  assert.equal(
    inspectUuid(parseUuid('00000000-0000-1000-c000-000000000000')!).variant,
    'microsoft',
  );
  assert.equal(inspectUuid(parseUuid('00000000-0000-1000-e000-000000000000')!).variant, 'future');
  assert.equal(variantLabel('rfc'), 'RFC 9562');
});

test('segment maps always account for all 128 bits', () => {
  for (const value of [
    uuidV1(),
    uuidV3(NAMESPACES[0].uuid, 'x')!,
    uuidV4(),
    uuidV5(NAMESPACES[0].uuid, 'x')!,
    uuidV6(),
    uuidV7(),
    NIL_UUID,
    MAX_UUID,
  ]) {
    const info = inspectUuid(parseUuid(value)!);
    const total = info.segments.reduce((sum, segment) => sum + segment.bits, 0);
    assert.equal(total, 128, `${value} mapped ${total} bits`);
  }
});

test('mintUuid dispatches every version', () => {
  assert.equal(mintUuid('nil'), NIL_UUID);
  assert.equal(mintUuid('max'), MAX_UUID);
  assert.equal(inspectUuid(parseUuid(mintUuid('v4')!)!).version, 4);
  assert.equal(inspectUuid(parseUuid(mintUuid('v7')!)!).version, 7);
  assert.equal(mintUuid('v5', { namespace: 'bogus', name: 'x' }), null);
});

test('encoders round-trip the byte string', () => {
  const bytes = parseUuid('b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2e')!;
  assert.equal(bytesToBase64(bytes), Buffer.from(bytes).toString('base64'));
  assert.equal(bytesToBase64(bytes, true), Buffer.from(bytes).toString('base64url'));
  assert.equal(uuidToBigInt(bytes), BigInt('0xb3b1c1c05e6f4a2d9c3e7f8a9b0c1d2e'));
  assert.equal(bytesToBase58(parseUuid(NIL_UUID)!), '1'.repeat(16));
  assert.match(bytesToBase58(bytes), /^[1-9A-HJ-NP-Za-km-z]+$/);
});

test('format list covers the shapes the UI advertises', () => {
  const canonical = 'b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2e';
  const formats = uuidFormats(parseUuid(canonical)!);
  const byLabel = Object.fromEntries(formats.map((entry) => [entry.label, entry.value]));
  assert.equal(byLabel.Canonical, canonical);
  assert.equal(byLabel.Uppercase, canonical.toUpperCase());
  assert.equal(byLabel['No hyphens'], canonical.replace(/-/g, ''));
  assert.equal(byLabel.Braces, `{${canonical}}`);
  assert.equal(byLabel.URN, `urn:uuid:${canonical}`);
  assert.equal(byLabel.Integer, BigInt('0xb3b1c1c05e6f4a2d9c3e7f8a9b0c1d2e').toString(10));
  // Signed, as Java's getMostSignificantBits/getLeastSignificantBits return them.
  assert.equal(byLabel['Hi/Lo int64'], '-5498400638080431571 / -7188167721953256146');
  assert.ok(formats.length >= 16);
});

test('the guide shows exactly what the formats card produces', () => {
  const formats = uuidFormats(parseUuid(EXAMPLE_UUID)!);
  assert.deepEqual(
    FORMAT_EXAMPLES,
    formats.map((entry) => [entry.label, entry.value]),
  );
});
