export const STORAGE_PREFIX = 'lb.erp.price-tags';

/** The share of browser storage the app budgets for, in estimateUsageBytes units. */
export const STORAGE_BUDGET_BYTES = 5 * 1024 * 1024;

export type StorageLevel = 'ok' | 'warn' | 'full';

/**
 * One scale for every storage meter: amber from 70 %, red from 90 %, and red
 * whenever writes are failing, however small the app's own share looks.
 */
export function storageLevel(bytes: number, limitBytes: number, writable = true): StorageLevel {
  if (!writable) return 'full';
  const ratio = limitBytes > 0 ? bytes / limitBytes : 0;
  if (ratio >= 0.9) return 'full';
  if (ratio >= 0.7) return 'warn';
  return 'ok';
}

const STORAGE_NOTES: Record<StorageLevel, string> = {
  ok: 'Plenty of room. Projects stay in this browser only — export a project file to back one up or move it.',
  warn: 'Getting full. Export projects you no longer need as files, then delete them.',
  full: 'Almost full — new changes may not save. Export old projects as files and delete them, or remove large images.',
};

/** The line under every storage meter, worded the same on the dashboard and in the studio. */
export function storageNote(level: StorageLevel): string {
  return STORAGE_NOTES[level];
}

const PROBE_KEY = `${STORAGE_PREFIX}.probe`;

let availableMemo: boolean | null = null;

/**
 * Whether localStorage can be read at all. Browsers that block storage throw
 * from the property itself; a full quota only blocks writes, so this must not
 * probe with one — reading has to keep working when the origin is full, or
 * saved projects look as though they vanished.
 */
export function storageAvailable(): boolean {
  if (availableMemo !== null) return availableMemo;
  if (typeof window === 'undefined') {
    availableMemo = false;
    return false;
  }
  try {
    window.localStorage.getItem(PROBE_KEY);
    availableMemo = true;
  } catch {
    availableMemo = false;
  }
  return availableMemo;
}

/**
 * Whether a write would land right now. Deliberately unmemoised: quota frees
 * up when the user deletes a project, and the answer has to follow.
 */
export function storageWritable(): boolean {
  if (!storageAvailable()) return false;
  try {
    window.localStorage.setItem(PROBE_KEY, '1');
    window.localStorage.removeItem(PROBE_KEY);
    return true;
  } catch {
    return false;
  }
}

export function readJson<T>(key: string, normalize: (raw: unknown) => T): T {
  let parsed: unknown;
  if (storageAvailable()) {
    try {
      const raw = window.localStorage.getItem(key);
      parsed = raw === null ? undefined : JSON.parse(raw);
    } catch {
      parsed = undefined;
    }
  }
  return normalize(parsed);
}

export function writeJson(key: string, value: unknown): boolean {
  if (!storageAvailable()) return false;
  let payload: string;
  try {
    payload = JSON.stringify(value);
  } catch {
    return false;
  }
  // The real write is the only honest quota check, and it lets saving resume
  // by itself once the user frees space.
  try {
    window.localStorage.setItem(key, payload);
  } catch {
    return false;
  }
  try {
    window.dispatchEvent(new CustomEvent(key, { detail: value }));
  } catch {
    return true;
  }
  return true;
}

export function removeKey(key: string): void {
  if (!storageAvailable()) return;
  try {
    window.localStorage.removeItem(key);
  } catch {
    return;
  }
}

export function subscribeKey(key: string, handler: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onStorage = (event: StorageEvent): void => {
    if (event.key === key) handler();
  };
  const onLocal = (): void => handler();
  window.addEventListener('storage', onStorage);
  window.addEventListener(key, onLocal);
  return () => {
    window.removeEventListener('storage', onStorage);
    window.removeEventListener(key, onLocal);
  };
}

/**
 * Browsers meter localStorage in UTF-16 code units (about 5 MiB of them per
 * origin), so string lengths compare directly against that budget.
 */
export function estimateUsageBytes(): number {
  if (!storageAvailable()) return 0;
  let total = 0;
  try {
    const store = window.localStorage;
    for (let i = 0; i < store.length; i += 1) {
      const key = store.key(i);
      if (key === null || !key.startsWith(STORAGE_PREFIX)) continue;
      total += key.length + (store.getItem(key) ?? '').length;
    }
  } catch {
    return total;
  }
  return total;
}
