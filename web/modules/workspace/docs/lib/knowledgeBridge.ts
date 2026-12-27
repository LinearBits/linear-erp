import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import type { Block } from './markdown';
import type { Inline } from './markdownInline';

const DOCS_CLOUD_EXTENSION = 'erp-docs';
/** The oldest drop off past this. */
const MAX_BOOKMARKS = 200;
const BOOKMARKS_KEY = 'lb.erp.docs.bookmarks.v1';
const stateStore = createModuleStateStore(DOCS_CLOUD_EXTENSION, {
  localPrefix: 'lb.erp.docs.',
});

function parseBookmarkList(raw: string | null): Set<string> {
  try {
    if (!raw) return new Set();
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return new Set();
    return new Set(parsed.filter((v): v is string => typeof v === 'string' && v.trim() !== ''));
  } catch {
    return new Set();
  }
}

function localStore(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function readDocBookmarks(accountId?: string | null): Set<string> {
  return parseBookmarkList(readAccountLocalItem(localStore(), BOOKMARKS_KEY, accountId));
}

function writeDocBookmarks(values: Iterable<string>): void {
  const list = [...new Set(values)].slice(-MAX_BOOKMARKS);
  try {
    window.localStorage.setItem(accountLocalKey(BOOKMARKS_KEY), JSON.stringify(list));
  } catch {
    // Ignore private mode quota errors.
  }
  stateStore.scheduleWrite('bookmarks.v1', list);
}

export function toggleDocBookmark(docId: string): boolean {
  const clean = docId.trim();
  if (!clean) return false;
  const current = readDocBookmarks();
  const added = !current.has(clean);
  if (added) current.add(clean);
  else current.delete(clean);
  writeDocBookmarks(current);
  return added;
}

export function subscribeDocBookmarksCloudHydration(onHydrated?: () => void): () => void {
  return stateStore.hydrate<unknown>('bookmarks.v1', (remote, accountId) => {
    if (!Array.isArray(remote)) return;
    const local = readDocBookmarks(accountId);
    const merged = new Set([
      ...local,
      ...remote.filter((v): v is string => typeof v === 'string' && v.trim() !== ''),
    ]);
    if (merged.size === local.size) return;
    try {
      window.localStorage.setItem(
        accountLocalKey(BOOKMARKS_KEY, accountId),
        JSON.stringify([...merged]),
      );
      onHydrated?.();
    } catch {
      // Ignore private mode quota errors.
    }
  });
}

function inlineToMarkdown(inlines: readonly Inline[]): string {
  return inlines
    .map((node) => {
      switch (node.t) {
        case 'text':
          return node.v;
        case 'code':
          return `\`${node.v}\``;
        case 'strong':
          return `**${inlineToMarkdown(node.c)}**`;
        case 'em':
          return `*${inlineToMarkdown(node.c)}*`;
        case 'del':
          return `~~${inlineToMarkdown(node.c)}~~`;
        case 'link':
          return `${inlineToMarkdown(node.c)} (${node.href})`;
        case 'img':
          return node.alt || node.src;
        case 'br':
          return '\n';
      }
    })
    .join('');
}

export function blocksToKnowledgeMarkdown(blocks: readonly Block[]): string {
  const out: string[] = [];
  for (const block of blocks) {
    switch (block.t) {
      case 'heading': {
        const hashes = '#'.repeat(Math.min(3, Math.max(2, block.level)));
        out.push(`${hashes} ${block.text}`);
        break;
      }
      case 'paragraph':
        out.push(inlineToMarkdown(block.c));
        break;
      case 'code':
        out.push(`\`\`\`\n${block.code}\n\`\`\``);
        break;
      case 'list': {
        const items = block.items.map((item, idx) => {
          const text = blocksToKnowledgeMarkdown(item.blocks).replace(/\n+/g, ' ').trim();
          if (item.checked !== undefined) {
            return `- [${item.checked ? 'x' : ' '}] ${text}`;
          }
          return block.ordered ? `${block.start + idx}. ${text}` : `- ${text}`;
        });
        out.push(items.join('\n'));
        break;
      }
      case 'quote': {
        const quoted = blocksToKnowledgeMarkdown(block.blocks)
          .split('\n')
          .map((l) => `> ${l}`)
          .join('\n');
        out.push(quoted);
        break;
      }
      case 'admonition': {
        const body = blocksToKnowledgeMarkdown(block.blocks).trim();
        const header = block.title ? `**${block.title}**` : `**${block.kind.toUpperCase()}**`;
        out.push(`> ${header}: ${body}`);
        break;
      }
      case 'table': {
        const head = block.head.map((cell) => inlineToMarkdown(cell)).join(' | ');
        const rows = block.rows.map((r) => r.map((cell) => inlineToMarkdown(cell)).join(' | '));
        out.push([head, ...rows].filter(Boolean).join('\n'));
        break;
      }
      case 'hr':
        out.push('---');
        break;
      case 'jsx':
        if (block.source.trim()) out.push(`\`\`\`\n${block.source.trim()}\n\`\`\``);
        break;
    }
  }
  return out.filter(Boolean).join('\n\n').trim();
}

export function toKnowledgeDocumentPayload(input: {
  readonly docId: string;
  readonly title: string;
  readonly category: string;
  readonly blocks: readonly Block[];
}): Record<string, unknown> {
  const body = blocksToKnowledgeMarkdown(input.blocks);
  const footer = `\n\n---\nSource: LinearBits Docs Library (/erp/docs/read/${input.docId})`;
  return {
    title: input.title.trim() || 'Documentation Article',
    category: input.category.trim() || 'Documentation',
    content: `${body}${footer}`.trim(),
  };
}
