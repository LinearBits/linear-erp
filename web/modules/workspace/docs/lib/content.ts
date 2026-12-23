import { memoizePure, once } from '@/lib/utils/pureMemo';
import { DOC_CATALOG } from '../content/catalog';
import { parseMarkdown, type ParsedMarkdown } from './markdown';
import { buildSearchIndex, type SearchIndex, type SearchSource } from './search';
import { sectionById } from './sections';
import { sectionOf } from './tree';

const DOC_PREFIX = '../content/docs/';

const docFiles = import.meta.glob<string>('../content/docs/**/*.md', {
  query: '?raw',
  import: 'default',
});

/** Doc ids that have a Markdown file (`catalog.test.ts` holds these equal to the catalog). */
export function docFileIds(): string[] {
  return Object.keys(docFiles).map((path) => path.slice(DOC_PREFIX.length, -'.md'.length));
}

const loadDocMemo = memoizePure((id: string): Promise<ParsedMarkdown | undefined> => {
  const load = docFiles[`${DOC_PREFIX}${id}.md`];
  return load ? load().then(parseMarkdown) : Promise.resolve(undefined);
});

/** A doc's parsed Markdown, loaded once per session. */
export function loadDoc(id: string): Promise<ParsedMarkdown | undefined> {
  return loadDocMemo(id);
}

/** A doc already loaded this session (TanStack Query caches loaded docs in `useLoaded`). */
export function peekDoc(_id: string): { readonly value: ParsedMarkdown | undefined } | undefined {
  return undefined;
}

export function peekSearchIndex(): { readonly value: SearchIndex } | undefined {
  return undefined;
}

/** Every doc as one search index, built on first use. */
export const loadSearchIndex = once((): Promise<SearchIndex> =>
  Promise.all(
    DOC_CATALOG.map(async (entry): Promise<SearchSource | null> => {
      const parsed = await loadDoc(entry.id);
      if (!parsed) return null;
      return {
        key: entry.id,
        title: entry.title,
        group: sectionById(sectionOf(entry.id))?.label ?? sectionOf(entry.id),
        blocks: parsed.blocks,
      };
    }),
  ).then((docs) => buildSearchIndex(docs.filter((doc): doc is SearchSource => doc !== null))),
);
