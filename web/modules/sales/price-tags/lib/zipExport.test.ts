import { describe, it, expect } from 'vitest';
import { buildZip, uniqueEntryName } from './zipExport';

describe('uniqueEntryName', () => {
  it('suffixes colliding names and reserves each one', () => {
    const taken = new Set<string>();
    expect(uniqueEntryName(taken, 'tag', 'png')).toBe('tag.png');
    expect(uniqueEntryName(taken, 'tag', 'png')).toBe('tag-2.png');
    expect(uniqueEntryName(taken, 'tag', 'png')).toBe('tag-3.png');
    expect(taken).toEqual(new Set(['tag.png', 'tag-2.png', 'tag-3.png']));
  });

  it('keeps different extensions apart', () => {
    const taken = new Set<string>();
    expect(uniqueEntryName(taken, 'tag', 'png')).toBe('tag.png');
    expect(uniqueEntryName(taken, 'tag', 'pdf')).toBe('tag.pdf');
    expect(uniqueEntryName(taken, 'tag', 'pdf')).toBe('tag-2.pdf');
  });

  it('renames Windows device names that cannot be extracted', () => {
    const taken = new Set<string>();
    expect(uniqueEntryName(taken, 'aux', 'png')).toBe('aux-file.png');
    expect(uniqueEntryName(taken, 'CON', 'png')).toBe('CON-file.png');
    expect(uniqueEntryName(taken, 'com1', 'pdf')).toBe('com1-file.pdf');
    expect(uniqueEntryName(taken, 'lpt9', 'png')).toBe('lpt9-file.png');
    expect(uniqueEntryName(taken, 'nul', '')).toBe('nul-file');
    expect(uniqueEntryName(taken, 'aux', 'png')).toBe('aux-file-2.png');
    expect(uniqueEntryName(taken, 'auxiliary', 'png')).toBe('auxiliary.png');
    expect(uniqueEntryName(taken, 'com10', 'png')).toBe('com10.png');
  });

  it('tolerates a dotted extension, blank base and pre-seeded names', () => {
    const taken = new Set<string>(['milk.png']);
    expect(uniqueEntryName(taken, 'milk', '.png')).toBe('milk-2.png');
    expect(uniqueEntryName(taken, '   ', 'png')).toBe('file.png');
    expect(uniqueEntryName(new Set<string>(), 'notes', '')).toBe('notes');
  });
});

describe('buildZip', () => {
  it('packs every entry into one zip blob', async () => {
    const blob = await buildZip([
      { name: 'a.txt', blob: new Blob(['first']) },
      { name: 'b.txt', blob: new Blob(['second']) },
    ]);

    expect(blob.type).toBe('application/zip');
    expect(blob.size).toBeGreaterThan(0);

    const { default: JSZip } = await import('jszip');
    const read = await JSZip.loadAsync(await blob.arrayBuffer());
    expect(Object.keys(read.files).sort()).toEqual(['a.txt', 'b.txt']);
    expect(await read.file('a.txt')?.async('string')).toBe('first');
    expect(await read.file('b.txt')?.async('string')).toBe('second');
  });

  it('refuses to build an empty archive', async () => {
    await expect(buildZip([])).rejects.toThrow(/no files/i);
  });
});
