import type { Block } from './markdown';
import { inlineText } from './markdownInline';

/** Plain text of blocks, one line per block, for search and reading time. */
export function blocksText(blocks: readonly Block[]): string {
  const lines: string[] = [];
  for (const block of blocks) {
    switch (block.t) {
      case 'heading':
        lines.push(block.text);
        break;
      case 'paragraph':
        lines.push(inlineText(block.c));
        break;
      case 'code':
        lines.push(block.code);
        break;
      case 'list':
        for (const item of block.items) lines.push(blocksText(item.blocks));
        break;
      case 'quote':
      case 'admonition':
        if (block.t === 'admonition' && block.title) lines.push(block.title);
        lines.push(blocksText(block.blocks));
        break;
      case 'table':
        lines.push(block.head.map(inlineText).join(' '));
        for (const row of block.rows) lines.push(row.map(inlineText).join(' '));
        break;
      case 'jsx':
        lines.push(block.source.replace(/<[^>]*>/g, ' ').replace(/\{[^}]*\}/g, ' '));
        break;
      case 'hr':
        break;
    }
  }
  return lines.filter((line) => line.trim()).join('\n');
}
