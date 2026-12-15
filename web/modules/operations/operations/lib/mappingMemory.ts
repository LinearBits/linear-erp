import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import type { ImportField } from './importCatalog';
import { normalizeHeader, type ColumnMapping } from './importPlan';

const ERP_OPERATIONS_CLOUD_EXTENSION = 'erp-operations';
const stateStore = createModuleStateStore(ERP_OPERATIONS_CLOUD_EXTENSION);

/**
 * The column choices of the last import into each target, remembered in this
 * browser (per workspace): which header fed which field. Kept by header name,
 * not position, so a file whose columns moved still matches.
 */

/** Field key → the header it was read from. */
export type RememberedMapping = Readonly<Record<string, string>>;

export function encodeMapping(
  headers: readonly string[],
  mapping: ColumnMapping,
): RememberedMapping {
  const out: Record<string, string> = {};
  for (const [key, column] of Object.entries(mapping)) {
    const header = column >= 0 ? headers[column] : undefined;
    if (header && header.trim()) out[key] = header.trim();
  }
  return out;
}

export interface RecalledMapping {
  readonly mapping: ColumnMapping;
  /** Fields whose column came from the remembered choices. */
  readonly recalled: readonly string[];
}

/**
 * `base` (the automatic match) with the remembered choices laid over it: a
 * remembered header present in this file wins its field, and no column feeds
 * two fields.
 */
export function applyRememberedMapping(
  memory: RememberedMapping | null,
  headers: readonly string[],
  fields: readonly ImportField[],
  base: ColumnMapping,
): RecalledMapping {
  if (!memory) return { mapping: base, recalled: [] };
  const normalized = headers.map(normalizeHeader);
  const out: Record<string, number> = { ...base };
  const recalled: string[] = [];
  const claimed = new Set<number>();
  for (const field of fields) {
    const remembered = memory[field.key];
    if (!remembered) continue;
    const want = normalizeHeader(remembered);
    const index = normalized.findIndex((h, i) => h === want && !claimed.has(i));
    if (index === -1) continue;
    claimed.add(index);
    for (const [key, column] of Object.entries(out)) {
      if (column === index && key !== field.key) delete out[key];
    }
    out[field.key] = index;
    recalled.push(field.key);
  }
  return { mapping: out, recalled };
}

const KEY_PREFIX = 'erp:import-mapping:v1';

function store(): Storage | null {
  return typeof window === 'undefined' ? null : window.localStorage;
}

function storageKey(scope: string, targetId: string): string {
  return `${KEY_PREFIX}:${scope || 'default'}:${targetId}`;
}

/** Signed in, a forget stores an empty mapping so the guest copy under the base key stays hidden. */
const FORGOTTEN = '{}';

function cloudMappingKey(scope: string, targetId: string): string {
  return `mapping.${scope || 'default'}.${targetId}`;
}

export function loadRememberedMapping(scope: string, targetId: string): RememberedMapping | null {
  try {
    const baseKey = storageKey(scope, targetId);
    if (!store()?.getItem(accountLocalKey(baseKey))) {
      stateStore.hydrate<unknown>(cloudMappingKey(scope, targetId), (remote, accountId) => {
        if (!remote || typeof remote !== 'object' || Array.isArray(remote)) return;
        try {
          const key = accountLocalKey(baseKey, accountId);
          if (!store()?.getItem(key)) {
            store()?.setItem(key, JSON.stringify(remote));
          }
        } catch {
          // Ignore private mode storage errors.
        }
      });
    }
    const raw = readAccountLocalItem(store(), baseKey);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
    const out: Record<string, string> = {};
    for (const [k, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof value === 'string' && value.trim()) out[k] = value;
    }
    return Object.keys(out).length ? out : null;
  } catch {
    return null;
  }
}

export function saveRememberedMapping(
  scope: string,
  targetId: string,
  memory: RememberedMapping,
): void {
  try {
    if (Object.keys(memory).length === 0) return;
    store()?.setItem(accountLocalKey(storageKey(scope, targetId)), JSON.stringify(memory));
    stateStore.scheduleWrite(cloudMappingKey(scope, targetId), memory);
  } catch {
    // Storage full or blocked: the next import matches columns automatically.
  }
}

export function forgetRememberedMapping(scope: string, targetId: string): void {
  try {
    const baseKey = storageKey(scope, targetId);
    const key = accountLocalKey(baseKey);
    if (key === baseKey) store()?.removeItem(key);
    else store()?.setItem(key, FORGOTTEN);
    void stateStore.deleteCloud(cloudMappingKey(scope, targetId));
  } catch {
    // Nothing to forget.
  }
}
