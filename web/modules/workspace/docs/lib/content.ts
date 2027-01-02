import { memoizePure } from '@/lib/utils/pureMemo';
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

const parseDoc = memoizePure(parseMarkdown);

/** Cache successful parses only, so a failed import or parse can be retried. */
export async function loadDoc(id: string): Promise<ParsedMarkdown | undefined> {
  const load = docFiles[`${DOC_PREFIX}${id}.md`];
  return load ? parseDoc(await load()) : undefined;
}

const DOCS_IN_FLIGHT = 8;

export async function loadSearchIndex(signal?: AbortSignal): Promise<SearchIndex> {
  const sources: SearchSource[] = [];
  for (let start = 0; start < DOC_CATALOG.length; start += DOCS_IN_FLIGHT) {
    signal?.throwIfAborted();
    const entries = DOC_CATALOG.slice(start, start + DOCS_IN_FLIGHT);
    const documents = await Promise.all(entries.map((entry) => loadDoc(entry.id)));
    entries.forEach((entry, i) => {
      const parsed = documents[i];
      if (!parsed) return;
      const section = sectionOf(entry.id);
      sources.push({
        key: entry.id,
        title: entry.title,
        group: sectionById(section)?.label ?? section,
        blocks: parsed.blocks,
      });
    });
  }
  signal?.throwIfAborted();
  return buildSearchIndex(sources);
}
