import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { guessMapping, PRODUCT_FIELDS, type ColumnMapping } from './csvImport';
import { STORAGE_PREFIX } from './storage';

const stateStore = createModuleStateStore('erp-price-tags');

/** A file layout's column mapping as it stood after a successful import. */
export interface ImportProfile {
  signature: string;
  /** Normalised headers in the order of the file the mapping was saved from. */
  headers: string[];
  /** Column indices into `headers`. */
  mapping: ColumnMapping;
  usedAt: string;
}

type MappingSource = 'profile' | 'automatic';

export interface ColumnMappingState {
  mapping: ColumnMapping;
  source: MappingSource;
  /** The remembered mapping for this layout, kept so a reset can be undone. */
  remembered: ColumnMapping | null;
}

interface ProfileStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export const IMPORT_PROFILES_KEY = `${STORAGE_PREFIX}.import-profiles:v1`;
export const IMPORT_PROFILE_LIMIT = 20;
export const MAX_PROFILE_COLUMNS = 250;
const MAX_PROFILE_HEADER_LENGTH = 200;

export function normalizeHeaderName(header: string): string {
  return header
    .replace(/^\uFEFF/, '')
    .trim()
    .replace(/\s+/g, ' ')
    .toLowerCase()
    .normalize('NFC');
}

/** Order-independent: the same columns in any order share a signature. */
export function headerSignature(headers: readonly string[]): string {
  return JSON.stringify(headers.map(normalizeHeaderName).sort());
}

function rememberable(headers: readonly string[]): boolean {
  return (
    headers.length > 0 &&
    headers.length <= MAX_PROFILE_COLUMNS &&
    headers.every((header) => header.length <= MAX_PROFILE_HEADER_LENGTH)
  );
}

function normalizeMapping(raw: unknown, columns: number): ColumnMapping {
  const mapping: ColumnMapping = {};
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) {
    return mapping;
  }
  const used = new Set<number>();
  const entries = raw as Record<string, unknown>;
  for (const field of PRODUCT_FIELDS) {
    if (!Object.prototype.hasOwnProperty.call(entries, field.id)) continue;
    const column = entries[field.id];
    if (
      typeof column !== 'number' ||
      !Number.isInteger(column) ||
      column < 0 ||
      column >= columns ||
      used.has(column)
    ) {
      continue;
    }
    mapping[field.id] = column;
    used.add(column);
  }
  return mapping;
}

function usedAtTime(profile: ImportProfile): number {
  const time = Date.parse(profile.usedAt);
  return Number.isFinite(time) ? time : 0;
}

function normalizeProfile(raw: unknown): ImportProfile | null {
  if (typeof raw !== 'object' || raw === null) return null;
  const candidate = raw as Record<string, unknown>;
  if (
    !Array.isArray(candidate.headers) ||
    !candidate.headers.every((header) => typeof header === 'string')
  ) {
    return null;
  }
  const headers = (candidate.headers as string[]).map(normalizeHeaderName);
  if (!rememberable(headers)) return null;
  const mapping = normalizeMapping(candidate.mapping, headers.length);
  if (Object.keys(mapping).length === 0) return null;
  const usedAt =
    typeof candidate.usedAt === 'string' && Number.isFinite(Date.parse(candidate.usedAt))
      ? candidate.usedAt
      : new Date(0).toISOString();
  return { signature: headerSignature(headers), headers, mapping, usedAt };
}

/** Newest first, one profile per layout, at most IMPORT_PROFILE_LIMIT. */
export function normalizeImportProfiles(raw: unknown): ImportProfile[] {
  if (!Array.isArray(raw)) return [];
  const profiles = raw
    .map(normalizeProfile)
    .filter((profile): profile is ImportProfile => profile !== null)
    .sort((a, b) => usedAtTime(b) - usedAtTime(a));
  const seen = new Set<string>();
  const unique: ImportProfile[] = [];
  for (const profile of profiles) {
    if (seen.has(profile.signature)) continue;
    seen.add(profile.signature);
    unique.push(profile);
    if (unique.length >= IMPORT_PROFILE_LIMIT) break;
  }
  return unique;
}

function browserStorage(): ProfileStorage | null {
  if (typeof window === 'undefined') return null;
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function loadImportProfiles(
  storage: ProfileStorage | null = browserStorage(),
): ImportProfile[] {
  if (!storage) return [];
  try {
    if (storage.getItem(accountLocalKey(IMPORT_PROFILES_KEY)) === null) {
      stateStore.hydrate<unknown>('import-profiles.v1', (remote, accountId) => {
        const key = accountLocalKey(IMPORT_PROFILES_KEY, accountId);
        if (storage.getItem(key) !== null) return;
        const hydrated = normalizeImportProfiles(remote);
        if (hydrated.length === 0) return;
        try {
          storage.setItem(key, JSON.stringify(hydrated));
        } catch {
          // ignore
        }
      });
    }
    const raw = readAccountLocalItem(storage, IMPORT_PROFILES_KEY);
    return raw === null ? [] : normalizeImportProfiles(JSON.parse(raw));
  } catch {
    return [];
  }
}

function saveImportProfiles(
  profiles: readonly ImportProfile[],
  storage: ProfileStorage | null,
): boolean {
  if (!storage) return false;
  try {
    storage.setItem(accountLocalKey(IMPORT_PROFILES_KEY), JSON.stringify(profiles));
    stateStore.scheduleWrite('import-profiles.v1', profiles);
    return true;
  } catch {
    return false;
  }
}

export function findImportProfile(
  headers: readonly string[],
  profiles: readonly ImportProfile[],
): ImportProfile | null {
  const signature = headerSignature(headers);
  return profiles.find((profile) => profile.signature === signature) ?? null;
}

/**
 * A column keeps its field by header name, so reordered columns still map.
 * Repeated header names pair up in file order: the second "Price" column in
 * the saved file maps the second "Price" column in this one.
 */
export function applyImportProfile(
  profile: Pick<ImportProfile, 'headers' | 'mapping'>,
  headers: readonly string[],
): ColumnMapping | null {
  if (headerSignature(headers) !== headerSignature(profile.headers)) {
    return null;
  }
  const columnsByName = new Map<string, number[]>();
  headers.map(normalizeHeaderName).forEach((name, column) => {
    columnsByName.set(name, [...(columnsByName.get(name) ?? []), column]);
  });
  const savedNames = profile.headers.map(normalizeHeaderName);
  const mapping: ColumnMapping = {};
  for (const field of PRODUCT_FIELDS) {
    const savedColumn = profile.mapping[field.id];
    if (savedColumn === undefined) continue;
    const name = savedNames[savedColumn];
    if (name === undefined) continue;
    let occurrence = 0;
    for (let index = 0; index < savedColumn; index += 1) {
      if (savedNames[index] === name) occurrence += 1;
    }
    const column = columnsByName.get(name)?.[occurrence];
    if (column !== undefined) mapping[field.id] = column;
  }
  return mapping;
}

export function rememberImportProfile(
  headers: readonly string[],
  mapping: ColumnMapping,
  storage: ProfileStorage | null = browserStorage(),
  now: Date = new Date(),
): boolean {
  if (!storage) return false;
  const normalizedHeaders = headers.map(normalizeHeaderName);
  if (!rememberable(normalizedHeaders)) return false;
  const cleanMapping = normalizeMapping(mapping, normalizedHeaders.length);
  if (Object.keys(cleanMapping).length === 0) return false;
  const profile: ImportProfile = {
    signature: headerSignature(normalizedHeaders),
    headers: normalizedHeaders,
    mapping: cleanMapping,
    usedAt: now.toISOString(),
  };
  const others = loadImportProfiles(storage).filter(
    (entry) => entry.signature !== profile.signature,
  );
  return saveImportProfiles([profile, ...others].slice(0, IMPORT_PROFILE_LIMIT), storage);
}

/** Remembered mapping for this layout when there is one, else a guess. */
export function startColumnMapping(
  headers: readonly string[],
  profiles: readonly ImportProfile[],
): ColumnMappingState {
  const profile = findImportProfile(headers, profiles);
  const remembered = profile ? applyImportProfile(profile, headers) : null;
  if (remembered && Object.keys(remembered).length > 0) {
    return { mapping: remembered, source: 'profile', remembered };
  }
  return {
    mapping: guessMapping([...headers]),
    source: 'automatic',
    remembered: null,
  };
}

export function resetToAutomaticMapping(
  state: ColumnMappingState,
  headers: readonly string[],
): ColumnMappingState {
  return { ...state, mapping: guessMapping([...headers]), source: 'automatic' };
}

export function restoreRememberedMapping(state: ColumnMappingState): ColumnMappingState {
  if (!state.remembered) return state;
  return { ...state, mapping: { ...state.remembered }, source: 'profile' };
}
