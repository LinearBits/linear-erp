/** The part of IndexedDB the till's small stores use, in memory, for tests. */

type Row = { key: string; value: unknown };

class Request {
  result: unknown;
  error: unknown = null;
  onsuccess: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onupgradeneeded: (() => void) | null = null;
}

const later = (run: () => void) => void setTimeout(run, 0);

export function memoryIndexedDb() {
  const databases = new Map<
    string,
    Map<string, { keyPath?: string; rows: Map<string, unknown> }>
  >();
  const range = (lo: string, hi: string) => ({ has: (key: string) => key >= lo && key <= hi });

  const open = (name: string) => {
    const req = new Request();
    later(() => {
      const fresh = !databases.has(name);
      const stores = databases.get(name) ?? new Map();
      databases.set(name, stores);
      req.result = {
        close: () => undefined,
        objectStoreNames: { contains: (store: string) => stores.has(store) },
        createObjectStore: (store: string, options?: { keyPath?: string }) =>
          stores.set(store, { ...options, rows: new Map() }),
        transaction: () => {
          const tx: Record<string, unknown> = { error: null };
          let pending = 0;
          const settle = () =>
            later(() => {
              if (pending === 0) (tx['oncomplete'] as (() => void) | undefined)?.();
            });
          const run = (work: () => unknown) => {
            const r = new Request();
            pending += 1;
            later(() => {
              r.result = work();
              r.onsuccess?.();
              pending -= 1;
              settle();
            });
            return r;
          };
          settle();
          tx['objectStore'] = (store: string) => {
            const { rows, keyPath } = stores.get(store)!;
            const keyOf = (value: unknown, key?: string) =>
              key ?? String((value as Record<string, unknown>)[keyPath ?? '']);
            return {
              get: (key: string) => run(() => rows.get(key)),
              getAll: () => run(() => [...rows.values()]),
              put: (value: unknown, key?: string) => run(() => rows.set(keyOf(value, key), value)),
              add: (value: unknown, key?: string) => run(() => rows.set(keyOf(value, key), value)),
              delete: (key: string | ReturnType<typeof range>) =>
                run(() => {
                  for (const at of [...rows.keys()])
                    if (typeof key === 'string' ? at === key : key.has(at)) rows.delete(at);
                }),
              openCursor: () => {
                const all: Row[] = [...rows].map(([key, value]) => ({ key, value }));
                let at = 0;
                const r = new Request();
                const step = () => {
                  pending += 1;
                  later(() => {
                    const row = all[at];
                    r.result = row
                      ? {
                          value: row.value,
                          delete: () => rows.delete(row.key),
                          update: (value: unknown) => rows.set(row.key, value),
                          continue: () => {
                            at += 1;
                            step();
                          },
                        }
                      : null;
                    r.onsuccess?.();
                    pending -= 1;
                    settle();
                  });
                };
                step();
                return r;
              },
            };
          };
          return tx;
        },
      };
      if (fresh) req.onupgradeneeded?.();
      req.onsuccess?.();
    });
    return req;
  };
  return { indexedDB: { open }, IDBKeyRange: { bound: range } };
}
