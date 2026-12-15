import { importChunk } from './chunkLoad';

export interface ZipEntry {
  name: string;
  blob: Blob;
}

const WINDOWS_DEVICE_NAME = /^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])$/i;

export function uniqueEntryName(taken: Set<string>, base: string, ext: string): string {
  const suffix = ext.replace(/^\.+/, '').trim();
  const trimmed = base.trim();
  const stem =
    trimmed === '' ? 'file' : WINDOWS_DEVICE_NAME.test(trimmed) ? `${trimmed}-file` : trimmed;
  const withExt = (name: string): string => (suffix === '' ? name : `${name}.${suffix}`);

  let candidate = withExt(stem);
  let counter = 2;
  while (taken.has(candidate)) {
    candidate = withExt(`${stem}-${counter}`);
    counter += 1;
  }
  taken.add(candidate);
  return candidate;
}

export async function buildZip(entries: ZipEntry[]): Promise<Blob> {
  if (entries.length === 0) throw new Error('There are no files to put in the ZIP.');

  const { default: JSZip } = await importChunk(() => import('jszip'));
  const zip = new JSZip();
  for (const entry of entries) {
    zip.file(entry.name, new Uint8Array(await entry.blob.arrayBuffer()));
  }

  return zip.generateAsync({
    type: 'blob',
    mimeType: 'application/zip',
    compression: 'DEFLATE',
    compressionOptions: { level: 6 },
  });
}
