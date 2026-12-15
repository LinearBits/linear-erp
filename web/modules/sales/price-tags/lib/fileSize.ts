import { formatDecimal } from '@erp/kit/format';

/** A file or storage size in B, KB or MB, as the dashboard and import dialogs show it. */
export function formatBytes(bytes: number): string {
  const value = Number.isFinite(bytes) && bytes > 0 ? Math.floor(bytes) : 0;
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${Math.round(value / 1024)} KB`;
  return `${formatDecimal(value / (1024 * 1024), 1)} MB`;
}
