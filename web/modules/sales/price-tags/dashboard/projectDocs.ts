import type { ProjectDoc } from '../types';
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

export const projectDocCache = createDocCache(loadProject);
