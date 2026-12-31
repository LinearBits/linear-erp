import { configure } from '@testing-library/dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach } from 'vitest';
import { createAppRuntime, registerQueryRuntime } from './lib/runtime/createAppRuntime';
import { installAppRuntime } from './lib/runtime/currentAppRuntime';

registerQueryRuntime({
  createClient: () =>
    new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    }),
  Provider: QueryClientProvider,
});

configure({ asyncUtilTimeout: 10_000 });

function createMemoryStorage(): Storage {
  const values = new Map<string, string>();
  return {
    get length() {
      return values.size;
    },
    clear() {
      values.clear();
    },
    getItem(key: string) {
      return values.get(key) ?? null;
    },
    key(index: number) {
      return Array.from(values.keys())[index] ?? null;
    },
    removeItem(key: string) {
      values.delete(key);
    },
    setItem(key: string, value: string) {
      values.set(key, value);
    },
  };
}

function hasStorageApi(storage: Storage | null | undefined): storage is Storage {
  return (
    Boolean(storage) &&
    typeof storage?.clear === 'function' &&
    typeof storage.getItem === 'function' &&
    typeof storage.setItem === 'function' &&
    typeof storage.removeItem === 'function'
  );
}

const windowStorage = typeof window === 'undefined' ? null : window.localStorage;
if (!hasStorageApi(windowStorage)) {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: createMemoryStorage(),
  });
}

const windowSessionStorage = typeof window === 'undefined' ? null : window.sessionStorage;
if (!hasStorageApi(windowSessionStorage)) {
  Object.defineProperty(globalThis, 'sessionStorage', {
    configurable: true,
    value: createMemoryStorage(),
  });
}

afterEach(() => {
  installAppRuntime(createAppRuntime());
});
