import { accountLocalKey, createModuleStateStore } from '@/lib/persistence/moduleState';

const PREFIX = 'lb.erp.dev-tools.';
const DEV_TOOLS_CLOUD_EXTENSION = 'erp-dev-tools';
const DEV_TOOLS_CLOUD_KEY = 'bundle.v1';
const stateStore = createModuleStateStore(DEV_TOOLS_CLOUD_EXTENSION, { localPrefix: PREFIX });

const DEV_TOOLS_SYNC_NAMES = [
  'cron.saved',
  'cron.recent',
  'epoch.bookmarks',
  'epoch.zones',
  'epoch.prefs',
  'epoch.recents',
  'epoch.countdowns',
  'uuid.pins',
  'uuid.history',
  'uuid.recents',
  'uuid.prefs',
] as const;

/** Browser storage key for one of the developer tools (`lb.erp.dev-tools.<name>`, per account). */
export function storageKey(name: string, accountId?: string | null): string {
  return accountLocalKey(PREFIX + name, accountId);
}

/** Parses one localStorage JSON key safely, returning null when missing or corrupt. */
export function readStoredJson(key: string): unknown {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as unknown) : null;
  } catch {
    return null;
  }
}

/** Writes one JSON value to localStorage safely and triggers cloud sync. */
export function writeStoredJson(key: string, value: unknown): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(key, JSON.stringify(value));
    syncDevToolsToCloud();
  } catch {
    // Storage full or blocked; state just won't persist this session.
  }
}

/** Removes one localStorage key safely when resetting saved state. */
export function removeStoredKey(key: string): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Storage blocked; ignore in private contexts.
  }
}

/** Snapshots all developer-tool localStorage keys and schedules a PostgreSQL sync write. */
export function syncDevToolsToCloud(): void {
  if (typeof window === 'undefined') return;
  const bundle: Record<string, unknown> = {};
  for (const name of DEV_TOOLS_SYNC_NAMES) {
    try {
      const raw = window.localStorage.getItem(storageKey(name));
      if (raw !== null) {
        bundle[name] = JSON.parse(raw);
      }
    } catch {
      // Skip malformed entry.
    }
  }
  stateStore.scheduleWrite(DEV_TOOLS_CLOUD_KEY, bundle);
}

/** Hydrates developer-tool saved schedules, bookmarks, countdowns, pins, and prefs from PostgreSQL. */
export function subscribeDevToolsCloudHydration(onHydrated?: () => void): () => void {
  return stateStore.hydrate<Record<string, unknown>>(DEV_TOOLS_CLOUD_KEY, (remote, accountId) => {
    if (!remote || typeof remote !== 'object' || typeof window === 'undefined') return;
    let changed = false;
    for (const name of DEV_TOOLS_SYNC_NAMES) {
      if (!(name in remote) || remote[name] === undefined) continue;
      const key = storageKey(name, accountId);
      try {
        const existing = window.localStorage.getItem(key);
        const nextRaw = JSON.stringify(remote[name]);
        if (existing === null && nextRaw) {
          window.localStorage.setItem(key, nextRaw);
          changed = true;
          if (typeof StorageEvent === 'function') {
            window.dispatchEvent(
              new StorageEvent('storage', {
                key,
                newValue: nextRaw,
                storageArea: window.localStorage,
              }),
            );
          }
        }
      } catch {
        // Ignore storage quota errors in private mode.
      }
    }
    if (changed) onHydrated?.();
  });
}
