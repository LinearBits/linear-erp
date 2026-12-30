import { describe, expect, it } from 'vitest';
import { parseMarkdown } from './markdown';
import {
  buildSearchIndex,
  groupHits,
  queryTerms,
  searchIndex,
  snippetOf,
  type SearchHit,
} from './search';

function source(key: string, title: string, markdown: string) {
  return {
    key,
    title,
    group: 'Linear ERP',
    blocks: parseMarkdown(markdown).blocks,
  };
}

const index = buildSearchIndex([
  source(
    'erp/intro',
    'Backend Documentation',
    '# Backend Documentation\n\nGo modular monolith.\n\n## Deploy\n\nShip to Railway with healthchecks.',
  ),
  source(
    'trading/arch',
    'Trading Architecture',
    '# Trading\n\n## Graph\n\nApache AGE graph on PostgreSQL. Railway hosts it too.',
  ),
  source('ops/tags', 'Tagging', 'Release tags mark every deploy.'),
]);

describe('searchIndex', () => {
  it('matches a phrase within a single field and can skip body text', () => {
    expect(searchIndex(index, 'railway healthchecks', { exact: true })).toEqual([]);
    expect(searchIndex(index, 'apache age', { exact: true })).toHaveLength(1);
    expect(searchIndex(index, 'apache age', { headingsOnly: true })).toEqual([]);
    expect(
      searchIndex(index, 'backend documentation', { headingsOnly: true, exact: true }),
    ).toHaveLength(1);
  });

  it('requires every term and opens the matching section', () => {
    const hits = searchIndex(index, 'railway healthchecks');
    expect(hits.map((hit) => [hit.key, hit.anchor])).toEqual([['erp/intro', 'deploy']]);
    expect(hits[0]?.heading).toBe('Deploy');
  });

  it('ranks title matches above body matches', () => {
    const hits = searchIndex(index, 'architecture');
    expect(hits[0]?.key).toBe('trading/arch');
    expect(searchIndex(index, 'railway').map((hit) => hit.key)).toHaveLength(2);
  });

  it('limits results and ignores empty queries', () => {
    expect(searchIndex(index, 'tags').map((hit) => hit.key)).toEqual(['ops/tags']);
    expect(searchIndex(index, 'railway', { limit: 1 })).toHaveLength(1);
    expect(searchIndex(index, '  ')).toEqual([]);
    expect(index.size).toBe(3);
  });
});

describe('query and snippet', () => {
  it('normalises terms', () => {
    expect(queryTerms('  "Apache", AGE; age ')).toEqual(['apache', 'age']);
  });

  it('marks every term in a window around the first match', () => {
    const parts = snippetOf('Apache AGE graph on PostgreSQL. Railway hosts it too.', [
      'railway',
      'graph',
    ]);
    expect(parts.filter((part) => part.mark).map((part) => part.text)).toEqual([
      'graph',
      'Railway',
    ]);
    expect(parts.map((part) => part.text).join('')).toBe(
      'Apache AGE graph on PostgreSQL. Railway hosts it too.',
    );
    const long = `${'word '.repeat(80)}needle ${'tail '.repeat(80)}`.trim();
    const window = snippetOf(long, ['needle'], 60);
    expect(window[0]?.text).toBe('…');
    expect(window.at(-1)?.text).toBe('…');
    expect(window.some((part) => part.mark && part.text === 'needle')).toBe(true);
  });
});

describe('groupHits', () => {
  const hit = (key: string, group: string): SearchHit => ({
    key,
    title: key,
    group,
    anchor: undefined,
    heading: undefined,
    snippet: [],
    score: 1,
  });

  it('orders sections by their best hit and keeps hit rank and flat position', () => {
    const groups = groupHits([
      hit('a', 'ERP'),
      hit('b', 'Learn'),
      hit('c', 'ERP'),
      hit('d', 'Tools'),
    ]);
    expect(
      groups.map((group) => [group.group, group.hits.map((h) => h.key), group.offset]),
    ).toEqual([
      ['ERP', ['a', 'c'], 0],
      ['Learn', ['b'], 2],
      ['Tools', ['d'], 3],
    ]);
    expect(groupHits([])).toEqual([]);
  });
});
