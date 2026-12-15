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

const parsedDocs = new Map<string, Promise<ParsedMarkdown | undefined>>();
const readyDocs = new Map<string, ParsedMarkdown | undefined>();

/** A doc's parsed Markdown, loaded once per session. */
export function loadDoc(id: string): Promise<ParsedMarkdown | undefined> {
  let pending = parsedDocs.get(id);
  if (!pending) {
    const load = docFiles[`${DOC_PREFIX}${id}.md`];
    pending = (load ? load().then(parseMarkdown) : Promise.resolve(undefined)).then((parsed) => {
      readyDocs.set(id, parsed);
      return parsed;
    });
    pending.catch(() => parsedDocs.delete(id));
    parsedDocs.set(id, pending);
  }
  return pending;
}

/** A doc already loaded this session (so a revisit paints without a loading frame). */
export function peekDoc(id: string): { readonly value: ParsedMarkdown | undefined } | undefined {
  return readyDocs.has(id) ? { value: readyDocs.get(id) } : undefined;
}

let searchIndex: Promise<SearchIndex> | null = null;
let readyIndex: SearchIndex | undefined;

export function peekSearchIndex(): { readonly value: SearchIndex } | undefined {
  return readyIndex ? { value: readyIndex } : undefined;
}

/** Every doc as one search index, built on first use. */
export function loadSearchIndex(): Promise<SearchIndex> {
  if (!searchIndex) {
    searchIndex = Promise.all(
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
    ).then((docs) => {
      readyIndex = buildSearchIndex(docs.filter((doc): doc is SearchSource => doc !== null));
      return readyIndex;
    });
    searchIndex.catch(() => {
      searchIndex = null;
    });
  }
  return searchIndex;
}
