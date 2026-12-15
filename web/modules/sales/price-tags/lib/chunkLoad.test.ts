import { describe, expect, it } from 'vitest';
import { CHUNK_LOAD_MESSAGE, importChunk, isChunkLoadError } from './chunkLoad';

describe('isChunkLoadError', () => {
  it('recognises how each engine reports a missing build file', () => {
    const messages = [
      'Failed to fetch dynamically imported module: https://x/assets/jszip-a1b2c3.js',
      'Importing a module script failed.',
      'error loading dynamically imported module',
      'Failed to fetch',
    ];
    for (const message of messages) {
      expect(isChunkLoadError(new Error(message))).toBe(true);
    }
    const named = new Error('boom');
    named.name = 'ChunkLoadError';
    expect(isChunkLoadError(named)).toBe(true);
  });

  it('leaves real export failures alone', () => {
    expect(isChunkLoadError(new Error('There are no files to put in the ZIP.'))).toBe(false);
    expect(isChunkLoadError('Failed to fetch')).toBe(false);
    expect(isChunkLoadError(null)).toBe(false);
  });
});

describe('importChunk', () => {
  it('passes the module through when it loads', async () => {
    await expect(importChunk(async () => ({ ok: 1 }))).resolves.toEqual({
      ok: 1,
    });
  });

  it('replaces a build-file URL with something a shopper can act on', async () => {
    await expect(
      importChunk(() =>
        Promise.reject(
          new Error(
            'Failed to fetch dynamically imported module: https://x/assets/jszip-a1b2c3.js',
          ),
        ),
      ),
    ).rejects.toThrow(CHUNK_LOAD_MESSAGE);
    expect(CHUNK_LOAD_MESSAGE).not.toMatch(/\.js|http/);
  });

  it('rethrows anything that is not a load failure untouched', async () => {
    const real = new Error('The PDF ran out of memory.');
    await expect(importChunk(() => Promise.reject(real))).rejects.toBe(real);
  });
});
