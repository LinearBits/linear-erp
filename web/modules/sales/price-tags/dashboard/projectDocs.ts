import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import type { ProjectDoc } from '../lib/types';
import { loadProject } from '../store/persistence';

export interface DocCache {
  get(id: string, stamp: string): ProjectDoc | null;
  forget(id: string): void;
  clear(): void;
}

export function createDocCache(load: (id: string) => ProjectDoc | null, limit = 60): DocCache {
  const entries = new Map<string, { stamp: string; doc: ProjectDoc | null }>();
  return {
    get(id, stamp) {
      const hit = entries.get(id);
      if (hit && hit.stamp === stamp) {
        entries.delete(id);
        entries.set(id, hit);
        return hit.doc;
      }
      const doc = load(id);
      entries.delete(id);
      entries.set(id, { stamp, doc });
      while (entries.size > limit) {
        const oldest = entries.keys().next().value;
        if (oldest === undefined) break;
        entries.delete(oldest);
      }
      return doc;
    },
    forget(id) {
      entries.delete(id);
    },
    clear() {
      entries.clear();
    },
  };
}

const PROJECT_DOC_STORE_TOKEN = createRuntimeToken<DocCache>('erp:price-tags:project-doc-store');

export function getProjectDocCache(runtime: AppRuntime): DocCache {
  return runtime.get(PROJECT_DOC_STORE_TOKEN, (rt) => {
    const cache = createDocCache(loadProject);
    rt.onAccountReset(() => {
      cache.clear();
    });
    return cache;
  });
}

export function useProjectDocCache(): DocCache {
  return getProjectDocCache(useAppRuntime());
}
