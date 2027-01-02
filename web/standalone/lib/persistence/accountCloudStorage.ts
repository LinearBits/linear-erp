import { apiUrl } from '@linearbits/shared/api/request';
import { currentAccountSession, subscribeAccountSession } from '../session/accountSession';
import { createRuntimeToken, type AppRuntime } from '../runtime/appRuntimeTypes';
import { currentAppRuntime } from '../runtime/currentAppRuntime';
import { safeLocalStorage } from '../persistence/safeStorage';

export const MAX_KEY_LEN = 128;
const VALID_KEY_CHARS = /[^A-Za-z0-9._:-]/g;

export type AccountCloudWriteOutcome = 'stored' | 'too-large' | 'full' | 'failed' | 'conflict';

export type CloudRead<T> =
  | {
      readonly answered: true;
      readonly value: T | null;
      readonly status?: number;
      readonly version?: string;
    }
  | { readonly answered: false; readonly status?: number };

interface CloudStorageRuntimeState {
  testModeEnabled: boolean;
  pendingTimers: Map<string, ReturnType<typeof setTimeout>>;
  inflightHydrations: Map<string, Promise<unknown>>;
  hydratedEpochs: Set<string>;
}

const CLOUD_STATE_TOKEN = createRuntimeToken<CloudStorageRuntimeState>(
  'standalone/accountCloudStorage',
);

function cloudState(runtime: AppRuntime = currentAppRuntime()): CloudStorageRuntimeState {
  return runtime.get(CLOUD_STATE_TOKEN, () => ({
    testModeEnabled: false,
    pendingTimers: new Map(),
    inflightHydrations: new Map(),
    hydratedEpochs: new Set(),
  }));
}

export function setAccountCloudSyncTestMode(enabled: boolean): void {
  cloudState().testModeEnabled = enabled;
}

function isBackgroundSyncActive(): boolean {
  if (typeof fetch !== 'function') return false;
  if (cloudState().testModeEnabled) return true;
  if (typeof window === 'undefined') return false;
  return import.meta.env?.MODE !== 'test';
}

export function sanitizeCloudKey(raw: string): string {
  const cleaned = raw.trim().replace(VALID_KEY_CHARS, '_').slice(0, MAX_KEY_LEN);
  return !cleaned || cleaned === '.' || cleaned === '..' ? 'default' : cleaned;
}

export function accountLocalKey(
  baseKey: string,
  accountId: string | null = currentAccountSession().accountId,
): string {
  return accountId ? `${baseKey}@${accountId}` : baseKey;
}

export function readAccountLocalItem(
  storage: Pick<Storage, 'getItem'> | null | undefined,
  baseKey: string,
  accountId: string | null = currentAccountSession().accountId,
): string | null {
  if (!storage) return null;
  try {
    const key = accountLocalKey(baseKey, accountId);
    const scoped = storage.getItem(key);
    return scoped !== null || key === baseKey ? scoped : storage.getItem(baseKey);
  } catch {
    return null;
  }
}

function storageEndpoint(extensionId: string, key: string): string {
  return apiUrl(
    `/api/extension-storage/${encodeURIComponent(extensionId)}/${encodeURIComponent(sanitizeCloudKey(key))}`,
  );
}

export async function fetchAccountCloudValue<T = unknown>(
  extensionId: string,
  key: string,
  signal?: AbortSignal,
): Promise<CloudRead<T>> {
  const session = currentAccountSession();
  if (!session.accountId || typeof fetch !== 'function') {
    return { answered: false };
  }
  try {
    const res = await fetch(storageEndpoint(extensionId, key), {
      headers: { Accept: 'application/json' },
      credentials: 'include',
      signal: signal ?? session.signal,
    });
    if (res.status === 404) {
      return { answered: true, value: null, status: 404, version: res.headers.get('ETag') ?? '0' };
    }
    if (!res.ok) {
      return { answered: false, status: res.status };
    }
    const payload = (await res.json()) as { value?: unknown; data?: unknown } | null;
    const raw =
      payload && typeof payload === 'object' && 'value' in payload
        ? payload.value
        : payload && typeof payload === 'object' && 'data' in payload
          ? payload.data
          : payload;
    return {
      answered: true,
      value: (raw ?? null) as T | null,
      status: res.status,
      version: res.headers.get('ETag') ?? '1',
    };
  } catch {
    return { answered: false };
  }
}

export async function readAccountCloudValue<T = unknown>(
  extensionId: string,
  key: string,
  signal?: AbortSignal,
): Promise<T | null> {
  const read = await fetchAccountCloudValue<T>(extensionId, key, signal);
  return read.answered ? read.value : null;
}

export async function writeAccountCloudVersion(
  extensionId: string,
  key: string,
  value: unknown,
  version: string,
): Promise<AccountCloudWriteOutcome> {
  const session = currentAccountSession();
  if (!isBackgroundSyncActive() || !session.accountId || !version) return 'failed';
  try {
    const res = await fetch(storageEndpoint(extensionId, key), {
      method: 'PUT',
      headers: {
        'Content-Type': 'application/json',
        'If-Match': version,
      },
      credentials: 'include',
      signal: session.signal,
      body: JSON.stringify({ value }),
    });
    if (res.status === 409 || res.status === 412) return 'conflict';
    if (res.status === 413) return 'too-large';
    if (res.status === 507) return 'full';
    return res.ok ? 'stored' : 'failed';
  } catch {
    return 'failed';
  }
}

export function scheduleAccountCloudWrite(
  extensionId: string,
  key: string,
  value: unknown,
  debounceMs = 350,
  onSettled?: (stored: boolean, outcome: AccountCloudWriteOutcome) => void,
): void {
  if (!isBackgroundSyncActive()) return;
  const session = currentAccountSession();
  if (!session.accountId) return;
  const safeKey = sanitizeCloudKey(key);
  const state = cloudState();
  const expectedEpoch = session.identityEpoch;
  const epochPrefix = `${expectedEpoch}:`;
  for (const [pendingKey, pendingTimer] of state.pendingTimers) {
    if (!pendingKey.startsWith(epochPrefix)) {
      clearTimeout(pendingTimer);
      state.pendingTimers.delete(pendingKey);
    }
  }
  const timerKey = `${epochPrefix}${extensionId}:${safeKey}`;
  const existing = state.pendingTimers.get(timerKey);
  if (existing !== undefined) clearTimeout(existing);
  const timer = setTimeout(() => {
    state.pendingTimers.delete(timerKey);
    if (currentAccountSession().identityEpoch !== expectedEpoch) return;
    void fetch(storageEndpoint(extensionId, safeKey), {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      signal: session.signal,
      body: JSON.stringify({ value }),
    })
      .then((res) => {
        const outcome: AccountCloudWriteOutcome = res.ok
          ? 'stored'
          : res.status === 409 || res.status === 412
            ? 'conflict'
            : res.status === 413
              ? 'too-large'
              : res.status === 507
                ? 'full'
                : 'failed';
        onSettled?.(outcome === 'stored', outcome);
      })
      .catch(() => onSettled?.(false, 'failed'));
  }, debounceMs);
  state.pendingTimers.set(timerKey, timer);
}

export function hydrateFromAccountCloud<T>(options: {
  readonly extensionId: string;
  readonly key: string;
  readonly applyRemote: (remote: T, accountId: string) => void;
}): () => void {
  const safeKey = sanitizeCloudKey(options.key);
  let disposed = false;
  const run = () => {
    if (disposed || !isBackgroundSyncActive()) return;
    const session = currentAccountSession();
    if (!session.accountId) return;
    const state = cloudState();
    const epochKey = `${session.identityEpoch}:${options.extensionId}:${safeKey}`;
    if (state.hydratedEpochs.has(epochKey)) return;
    const existing = state.inflightHydrations.get(epochKey) as Promise<CloudRead<T>> | undefined;
    const req = existing ?? fetchAccountCloudValue<T>(options.extensionId, safeKey, session.signal);
    if (!existing) {
      state.inflightHydrations.set(epochKey, req);
    }
    void req
      .then((read) => {
        if (state.inflightHydrations.get(epochKey) === req) {
          state.inflightHydrations.delete(epochKey);
        }
        if (disposed || currentAccountSession().identityEpoch !== session.identityEpoch) return;
        if (!read.answered) return;
        if (read.value !== null && read.value !== undefined) {
          options.applyRemote(read.value, session.accountId!);
        }
        state.hydratedEpochs.add(epochKey);
      })
      .catch(() => {
        if (state.inflightHydrations.get(epochKey) === req) {
          state.inflightHydrations.delete(epochKey);
        }
      });
  };
  run();
  const stop = subscribeAccountSession(run);
  return () => {
    disposed = true;
    stop();
  };
}

export async function flushAccountCloudHydrationsForTests(): Promise<void> {
  const state = cloudState();
  while (state.inflightHydrations.size > 0) {
    await Promise.allSettled([...state.inflightHydrations.values()]);
  }
}

export function resetAccountCloudStorageForTests(): void {
  const state = cloudState();
  for (const timer of state.pendingTimers.values()) clearTimeout(timer);
  state.pendingTimers.clear();
  state.hydratedEpochs.clear();
  state.inflightHydrations.clear();
  state.testModeEnabled = false;
  void safeLocalStorage();
}
