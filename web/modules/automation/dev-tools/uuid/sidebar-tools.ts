// Pure calculation helpers for the sidebar tool panels. Kept dependency-free
// and easy to reason about in isolation from React/DOM state.

import { storageKey } from '../shared/storage';
import { inspectUuid, parseUuid, randomBytes } from './uuid-core';

/**
 * Browser storage key for one of the UUID tool's saved sections. `name` is the
 * section's backup name (`uuid-prefs`, `uuid-pins` …), which backup files keep,
 * so a backup from the standalone uuidForge still imports.
 */
export function uuidKey(name: string): string {
  return storageKey(`uuid.${name.replace(/^uuid-/, '')}`);
}

export type Pin = { id: string; label: string; uuid: string };
export type HistoryEntry = { id: string; uuid: string; version: string; at: number };

export function makeId() {
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

// Defends against malformed localStorage/import data (hand-edited files,
// partial writes, future schema changes) crashing the render — anything
// that doesn't look like a real entry is silently dropped rather than
// reaching a `.map()` that assumes the shape is already valid.
export function sanitizePins(value: unknown): Pin[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter((entry): entry is Pin => {
      const candidate = entry as Partial<Pin> | null;
      return (
        typeof candidate === 'object' &&
        candidate !== null &&
        typeof candidate.id === 'string' &&
        typeof candidate.label === 'string' &&
        typeof candidate.uuid === 'string' &&
        parseUuid(candidate.uuid) !== null
      );
    })
    .slice(0, 40);
}

export function sanitizeHistory(value: unknown): HistoryEntry[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter((entry): entry is HistoryEntry => {
      const candidate = entry as Partial<HistoryEntry> | null;
      return (
        typeof candidate === 'object' &&
        candidate !== null &&
        typeof candidate.id === 'string' &&
        typeof candidate.uuid === 'string' &&
        typeof candidate.version === 'string' &&
        Number.isFinite(candidate.at) &&
        parseUuid(candidate.uuid) !== null
      );
    })
    .slice(0, 100);
}

export { fuzzyScore } from '../shared/fuzzy';

export type ValidationRow = {
  input: string;
  valid: boolean;
  canonical: string | null;
  versionLabel: string | null;
  duplicate: boolean;
};

// Validates one pasted line per row and flags exact repeats (by canonical
// form, so `{ABC…}` and `abc…` count as the same identifier).
export function validateBatch(text: string): ValidationRow[] {
  const lines = text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .slice(0, 500);
  const seen = new Set<string>();
  return lines.map((line) => {
    const bytes = parseUuid(line);
    if (!bytes)
      return { input: line, valid: false, canonical: null, versionLabel: null, duplicate: false };
    const info = inspectUuid(bytes);
    const duplicate = seen.has(info.canonical);
    seen.add(info.canonical);
    return {
      input: line,
      valid: true,
      canonical: info.canonical,
      versionLabel: info.versionLabel,
      duplicate,
    };
  });
}

// Birthday-bound collision probability for n random ids drawn from 2^bits.
// Uses expm1 so tiny probabilities keep their precision instead of rounding
// to zero, which is the whole point of showing them.
export function collisionProbability(count: number, bits: number): number {
  if (count < 2 || bits <= 0) return 0;
  const space = Math.pow(2, bits);
  const exponent = -(count * (count - 1)) / 2 / space;
  return -Math.expm1(exponent);
}

// Inverse of the birthday bound: how many ids until the collision odds reach
// `probability`.
export function countForProbability(probability: number, bits: number): number {
  if (probability <= 0 || probability >= 1 || bits <= 0) return 0;
  const space = Math.pow(2, bits);
  return Math.sqrt(2 * space * Math.log(1 / (1 - probability)));
}

// Compact human rendering for huge counts and tiny probabilities:
// "2.71 quintillion", "3.40×10³⁸", "1.4×10⁻¹⁵".
const NAMED_SCALES: Array<[number, string]> = [
  [1e18, 'quintillion'],
  [1e15, 'quadrillion'],
  [1e12, 'trillion'],
  [1e9, 'billion'],
  [1e6, 'million'],
  [1e3, 'thousand'],
];

const SUPERSCRIPTS: Record<string, string> = {
  '0': '⁰',
  '1': '¹',
  '2': '²',
  '3': '³',
  '4': '⁴',
  '5': '⁵',
  '6': '⁶',
  '7': '⁷',
  '8': '⁸',
  '9': '⁹',
  '-': '⁻',
};

function superscript(value: number): string {
  return String(value)
    .split('')
    .map((char) => SUPERSCRIPTS[char] ?? char)
    .join('');
}

export function formatBigCount(value: number): string {
  if (!Number.isFinite(value) || value < 0) return '—';
  if (value < 1000) return String(Math.round(value));
  for (const [scale, word] of NAMED_SCALES) {
    if (value >= scale && value < scale * 1000) {
      const scaled = value / scale;
      return `${scaled >= 100 ? Math.round(scaled) : scaled.toFixed(scaled >= 10 ? 1 : 2)} ${word}`;
    }
  }
  const exponent = Math.floor(Math.log10(value));
  const mantissa = value / Math.pow(10, exponent);
  return `${mantissa.toFixed(2)}×10${superscript(exponent)}`;
}

export function formatProbability(probability: number): string {
  if (probability <= 0) return '0';
  if (probability >= 0.001) return `${(probability * 100).toPrecision(3)}%`;
  const exponent = Math.floor(Math.log10(probability));
  const mantissa = probability / Math.pow(10, exponent);
  return `${mantissa.toFixed(1)}×10${superscript(exponent)}`;
}

// --- Alternative identifiers ---

const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

// ULID: 48-bit Unix ms + 80 random bits, Crockford base32, lexically sortable.
export function ulid(nowMs = Date.now()): string {
  let time = Math.max(0, Math.floor(nowMs));
  let timePart = '';
  for (let index = 0; index < 10; index += 1) {
    timePart = CROCKFORD[time % 32] + timePart;
    time = Math.floor(time / 32);
  }
  const bytes = randomBytes(16);
  let randomPart = '';
  for (let index = 0; index < 16; index += 1) randomPart += CROCKFORD[bytes[index]! % 32];
  return timePart + randomPart;
}

export function ulidTime(value: string): number | null {
  const text = value.trim().toUpperCase();
  if (!/^[0-9A-HJKMNP-TV-Z]{26}$/.test(text)) return null;
  let time = 0;
  for (let index = 0; index < 10; index += 1) {
    const digit = CROCKFORD.indexOf(text[index]!);
    if (digit === -1) return null;
    time = time * 32 + digit;
  }
  return time;
}

// Nano ID with its standard 64-symbol URL-safe alphabet. A 64-long alphabet
// means one random byte masks to one uniform symbol — no rejection loop.
const NANO_ALPHABET = 'useandom-26T198340PX75pxJACKVERYMINDBUSHWOLF_GQZbfghjklqvwyzrict';

export function nanoId(length = 21): string {
  const safeLength = Math.max(2, Math.min(64, Math.floor(length)));
  const bytes = randomBytes(safeLength);
  let output = '';
  for (let index = 0; index < safeLength; index += 1) output += NANO_ALPHABET[bytes[index]! & 63];
  return output;
}

export function hexToken(byteLength = 32): string {
  const safeLength = Math.max(4, Math.min(128, Math.floor(byteLength)));
  const bytes = randomBytes(safeLength);
  let output = '';
  for (let index = 0; index < safeLength; index += 1)
    output += bytes[index]!.toString(16).padStart(2, '0');
  return output;
}
