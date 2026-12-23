import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpRecord } from './entity';

/**
 * Where a `ref` field finds its records when the entity API is the wrong
 * place: a narrower lookup the people filling the field may use without the
 * entity's view right (the members a task can be assigned to, without
 * `users:view`). Built-in sources live in `BUILTIN_REF_SOURCES`; per-runtime
 * sources (such as test doubles) register through `registerRefSource`. Each
 * record needs an `id` and a label field (`name`).
 */
export interface RefSource {
  /** Up to `size` records matching `query` (the first ones when it is empty). */
  readonly search: (
    query: string,
    size: number,
    signal?: AbortSignal,
  ) => Promise<readonly ErpRecord[]>;
  /** The records among `ids` the source offers. */
  readonly byIds: (ids: readonly string[], signal?: AbortSignal) => Promise<readonly ErpRecord[]>;
}

const str = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function readMemberRecords(raw: unknown): ErpRecord[] {
  const items =
    raw && typeof raw === 'object' && Array.isArray((raw as { items?: unknown }).items)
      ? (raw as { items: unknown[] }).items
      : [];
  const out: ErpRecord[] = [];
  for (const item of items) {
    if (!item || typeof item !== 'object') continue;
    const entry = item as Record<string, unknown>;
    const id = str(entry['id']);
    const name = str(entry['name']).replace(/\s+/g, ' ');
    if (!id || !name || out.some((m) => m.id === id)) continue;
    out.push({ id, name, email: str(entry['email']) });
  }
  return out;
}

const BUILTIN_REF_SOURCES: Readonly<Record<string, RefSource>> = Object.freeze({
  AssignableMember: Object.freeze({
    search: async (query: string, size: number, signal?: AbortSignal) =>
      readMemberRecords(
        await callErpFunction<unknown>('listAssignableMembers', { q: query, limit: size }, signal),
      ),
    byIds: async (ids: readonly string[], signal?: AbortSignal) => {
      const wanted = [...new Set(ids.map((id) => id.trim()).filter(Boolean))];
      if (wanted.length === 0) return [];
      return readMemberRecords(
        await callErpFunction<unknown>('listAssignableMembers', { ids: wanted }, signal),
      );
    },
  }),
});

const REF_SOURCES_TOKEN = createRuntimeToken<Map<string, RefSource>>('erp:ref-sources');

export function registerRefSource(name: string, source: RefSource, runtime: AppRuntime): void {
  runtime.get(REF_SOURCES_TOKEN, () => new Map()).set(name, source);
}

/** The source registered under `name`, if any; else the field reads the entity `name`. */
export function refSource(
  name: string,
  runtime: AppRuntime = currentAppRuntime(),
): RefSource | undefined {
  const custom = runtime.get(REF_SOURCES_TOKEN, () => new Map()).get(name);
  if (custom) return custom;
  return Object.hasOwn(BUILTIN_REF_SOURCES, name) ? BUILTIN_REF_SOURCES[name] : undefined;
}
