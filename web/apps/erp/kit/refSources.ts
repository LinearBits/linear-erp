import type { ErpRecord } from './entity';

/**
 * Where a `ref` field finds its records when the entity API is the wrong
 * place: a narrower lookup the people filling the field may use without the
 * entity's view right (the members a task can be assigned to, without
 * `users:view`). A module registers one under a name of its own and puts
 * that name in the field's `refEntity`; the picker searches and labels
 * through it. Each record needs an `id` and a label field (`name`).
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

const sources = new Map<string, RefSource>();

export function registerRefSource(name: string, source: RefSource): void {
  sources.set(name, source);
}

/** The source registered under `name`, if any; else the field reads the entity `name`. */
export function refSource(name: string): RefSource | undefined {
  return sources.get(name);
}
