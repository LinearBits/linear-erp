import { readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { docFileIds, loadDoc, loadSearchIndex } from '../lib/content';
import { parseMarkdown } from '../lib/markdown';
import { DOC_SECTIONS } from '../lib/sections';
import { flattenTree, sectionOf, sectionTree } from '../lib/tree';
import { DOC_CATALOG } from './catalog';

const docsRoot = new URL('./docs/', import.meta.url);

function markdownFiles(root: URL, prefix = ''): string[] {
  return readdirSync(new URL(prefix, root), { withFileTypes: true }).flatMap((entry) => {
    if (entry.isDirectory()) return markdownFiles(root, `${prefix}${entry.name}/`);
    return entry.name.endsWith('.md') ? [`${prefix}${entry.name}`] : [];
  });
}

const docFiles = markdownFiles(docsRoot);
const allSources = docFiles.map(
  (file) => [`docs/${file}`, readFileSync(new URL(file, docsRoot), 'utf8')] as const,
);

describe('docs catalog', () => {
  it('lists every Markdown file once, with its title and sidebar position', () => {
    const expected = docFiles
      .map((file) => {
        const parsed = parseMarkdown(readFileSync(new URL(file, docsRoot), 'utf8'));
        const position = parsed.data.sidebar_position;
        return {
          id: file.slice(0, -'.md'.length),
          title: parsed.title,
          position: typeof position === 'number' ? position : undefined,
        };
      })
      .sort((a, b) => a.id.localeCompare(b.id));
    const actual = [...DOC_CATALOG].sort((a, b) => a.id.localeCompare(b.id));
    expect(actual).toEqual(expected);
    expect(new Set(DOC_CATALOG.map((entry) => entry.id)).size).toBe(DOC_CATALOG.length);
  });

  it('has a lazy loader for every doc', () => {
    expect(docFileIds().sort()).toEqual(DOC_CATALOG.map((entry) => entry.id).sort());
  });

  it('puts every doc in a known section with a non-empty sidebar', () => {
    const sections = new Set(DOC_SECTIONS.map((section) => section.id));
    for (const entry of DOC_CATALOG) expect(sections, entry.id).toContain(sectionOf(entry.id));
    for (const section of DOC_SECTIONS)
      expect(flattenTree(sectionTree(section.id, DOC_CATALOG)).length, section.id).toBeGreaterThan(
        0,
      );
  });

  it('loads, parses, and indexes the shipped content', async () => {
    const doc = await loadDoc('linear-erp/backend/architecture');
    expect(doc?.headings.map((h) => h.id)).toContain('the-modules-directory');
    expect(await loadDoc('missing/doc')).toBeUndefined();
    const index = await loadSearchIndex();
    expect(index.size).toBe(DOC_CATALOG.length);
  });
});

describe('shipped content is safe for the public bundle', () => {
  it('uses LinearBits branding in prose', () => {
    for (const [path, source] of allSources)
      expect(source, path).not.toMatch(/Linear Pad|Linear Bits(?! LLC)/);
  });

  it('carries no private origins, credentials, or contact details', () => {
    const banned = [
      /\.up\.railway\.app/i,
      /\.railway\.internal/i,
      /postgres(?:ql)?:\/\/\S+/i,
      /[\w.+-]+@[\w-]+\.[\w.-]+/,
      /\b(?:sk|pk|rk)_(?:live|test)_\w+/,
      /\bgh[pousr]_\w{20,}/,
      /\bAKIA[0-9A-Z]{16}\b/,
      /-----BEGIN [A-Z ]*PRIVATE KEY-----/,
      /\beyJ[\w-]{10,}\.[\w-]{10,}\./,
    ];
    for (const [path, source] of allSources)
      for (const pattern of banned) expect(source, `${path} ${pattern}`).not.toMatch(pattern);
  });
});
