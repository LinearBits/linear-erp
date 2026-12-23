import type { JSX } from 'react';
import { FileUpIcon, ImagePlusIcon } from 'lucide-react';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';

export const SORT_STORAGE_KEY = 'lb.erp.price-tags.product-sort:v1';
export const VIEW_MODE_STORAGE_KEY = 'lb.erp.price-tags.product-view-mode:v1';

/** A list choice remembered in this browser, or the fallback when storage is blocked. */
export function loadChoice<T extends string>(
  key: string,
  accepts: (value: unknown) => value is T,
  fallback: T,
): T {
  try {
    if (typeof window === 'undefined') return fallback;
    const stored = readAccountLocalItem(window.localStorage, key);
    return accepts(stored) ? stored : fallback;
  } catch {
    return fallback;
  }
}

export function saveChoice(key: string, value: string): void {
  try {
    window.localStorage.setItem(accountLocalKey(key), value);
  } catch {
    // Storage can be blocked; the choice simply is not remembered.
  }
}

/** What a file drag over the panel will do, shown while it is held there. */
export function ProductsDropCard({ kind }: { kind: 'photos' | 'prices' }): JSX.Element {
  const photos = kind === 'photos';
  return (
    <div className="products-panel__drop" aria-hidden="true">
      <div className="products-panel__drop-card">
        <span className="import-drop__icon">
          {photos ? <ImagePlusIcon size={20} /> : <FileUpIcon size={20} />}
        </span>
        <strong>{photos ? 'Drop photos to match them' : 'Drop a price list to import it'}</strong>
        <span>
          {photos
            ? 'By barcode, SKU or product name in each file name'
            : 'A CSV or TSV from Excel, Google Sheets or your POS'}
        </span>
      </div>
    </div>
  );
}
