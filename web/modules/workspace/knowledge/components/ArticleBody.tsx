import type { ReactNode } from 'react';
import { CheckSquareIcon, SquareIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ArticleBlock } from '../lib/articleText';

type ListKind = 'bullet' | 'number' | 'check';

function isListBlock(block: ArticleBlock): block is Extract<ArticleBlock, { kind: ListKind }> {
  return block.kind === 'bullet' || block.kind === 'number' || block.kind === 'check';
}

const HEADING_CLASS: Readonly<Record<1 | 2 | 3, string>> = {
  1: cn(chromeText.title, 'mt-6 text-ink first:mt-0'),
  2: cn(chromeText.base, 'mt-5 font-semibold text-ink first:mt-0'),
  3: cn(chromeText.sm, 'mt-4 font-semibold text-ink2 first:mt-0'),
};

/** An article body as text blocks; every value is a React text node. */
export function ArticleBody({ blocks }: { readonly blocks: readonly ArticleBlock[] }) {
  const out: ReactNode[] = [];
  for (let i = 0; i < blocks.length; i++) {
    const block = blocks[i];
    if (!block) continue;
    if (isListBlock(block)) {
      const kind = block.kind;
      const items: Extract<ArticleBlock, { kind: ListKind }>[] = [];
      while (i < blocks.length) {
        const next = blocks[i];
        if (!next || !isListBlock(next) || next.kind !== kind) break;
        items.push(next);
        i++;
      }
      i--;
      const ListTag = kind === 'number' ? 'ol' : 'ul';
      out.push(
        <ListTag
          key={`list-${i}`}
          className={cn(
            'my-2 flex flex-col gap-1 ps-5',
            kind === 'number' && 'list-decimal',
            kind === 'bullet' && 'list-disc',
            kind === 'check' && 'list-none ps-0',
          )}
        >
          {items.map((item, index) => (
            <li
              key={index}
              data-article-block={i - items.length + 1 + index}
              className="break-words whitespace-pre-wrap"
            >
              {item.kind === 'check' ? (
                <span className="flex items-start gap-2">
                  {item.checked ? (
                    <CheckSquareIcon
                      aria-hidden="true"
                      className="mt-0.5 size-4 shrink-0 text-good"
                    />
                  ) : (
                    <SquareIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-ink3" />
                  )}
                  <span className={cn(item.checked && 'text-ink3 line-through')}>
                    <span className="sr-only">{item.checked ? 'Done: ' : 'To do: '}</span>
                    {item.text}
                  </span>
                </span>
              ) : (
                item.text
              )}
            </li>
          ))}
        </ListTag>,
      );
      continue;
    }
    switch (block.kind) {
      case 'heading': {
        const Tag = block.level === 1 ? 'h3' : block.level === 2 ? 'h4' : 'h5';
        out.push(
          <Tag key={i} data-article-block={i} className={HEADING_CLASS[block.level]}>
            {block.text}
          </Tag>,
        );
        break;
      }
      case 'quote':
        out.push(
          <blockquote
            key={i}
            data-article-block={i}
            className="my-3 border-s-2 border-edge2 ps-3 break-words whitespace-pre-wrap text-ink2 italic"
          >
            {block.text}
          </blockquote>,
        );
        break;
      case 'code':
        out.push(
          <pre
            key={i}
            data-article-block={i}
            className={cn(
              chromeText.xs,
              'my-3 overflow-x-auto rounded-md border border-edge bg-panel2 p-3 font-mono whitespace-pre text-ink',
            )}
          >
            {block.text}
          </pre>,
        );
        break;
      case 'divider':
        out.push(<hr key={i} className="my-4 border-edge" />);
        break;
      default:
        out.push(
          <p key={i} data-article-block={i} className="my-2 break-words whitespace-pre-wrap">
            {block.text}
          </p>,
        );
    }
  }
  return (
    <div
      className={cn(
        chromeText.base,
        'erp-article text-ink [&_[data-article-block]:focus]:rounded [&_[data-article-block]:focus]:bg-accentbg',
      )}
    >
      {out}
    </div>
  );
}
