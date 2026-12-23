import { formatDecimal } from './format';

/** A file size as people read it: 820 KB, 1.4 MB. */
export function fileSizeLabel(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const kb = bytes / 1024;
  if (kb < 1000) return `${formatDecimal(Math.max(1, kb), 0)} KB`;
  return `${formatDecimal(kb / 1024, 1)} MB`;
}
