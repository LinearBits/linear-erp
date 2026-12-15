import { sortRowsBy } from '@erp/kit/sort';
import type { ApiKey } from '../api';

/** The orders the API keys table offers (`-` for descending), kept in `?sort=`. */
export const API_KEY_SORTS = ['name', '-name', 'used', '-used', 'expires', '-expires'] as const;
export type ApiKeySort = (typeof API_KEY_SORTS)[number];

const time = (value: string): number => (value ? Date.parse(value) : Number.NaN);

/**
 * Keys in the chosen order; the server's order when there is none. A key that
 * was never used or never expires sorts last in either direction.
 */
export function sortApiKeys(keys: readonly ApiKey[], sort: ApiKeySort | ''): readonly ApiKey[] {
  return sortRowsBy(keys, sort, {
    name: (key) => key.name,
    used: (key) => time(key.lastUsedAt),
    expires: (key) => time(key.expiresAt),
  });
}
