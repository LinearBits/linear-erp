// Pure UUID engine: generation (RFC 9562 v1/v3/v4/v5/v6/v7 plus Nil/Max),
// parsing, inspection, and format encoders. Dependency-free and side-effect
// free apart from crypto randomness, so every branch is unit-testable in Node.

export type UuidVersion = 'v1' | 'v3' | 'v4' | 'v5' | 'v6' | 'v7' | 'nil' | 'max';

export const VERSIONS: UuidVersion[] = ['v1', 'v3', 'v4', 'v5', 'v6', 'v7', 'nil', 'max'];

export const VERSION_SUMMARY: Record<UuidVersion, string> = {
  v1: 'Gregorian time + node',
  v3: 'MD5 of namespace + name',
  v4: '122 random bits',
  v5: 'SHA-1 of namespace + name',
  v6: 'Sortable Gregorian time',
  v7: 'Sortable Unix time',
  nil: 'All zero bits',
  max: 'All one bits',
};

// RFC 9562 §6.6 well-known namespace IDs.
export const NAMESPACES = [
  { id: 'dns', label: 'DNS', uuid: '6ba7b810-9dad-11d1-80b4-00c04fd430c8' },
  { id: 'url', label: 'URL', uuid: '6ba7b811-9dad-11d1-80b4-00c04fd430c8' },
  { id: 'oid', label: 'OID', uuid: '6ba7b812-9dad-11d1-80b4-00c04fd430c8' },
  { id: 'x500', label: 'X.500', uuid: '6ba7b814-9dad-11d1-80b4-00c04fd430c8' },
] as const;

export const NIL_UUID = '00000000-0000-0000-0000-000000000000';
export const MAX_UUID = 'ffffffff-ffff-ffff-ffff-ffffffffffff';

// 100-ns intervals between the Gregorian epoch (1582-10-15) and the Unix epoch.
const GREGORIAN_OFFSET = 122192928000000000n;

const BYTE_HEX = Array.from({ length: 256 }, (_, value) => value.toString(16).padStart(2, '0'));

export function randomBytes(length: number): Uint8Array {
  const bytes = new Uint8Array(length);
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(bytes);
  } else {
    for (let index = 0; index < length; index += 1) bytes[index] = Math.floor(Math.random() * 256);
  }
  return bytes;
}

export function bytesToUuid(bytes: Uint8Array): string {
  let hex = '';
  for (let index = 0; index < 16; index += 1) hex += BYTE_HEX[bytes[index]!]!;
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

// Accepts canonical, braced, URN-prefixed, and bare-hex spellings in any case.
export function parseUuid(text: string): Uint8Array | null {
  let value = text.trim().toLowerCase();
  if (value.startsWith('urn:uuid:')) value = value.slice(9);
  if (value.startsWith('{') && value.endsWith('}')) value = value.slice(1, -1);
  const compact = value.replace(/-/g, '');
  if (!/^[0-9a-f]{32}$/.test(compact)) return null;
  if (
    value.includes('-') &&
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value)
  )
    return null;
  const bytes = new Uint8Array(16);
  for (let index = 0; index < 16; index += 1)
    bytes[index] = parseInt(compact.slice(index * 2, index * 2 + 2), 16);
  return bytes;
}

export function isValidUuid(text: string): boolean {
  return parseUuid(text) !== null;
}

function setVersionAndVariant(bytes: Uint8Array, version: number) {
  bytes[6] = (bytes[6]! & 0x0f) | (version << 4);
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
}

export function uuidV4(): string {
  const bytes = randomBytes(16);
  setVersionAndVariant(bytes, 4);
  return bytesToUuid(bytes);
}

// v7 steps its 74 random bits up by a random 1..2^32 within the same millisecond
// (RFC 9562 §6.2, method 2). A fresh draw clears the top bit for 2^73 headroom.
// Gregorian v1/v6 keep a per-instance sequence and random multicast node (§6.10).
export interface UuidGenerator {
  uuidV1(nowMs?: number): string;
  uuidV6(nowMs?: number): string;
  uuidV7(nowMs?: number): string;
  mintUuid(version: UuidVersion, options?: MintOptions): string | null;
}

export function createUuidGenerator(): UuidGenerator {
  let lastV7Ms = -1;
  let lastV7Random = 0n;
  let lastGregorianMs = -1;
  let gregorianSequence = 0;
  let sessionNode: Uint8Array | null = null;
  const nodeBytes = (): Uint8Array => {
    if (!sessionNode) {
      sessionNode = randomBytes(6);
      sessionNode[0] = sessionNode[0]! | 0x01;
    }
    return sessionNode;
  };
  const gregorianTicks = (nowMs: number): bigint => {
    if (nowMs === lastGregorianMs) gregorianSequence = (gregorianSequence + 1) % 10000;
    else {
      lastGregorianMs = nowMs;
      gregorianSequence = 0;
    }
    return BigInt(Math.floor(nowMs)) * 10000n + BigInt(gregorianSequence) + GREGORIAN_OFFSET;
  };
  const v7 = (nowMs = Date.now()): string => {
    const ms = Math.max(0, Math.floor(nowMs));
    const draw = uuidToBigInt(randomBytes(10));
    const random =
      ms === lastV7Ms ? lastV7Random + 1n + (draw & 0xffffffffn) : draw & ((1n << 73n) - 1n);
    lastV7Ms = ms;
    lastV7Random = random;
    const value =
      (BigInt(ms) << 80n) |
      (0x7n << 76n) |
      ((random >> 62n) << 64n) |
      (0x2n << 62n) |
      (random & ((1n << 62n) - 1n));
    const bytes = new Uint8Array(16);
    for (let index = 15, rest = value; index >= 0; index -= 1, rest >>= 8n) {
      bytes[index] = Number(rest & 0xffn);
    }
    return bytesToUuid(bytes);
  };
  const v1 = (nowMs = Date.now()): string => {
    const ticks = gregorianTicks(nowMs);
    const bytes = new Uint8Array(16);
    const timeLow = Number(ticks & 0xffffffffn);
    const timeMid = Number((ticks >> 32n) & 0xffffn);
    const timeHigh = Number((ticks >> 48n) & 0x0fffn);
    bytes[0] = timeLow >>> 24;
    bytes[1] = (timeLow >>> 16) & 0xff;
    bytes[2] = (timeLow >>> 8) & 0xff;
    bytes[3] = timeLow & 0xff;
    bytes[4] = timeMid >>> 8;
    bytes[5] = timeMid & 0xff;
    bytes[6] = 0x10 | (timeHigh >>> 8);
    bytes[7] = timeHigh & 0xff;
    const clock = randomBytes(2);
    bytes[8] = 0x80 | (clock[0]! & 0x3f);
    bytes[9] = clock[1]!;
    bytes.set(nodeBytes(), 10);
    return bytesToUuid(bytes);
  };
  const v6 = (nowMs = Date.now()): string => {
    const ticks = gregorianTicks(nowMs);
    const bytes = new Uint8Array(16);
    const high48 = ticks >> 12n;
    for (let index = 0; index < 6; index += 1) {
      bytes[index] = Number((high48 >> BigInt((5 - index) * 8)) & 0xffn);
    }
    const low12 = Number(ticks & 0xfffn);
    bytes[6] = 0x60 | (low12 >>> 8);
    bytes[7] = low12 & 0xff;
    const clock = randomBytes(2);
    bytes[8] = 0x80 | (clock[0]! & 0x3f);
    bytes[9] = clock[1]!;
    bytes.set(nodeBytes(), 10);
    return bytesToUuid(bytes);
  };
  return {
    uuidV1: v1,
    uuidV6: v6,
    uuidV7: v7,
    mintUuid: (version, options = {}) => mintWith(version, options, v1, v6, v7),
  };
}

export const uuidV7 = (nowMs = Date.now()): string => createUuidGenerator().uuidV7(nowMs);
export const uuidV1 = (nowMs = Date.now()): string => createUuidGenerator().uuidV1(nowMs);
export const uuidV6 = (nowMs = Date.now()): string => createUuidGenerator().uuidV6(nowMs);

export function uuidV3(namespace: string, name: string): string | null {
  return hashedUuid(namespace, name, 3);
}

export function uuidV5(namespace: string, name: string): string | null {
  return hashedUuid(namespace, name, 5);
}

function hashedUuid(namespace: string, name: string, version: 3 | 5): string | null {
  const namespaceBytes = parseUuid(namespace);
  if (!namespaceBytes) return null;
  const nameBytes = new TextEncoder().encode(name);
  const message = new Uint8Array(16 + nameBytes.length);
  message.set(namespaceBytes);
  message.set(nameBytes, 16);
  const digest = version === 3 ? md5(message) : sha1(message);
  const bytes = digest.slice(0, 16);
  setVersionAndVariant(bytes, version);
  return bytesToUuid(bytes);
}

export type MintOptions = { namespace?: string; name?: string; nowMs?: number };

function mintWith(
  version: UuidVersion,
  options: MintOptions,
  v1: (nowMs?: number) => string,
  v6: (nowMs?: number) => string,
  v7: (nowMs?: number) => string,
): string | null {
  switch (version) {
    case 'v1':
      return v1(options.nowMs);
    case 'v3':
      return uuidV3(options.namespace ?? NAMESPACES[0].uuid, options.name ?? '');
    case 'v4':
      return uuidV4();
    case 'v5':
      return uuidV5(options.namespace ?? NAMESPACES[0].uuid, options.name ?? '');
    case 'v6':
      return v6(options.nowMs);
    case 'v7':
      return v7(options.nowMs);
    case 'nil':
      return NIL_UUID;
    case 'max':
      return MAX_UUID;
  }
}

export function mintUuid(version: UuidVersion, options: MintOptions = {}): string | null {
  return mintWith(version, options, uuidV1, uuidV6, uuidV7);
}

export type UuidVariant = 'ncs' | 'rfc' | 'microsoft' | 'future';

type BitSegment = {
  label: string;
  bits: number;
  tone: 'time' | 'version' | 'variant' | 'random' | 'clock' | 'node' | 'hash' | 'fixed';
};

export type UuidInfo = {
  canonical: string;
  bytes: Uint8Array;
  version: number | null;
  variant: UuidVariant;
  versionLabel: string;
  timestampMs: number | null;
  clockSeq: number | null;
  node: string | null;
  randomBits: number;
  isNil: boolean;
  isMax: boolean;
  segments: BitSegment[];
};

const VARIANT_LABELS: Record<UuidVariant, string> = {
  ncs: 'NCS (legacy)',
  rfc: 'RFC 9562',
  microsoft: 'Microsoft (legacy)',
  future: 'Reserved (future)',
};

export function variantLabel(variant: UuidVariant): string {
  return VARIANT_LABELS[variant];
}

function detectVariant(byte8: number): UuidVariant {
  if ((byte8 & 0x80) === 0) return 'ncs';
  if ((byte8 & 0xc0) === 0x80) return 'rfc';
  if ((byte8 & 0xe0) === 0xc0) return 'microsoft';
  return 'future';
}

export function inspectUuid(bytes: Uint8Array): UuidInfo {
  const canonical = bytesToUuid(bytes);
  const isNil = bytes.every((byte) => byte === 0);
  const isMax = bytes.every((byte) => byte === 0xff);
  const variant = detectVariant(bytes[8]!);
  const rawVersion = bytes[6]! >> 4;
  const version = isNil || isMax || variant !== 'rfc' ? null : rawVersion;

  let timestampMs: number | null = null;
  let clockSeq: number | null = null;
  let node: string | null = null;
  let randomBits = 0;
  let segments: BitSegment[];

  if (isNil || isMax) {
    segments = [{ label: isNil ? 'All zero bits' : 'All one bits', bits: 128, tone: 'fixed' }];
  } else if (version === 1 || version === 6) {
    let ticks: bigint;
    if (version === 1) {
      const timeLow =
        (BigInt(bytes[0]!) << 24n) |
        (BigInt(bytes[1]!) << 16n) |
        (BigInt(bytes[2]!) << 8n) |
        BigInt(bytes[3]!);
      const timeMid = (BigInt(bytes[4]!) << 8n) | BigInt(bytes[5]!);
      const timeHigh = (BigInt(bytes[6]! & 0x0f) << 8n) | BigInt(bytes[7]!);
      ticks = (timeHigh << 48n) | (timeMid << 32n) | timeLow;
    } else {
      let high48 = 0n;
      for (let index = 0; index < 6; index += 1) high48 = (high48 << 8n) | BigInt(bytes[index]!);
      ticks = (high48 << 12n) | (BigInt(bytes[6]! & 0x0f) << 8n) | BigInt(bytes[7]!);
    }
    timestampMs = Number((ticks - GREGORIAN_OFFSET) / 10000n);
    clockSeq = ((bytes[8]! & 0x3f) << 8) | bytes[9]!;
    node = Array.from(bytes.slice(10), (byte) => BYTE_HEX[byte]).join(':');
    randomBits = 14;
    segments =
      version === 1
        ? [
            { label: 'Time (low)', bits: 32, tone: 'time' },
            { label: 'Time (mid)', bits: 16, tone: 'time' },
            { label: 'Version', bits: 4, tone: 'version' },
            { label: 'Time (high)', bits: 12, tone: 'time' },
            { label: 'Variant', bits: 2, tone: 'variant' },
            { label: 'Clock sequence', bits: 14, tone: 'clock' },
            { label: 'Node', bits: 48, tone: 'node' },
          ]
        : [
            { label: 'Time (high)', bits: 48, tone: 'time' },
            { label: 'Version', bits: 4, tone: 'version' },
            { label: 'Time (low)', bits: 12, tone: 'time' },
            { label: 'Variant', bits: 2, tone: 'variant' },
            { label: 'Clock sequence', bits: 14, tone: 'clock' },
            { label: 'Node', bits: 48, tone: 'node' },
          ];
  } else if (version === 7) {
    let ms = 0n;
    for (let index = 0; index < 6; index += 1) ms = (ms << 8n) | BigInt(bytes[index]!);
    timestampMs = Number(ms);
    randomBits = 74;
    segments = [
      { label: 'Unix time (ms)', bits: 48, tone: 'time' },
      { label: 'Version', bits: 4, tone: 'version' },
      { label: 'Random', bits: 12, tone: 'random' },
      { label: 'Variant', bits: 2, tone: 'variant' },
      { label: 'Random', bits: 62, tone: 'random' },
    ];
  } else if (version === 3 || version === 5) {
    randomBits = 0;
    segments = [
      { label: version === 3 ? 'MD5 digest' : 'SHA-1 digest', bits: 48, tone: 'hash' },
      { label: 'Version', bits: 4, tone: 'version' },
      { label: 'Digest', bits: 12, tone: 'hash' },
      { label: 'Variant', bits: 2, tone: 'variant' },
      { label: 'Digest', bits: 62, tone: 'hash' },
    ];
  } else if (version === 4) {
    randomBits = 122;
    segments = [
      { label: 'Random', bits: 48, tone: 'random' },
      { label: 'Version', bits: 4, tone: 'version' },
      { label: 'Random', bits: 12, tone: 'random' },
      { label: 'Variant', bits: 2, tone: 'variant' },
      { label: 'Random', bits: 62, tone: 'random' },
    ];
  } else {
    segments = [{ label: 'Opaque bits', bits: 128, tone: 'fixed' }];
  }

  const versionLabel = isNil
    ? 'Nil UUID'
    : isMax
      ? 'Max UUID'
      : version
        ? `Version ${version}`
        : 'Non-RFC layout';

  return {
    canonical,
    bytes,
    version,
    variant,
    versionLabel,
    timestampMs,
    clockSeq,
    node,
    randomBits,
    isNil,
    isMax,
    segments,
  };
}

const BASE64_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
const BASE58_ALPHABET = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';

export function bytesToBase64(bytes: Uint8Array, urlSafe = false): string {
  let output = '';
  for (let index = 0; index < bytes.length; index += 3) {
    const a = bytes[index]!;
    const b = index + 1 < bytes.length ? bytes[index + 1]! : 0;
    const c = index + 2 < bytes.length ? bytes[index + 2]! : 0;
    output += BASE64_ALPHABET[a >> 2]! + BASE64_ALPHABET[((a & 3) << 4) | (b >> 4)]!;
    output += index + 1 < bytes.length ? BASE64_ALPHABET[((b & 15) << 2) | (c >> 6)]! : '=';
    output += index + 2 < bytes.length ? BASE64_ALPHABET[c & 63]! : '=';
  }
  if (urlSafe) return output.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  return output;
}

export function bytesToBase58(bytes: Uint8Array): string {
  let value = 0n;
  for (const byte of bytes) value = (value << 8n) | BigInt(byte);
  let output = '';
  while (value > 0n) {
    output = BASE58_ALPHABET[Number(value % 58n)] + output;
    value /= 58n;
  }
  // Bitcoin-style: every leading zero byte becomes its own "1", which the
  // big-integer conversion above cannot represent on its own.
  for (const byte of bytes) {
    if (byte !== 0) break;
    output = BASE58_ALPHABET[0] + output;
  }
  return output;
}

export function uuidToBigInt(bytes: Uint8Array): bigint {
  let value = 0n;
  for (const byte of bytes) value = (value << 8n) | BigInt(byte);
  return value;
}

export type UuidFormat = { label: string; value: string };

// Every practical spelling of one UUID, ready for the formats card.
export function uuidFormats(bytes: Uint8Array): UuidFormat[] {
  const canonical = bytesToUuid(bytes);
  const compact = canonical.replace(/-/g, '');
  const integer = uuidToBigInt(bytes);
  // Signed halves, as Java's UUID(long, long) and other int64 APIs take them.
  const high = BigInt.asIntN(64, integer >> 64n);
  const low = BigInt.asIntN(64, integer);
  return [
    { label: 'Canonical', value: canonical },
    { label: 'Uppercase', value: canonical.toUpperCase() },
    { label: 'No hyphens', value: compact },
    { label: 'Braces', value: `{${canonical}}` },
    { label: 'URN', value: `urn:uuid:${canonical}` },
    { label: 'Base64', value: bytesToBase64(bytes) },
    { label: 'Base64url', value: bytesToBase64(bytes, true) },
    { label: 'Base58', value: bytesToBase58(bytes) },
    { label: 'Hex literal', value: `0x${compact.toUpperCase()}` },
    { label: 'Integer', value: integer.toString(10) },
    { label: 'Hi/Lo int64', value: `${high.toString(10)} / ${low.toString(10)}` },
    {
      label: 'Byte array',
      value: `[${Array.from(bytes, (byte) => `0x${BYTE_HEX[byte]}`).join(', ')}]`,
    },
    { label: 'C# Guid', value: `new Guid("${canonical}")` },
    { label: 'Python', value: `UUID('${canonical}')` },
    { label: 'Java', value: `UUID.fromString("${canonical}")` },
    { label: 'PostgreSQL', value: `'${canonical}'::uuid` },
  ];
}

// --- MD5 (RFC 1321) ---

const MD5_K = Uint32Array.from({ length: 64 }, (_, index) =>
  Math.floor(Math.abs(Math.sin(index + 1)) * 4294967296),
);
const MD5_S = [7, 12, 17, 22, 5, 9, 14, 20, 4, 11, 16, 23, 6, 10, 15, 21];

export function md5(input: Uint8Array): Uint8Array {
  const bitLength = input.length * 8;
  const paddedLength = (((input.length + 8) >> 6) + 1) << 6;
  const buffer = new Uint8Array(paddedLength);
  buffer.set(input);
  buffer[input.length] = 0x80;
  const view = new DataView(buffer.buffer);
  view.setUint32(paddedLength - 8, bitLength >>> 0, true);
  view.setUint32(paddedLength - 4, Math.floor(bitLength / 4294967296), true);

  let a0 = 0x67452301,
    b0 = 0xefcdab89,
    c0 = 0x98badcfe,
    d0 = 0x10325476;
  const chunk = new Uint32Array(16);
  for (let offset = 0; offset < paddedLength; offset += 64) {
    for (let index = 0; index < 16; index += 1)
      chunk[index] = view.getUint32(offset + index * 4, true);
    let a = a0,
      b = b0,
      c = c0,
      d = d0;
    for (let round = 0; round < 64; round += 1) {
      let mix: number;
      let source: number;
      if (round < 16) {
        mix = (b & c) | (~b & d);
        source = round;
      } else if (round < 32) {
        mix = (d & b) | (~d & c);
        source = (5 * round + 1) % 16;
      } else if (round < 48) {
        mix = b ^ c ^ d;
        source = (3 * round + 5) % 16;
      } else {
        mix = c ^ (b | ~d);
        source = (7 * round) % 16;
      }
      const sum = (a + mix + MD5_K[round]! + chunk[source]!) >>> 0;
      const shift = MD5_S[(round >> 4) * 4 + (round & 3)]!;
      const rotated = ((sum << shift) | (sum >>> (32 - shift))) >>> 0;
      const next = (b + rotated) >>> 0;
      a = d;
      d = c;
      c = b;
      b = next;
    }
    a0 = (a0 + a) >>> 0;
    b0 = (b0 + b) >>> 0;
    c0 = (c0 + c) >>> 0;
    d0 = (d0 + d) >>> 0;
  }

  const digest = new Uint8Array(16);
  const digestView = new DataView(digest.buffer);
  digestView.setUint32(0, a0, true);
  digestView.setUint32(4, b0, true);
  digestView.setUint32(8, c0, true);
  digestView.setUint32(12, d0, true);
  return digest;
}

// --- SHA-1 (RFC 3174) ---

export function sha1(input: Uint8Array): Uint8Array {
  const bitLength = input.length * 8;
  const paddedLength = (((input.length + 8) >> 6) + 1) << 6;
  const buffer = new Uint8Array(paddedLength);
  buffer.set(input);
  buffer[input.length] = 0x80;
  const view = new DataView(buffer.buffer);
  view.setUint32(paddedLength - 8, Math.floor(bitLength / 4294967296));
  view.setUint32(paddedLength - 4, bitLength >>> 0);

  let h0 = 0x67452301,
    h1 = 0xefcdab89,
    h2 = 0x98badcfe,
    h3 = 0x10325476,
    h4 = 0xc3d2e1f0;
  const words = new Uint32Array(80);
  for (let offset = 0; offset < paddedLength; offset += 64) {
    for (let index = 0; index < 16; index += 1) words[index] = view.getUint32(offset + index * 4);
    for (let index = 16; index < 80; index += 1) {
      const word = words[index - 3]! ^ words[index - 8]! ^ words[index - 14]! ^ words[index - 16]!;
      words[index] = (word << 1) | (word >>> 31);
    }
    let a = h0,
      b = h1,
      c = h2,
      d = h3,
      e = h4;
    for (let round = 0; round < 80; round += 1) {
      let mix: number;
      let constant: number;
      if (round < 20) {
        mix = (b & c) | (~b & d);
        constant = 0x5a827999;
      } else if (round < 40) {
        mix = b ^ c ^ d;
        constant = 0x6ed9eba1;
      } else if (round < 60) {
        mix = (b & c) | (b & d) | (c & d);
        constant = 0x8f1bbcdc;
      } else {
        mix = b ^ c ^ d;
        constant = 0xca62c1d6;
      }
      const next = ((((a << 5) | (a >>> 27)) >>> 0) + mix + e + constant + words[round]!) >>> 0;
      e = d;
      d = c;
      c = ((b << 30) | (b >>> 2)) >>> 0;
      b = a;
      a = next;
    }
    h0 = (h0 + a) >>> 0;
    h1 = (h1 + b) >>> 0;
    h2 = (h2 + c) >>> 0;
    h3 = (h3 + d) >>> 0;
    h4 = (h4 + e) >>> 0;
  }

  const digest = new Uint8Array(20);
  const digestView = new DataView(digest.buffer);
  [h0, h1, h2, h3, h4].forEach((word, index) => digestView.setUint32(index * 4, word));
  return digest;
}
