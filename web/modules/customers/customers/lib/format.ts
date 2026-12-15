import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDate as formatKitDate } from '@erp/kit/format';

/**
 * A timestamp or a bare calendar day as a medium date. A bare day
 * (`2026-11-28`) is a calendar day, so it is never shifted by the browser's
 * zone. Anything that is not a date gives `empty`.
 */
export function formatDate(value: unknown, empty = '—'): string {
  return (typeof value === 'string' && formatKitDate(value)) || empty;
}

/** The customer 360 profile (`/customers/profile?id=…`). */
export function profilePath(id: string): string {
  return `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(id)}`;
}

/** A sales document opens on its own page (`/sales/invoice?id=…`). */
export const salesDocumentPath = (page: string) => (record: ErpRecord) =>
  `${erpModulePath('sales', page)}?id=${encodeURIComponent(String(record.id ?? ''))}`;

/** A record that opens in its surface's record sheet (`/pos/sales?record=…`). */
export const recordSheetPath = (module: string, surface: string) => (record: ErpRecord) =>
  `${erpModulePath(module, surface)}?record=${encodeURIComponent(String(record.id ?? ''))}`;
