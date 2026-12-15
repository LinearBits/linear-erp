import type { ErpRecord } from '@erp/kit/entity';

/** A record's string field, or '' when it holds anything else. */
export function recordText(record: ErpRecord | undefined, key: string): string {
  const value = record?.[key];
  return typeof value === 'string' ? value : '';
}
