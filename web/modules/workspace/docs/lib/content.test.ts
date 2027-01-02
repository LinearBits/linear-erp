import { expect, it, vi } from 'vitest';
import { DOC_CATALOG } from '../content/catalog';
import { loadDoc, loadSearchIndex } from './content';
import { parseMarkdown } from './markdown';

vi.mock('./markdown', async (original) => {
  const actual = await original<typeof import('./markdown')>();
  return { ...actual, parseMarkdown: vi.fn(actual.parseMarkdown) };
});

it('retries a failed parse and reuses successful results', async () => {
  vi.mocked(parseMarkdown).mockImplementationOnce(() => {
    throw new Error('failed to parse');
  });
  const id = DOC_CATALOG[0]!.id;
  await expect(loadDoc(id)).rejects.toThrow('failed to parse');
  const parsed = await loadDoc(id);
  expect(parsed?.title).toBe(DOC_CATALOG[0]!.title);
  expect(await loadDoc(id)).toBe(parsed);
});

it('does not retain a rejected index after an interrupted search', async () => {
  vi.mocked(parseMarkdown).mockImplementationOnce(() => {
    throw new Error('interrupted');
  });
  await expect(loadSearchIndex()).rejects.toThrow('interrupted');
  await expect(loadSearchIndex()).resolves.toMatchObject({ size: DOC_CATALOG.length });
});

it('stops before loading documents for an abandoned search', async () => {
  const request = new AbortController();
  request.abort();
  await expect(loadSearchIndex(request.signal)).rejects.toMatchObject({ name: 'AbortError' });
  expect(parseMarkdown).not.toHaveBeenCalled();
});
