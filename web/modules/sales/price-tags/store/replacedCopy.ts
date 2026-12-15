import { accountLocalKey } from '@/lib/persistence/moduleState';
import { removeKey, storageAvailable } from '../lib/storage';

/**
 * The stored copy of the open project that a newer one from the cloud
 * replaced. It is kept until the user picks one of the two, so closing the
 * tab before choosing does not lose the copy this browser held.
 */
function replacedKey(id: string, accountId?: string | null): string {
  return accountLocalKey(`lb.erp.price-tags.project-replaced:${id}:v1`, accountId);
}

/** False when storage has no room for it. */
export function keepReplaced(id: string, raw: string, accountId?: string | null): boolean {
  if (!storageAvailable()) return false;
  try {
    window.localStorage.setItem(replacedKey(id, accountId), raw);
    return true;
  } catch {
    return false;
  }
}

export function readReplaced(id: string): unknown {
  if (!storageAvailable()) return null;
  try {
    return JSON.parse(window.localStorage.getItem(replacedKey(id)) ?? 'null');
  } catch {
    return null;
  }
}

export function dropReplaced(id: string, accountId?: string | null): void {
  removeKey(replacedKey(id, accountId));
}
