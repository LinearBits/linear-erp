import { describe, expect, it } from 'vitest';
import JSZip from 'jszip';
import {
  checkZipDirectory,
  DEFAULT_ZIP_LIMITS,
  inspectZip,
  readZipDirectory,
  ZipProblem,
} from './zipInspect';

async function zipOf(
  files: Record<string, string | Uint8Array>,
  options: Parameters<JSZip['generateAsync']>[0] = { type: 'uint8array' },
): Promise<ArrayBuffer> {
  const zip = new JSZip();
  for (const [name, content] of Object.entries(files)) zip.file(name, content);
  const bytes = (await zip.generateAsync({
    ...options,
    type: 'uint8array',
  })) as Uint8Array;
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
}

describe('readZipDirectory', () => {
  it('lists every entry with its sizes', async () => {
    const buffer = await zipOf({
      '[Content_Types].xml': '<Types/>',
      'xl/workbook.xml': '<workbook/>',
    });
    const directory = readZipDirectory(buffer);
    // JSZip writes a directory entry for each folder, which the reader lists too.
    expect(directory.entries.map((entry) => entry.name).sort()).toEqual([
      '[Content_Types].xml',
      'xl/',
      'xl/workbook.xml',
    ]);
    expect(directory.totalUncompressed).toBe('<Types/>'.length + '<workbook/>'.length);
    expect(directory.entries.every((entry) => !entry.encrypted)).toBe(true);
  });

  it('reads a stored (uncompressed) archive too', async () => {
    const buffer = await zipOf(
      { 'a.txt': 'hello' },
      {
        type: 'uint8array',
        compression: 'STORE',
      },
    );
    const directory = readZipDirectory(buffer);
    expect(directory.entries[0]).toMatchObject({
      name: 'a.txt',
      method: 0,
      uncompressedSize: 5,
    });
  });

  it('refuses anything that is not a zip', () => {
    const bytes = new TextEncoder().encode('not a zip file at all, honestly');
    expect(() => readZipDirectory(bytes.buffer as ArrayBuffer)).toThrow(ZipProblem);
    expect(() => readZipDirectory(new ArrayBuffer(4))).toThrow(/isn’t a workbook/);
  });

  it('refuses a truncated archive', async () => {
    const buffer = await zipOf({ 'xl/workbook.xml': '<workbook/>' });
    // Cutting the tail off removes the end-of-central-directory record.
    expect(() => readZipDirectory(buffer.slice(0, buffer.byteLength - 8))).toThrow(ZipProblem);
  });

  it('finds the directory behind a trailing comment', async () => {
    const zip = new JSZip();
    zip.file('a.txt', 'hi');
    const bytes = (await zip.generateAsync({
      type: 'uint8array',
      comment: 'price list from the POS',
    })) as Uint8Array;
    const directory = readZipDirectory(
      bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer,
    );
    expect(directory.entries).toHaveLength(1);
  });
});

describe('checkZipDirectory', () => {
  const entry = (
    over: Partial<{
      name: string;
      compressedSize: number;
      uncompressedSize: number;
      method: number;
      encrypted: boolean;
    }> = {},
  ) => ({
    name: 'xl/worksheets/sheet1.xml',
    compressedSize: 100,
    uncompressedSize: 1000,
    method: 8,
    encrypted: false,
    ...over,
  });

  it('accepts an ordinary workbook', () => {
    expect(() =>
      checkZipDirectory({
        entries: [entry()],
        totalCompressed: 100,
        totalUncompressed: 1000,
      }),
    ).not.toThrow();
  });

  it('refuses a password-protected workbook by name', () => {
    expect(() =>
      checkZipDirectory({
        entries: [entry({ encrypted: true })],
        totalCompressed: 100,
        totalUncompressed: 1000,
      }),
    ).toThrow(/password-protected/);
  });

  it('refuses a compression it cannot inflate', () => {
    expect(() =>
      checkZipDirectory({
        entries: [entry({ method: 14 })],
        totalCompressed: 100,
        totalUncompressed: 1000,
      }),
    ).toThrow(/compression this browser can’t open/);
  });

  it('refuses too many parts', () => {
    const entries = Array.from({ length: DEFAULT_ZIP_LIMITS.maxEntries + 1 }, () => entry());
    expect(() =>
      checkZipDirectory({
        entries,
        totalCompressed: 1,
        totalUncompressed: 1,
      }),
    ).toThrow(/far more than a price list needs/);
  });

  it('refuses a zip bomb before anything is inflated', () => {
    expect(() =>
      checkZipDirectory({
        entries: [entry({ compressedSize: 900, uncompressedSize: 4 * 1024 ** 3 })],
        totalCompressed: 900,
        totalUncompressed: 4 * 1024 ** 3,
      }),
    ).toThrow(/too big to open here/);
    // Under the per-entry cap but expanding far beyond any real workbook.
    expect(() =>
      checkZipDirectory({
        entries: [entry({ compressedSize: 1_000, uncompressedSize: 30 * 1024 * 1024 })],
        totalCompressed: 1_000,
        totalUncompressed: 30 * 1024 * 1024,
      }),
    ).toThrow(/expands far more than a workbook should/);
  });

  it('lets a normal, well-compressing workbook through the ratio check', () => {
    // 2 MB of XML from 40 KB is a 50× ratio, which real sheets reach.
    expect(() =>
      checkZipDirectory({
        entries: [entry({ compressedSize: 40_000, uncompressedSize: 2 * 1024 * 1024 })],
        totalCompressed: 40_000,
        totalUncompressed: 2 * 1024 * 1024,
      }),
    ).not.toThrow();
  });

  it('refuses an empty archive', () => {
    expect(() =>
      checkZipDirectory({
        entries: [],
        totalCompressed: 0,
        totalUncompressed: 0,
      }),
    ).toThrow(/empty/);
  });
});

describe('inspectZip', () => {
  it('reads and vets in one step', async () => {
    const buffer = await zipOf({ 'xl/workbook.xml': '<workbook/>' });
    expect(inspectZip(buffer).entries.map((entry) => entry.name)).toContain('xl/workbook.xml');
  });
});
