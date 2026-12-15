import type { ErpRecord } from '@erp/kit/entity';

/** A record's text field, trimmed; '' when it is missing or not text. */
export function textOf(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

/** What went wrong, for a toast or a form error. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
