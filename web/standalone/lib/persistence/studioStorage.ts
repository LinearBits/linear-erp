export type StorageKind = 'local' | 'session';

function backing(kind: StorageKind): Storage | null {
  try {
    const store = kind === 'local' ? window.localStorage : window.sessionStorage;
    return store ?? null;
  } catch {
    return null;
  }
}

export function readStored<T>(
  kind: StorageKind,
  key: string,
  validate: (raw: unknown) => T | null,
  fallback: () => T,
): T {
  const store = backing(kind);
  if (!store) return fallback();
  try {
    const raw = store.getItem(key);
    if (raw == null) return fallback();
    const value = validate(JSON.parse(raw) as unknown);
    return value ?? fallback();
  } catch {
    return fallback();
  }
}

export function writeStored<T>(kind: StorageKind, key: string, value: T): boolean {
  const store = backing(kind);
  if (!store) return false;
  try {
    store.setItem(key, JSON.stringify(value));
    return true;
  } catch {
    return false;
  }
}

export function removeStored(kind: StorageKind, key: string): boolean {
  const store = backing(kind);
  if (!store) return false;
  try {
    store.removeItem(key);
    return true;
  } catch {
    return false;
  }
}
