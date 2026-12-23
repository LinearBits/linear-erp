import { memo, type MouseEvent, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertTriangleIcon,
  CheckSquareIcon,
  Code2Icon,
  ExternalLinkIcon,
  FlameIcon,
  InfoIcon,
  LightbulbIcon,
  Link2Icon,
  NotebookPenIcon,
  SquareIcon,
  type LucideIcon,
} from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { formatList } from '@erp/kit/format';
import { resolveContentHref, resolveImageSrc, type LinkSource } from '../lib/links';
import type { AdmonitionKind, Block, ListItem, TableAlign } from '../lib/markdown';
import { inlineText, type Inline } from '../lib/markdownInline';
import { CodeBlock } from './CodeBlock';

interface ViewCtx {
  readonly source: LinkSource;
  readonly onAnchor: (id: string) => void;
}

const LINK_CLASS = cn(
  focusRing,
  'rounded-sm font-medium text-[var(--eh-ink)] underline decoration-[var(--eh-line)] underline-offset-2 hover:decoration-[var(--eh)]',
);

function renderInlines(nodes: readonly Inline[], ctx: ViewCtx): ReactNode[] {
  return nodes.map((node, index) => {
    switch (node.t) {
      case 'text':
        return node.v;
      case 'br':
        return <br key={index} />;
      case 'code':
        return (
          <code
            key={index}
            className="rounded-[4px] border border-edge bg-panel2 px-1 py-px font-mono text-[0.88em] text-ink"
          >
            {node.v}
          </code>
        );
      case 'strong':
        return (
          <strong key={index} className="font-semibold text-ink">
            {renderInlines(node.c, ctx)}
          </strong>
        );
      case 'em':
        return <em key={index}>{renderInlines(node.c, ctx)}</em>;
      case 'del':
        return (
          <del key={index} className="text-ink3">
            {renderInlines(node.c, ctx)}
          </del>
        );
      case 'img': {
        const src = resolveImageSrc(node.src);
        if (!src) return <span key={index}>{node.alt}</span>;
        return (
          <img
            key={index}
            src={src}
            alt={node.alt}
            loading="lazy"
            decoding="async"
            className="my-2 inline-block h-auto max-w-full rounded-[var(--radius)] border border-edge"
          />
        );
      }
      case 'link': {
        const target = resolveContentHref(node.href, ctx.source);
        const children = renderInlines(node.c, ctx);
        if (target.kind === 'route') {
          return (
            <Link key={index} to={target.to} className={LINK_CLASS}>
              {children}
            </Link>
          );
        }
        if (target.kind === 'anchor') {
          return (
            <a
              key={index}
              href={`#${target.id}`}
              className={LINK_CLASS}
              onClick={(event: MouseEvent) => {
                event.preventDefault();
                ctx.onAnchor(target.id);
              }}
            >
              {children}
            </a>
          );
        }
        if (target.kind === 'external') {
          return (
            <a
              key={index}
              href={target.href}
              target="_blank"
              rel="noopener noreferrer"
              className={LINK_CLASS}
            >
              {children}
              <ExternalLinkIcon
                aria-hidden="true"
                className="ms-0.5 inline size-3 align-[-1px] opacity-70"
              />
              <span className="sr-only"> (opens in a new tab)</span>
            </a>
          );
        }
        return <span key={index}>{children}</span>;
      }
    }
    return null;
  });
}

const HEADING_CLASS: Readonly<Record<number, string>> = {
  1: 'mb-4 text-[1.75rem] font-bold leading-tight tracking-tight text-ink',
  2: 'mt-9 mb-3 border-b border-edge pb-1.5 text-[1.3rem] font-semibold leading-snug text-ink',
  3: 'mt-7 mb-2 text-[1.08rem] font-semibold leading-snug text-ink',
  4: 'mt-5 mb-1.5 text-[0.98rem] font-semibold text-ink',
  5: 'mt-4 mb-1 text-[0.92rem] font-semibold text-ink2',
  6: 'mt-4 mb-1 text-[0.88rem] font-semibold uppercase tracking-wide text-ink3',
};

const ADMONITIONS: Readonly<
  Record<
    AdmonitionKind,
    { readonly label: string; readonly icon: LucideIcon; readonly tone: string }
  >
> = {
  note: {
    label: 'Note',
    icon: NotebookPenIcon,
    tone: 'border-edge2 bg-panel2 [--adm:var(--text-2)]',
  },
  tip: { label: 'Tip', icon: LightbulbIcon, tone: 'border-good/40 bg-goodbg [--adm:var(--good)]' },
  info: {
    label: 'Info',
    icon: InfoIcon,
    tone: 'border-accent/40 bg-accentbg [--adm:var(--accent)]',
  },
  warning: {
    label: 'Warning',
    icon: AlertTriangleIcon,
    tone: 'border-warn/40 bg-warnbg [--adm:var(--warn)]',
  },
  danger: { label: 'Danger', icon: FlameIcon, tone: 'border-bad/40 bg-badbg [--adm:var(--bad)]' },
};

const ALIGN_CLASS: Readonly<Record<'left' | 'center' | 'right', string>> = {
  left: 'text-start',
  center: 'text-center',
  right: 'text-end',
};

function alignClass(align: TableAlign | undefined): string {
  return align ? ALIGN_CLASS[align] : 'text-start';
}

function ListItemView({ item, ctx }: { readonly item: ListItem; readonly ctx: ViewCtx }) {
  const [first, ...rest] = item.blocks;
  const lead = first?.t === 'paragraph' ? renderInlines(first.c, ctx) : null;
  const body = (
    <>
      {lead}
      {renderBlocks(lead ? rest : item.blocks, ctx)}
    </>
  );
  if (item.checked === undefined) return <li className="ps-1 marker:text-ink3">{body}</li>;
  const Box = item.checked ? CheckSquareIcon : SquareIcon;
  return (
    <li className="flex list-none items-start gap-2">
      <Box
        aria-hidden="true"
        className={cn('mt-[3px] size-4 shrink-0', item.checked ? 'text-good' : 'text-ink3')}
      />
      <span className="sr-only">{item.checked ? 'Done: ' : 'To do: '}</span>
      <div className="min-w-0 flex-1">{body}</div>
    </li>
  );
}

function HeadingView({
  block,
  ctx,
}: {
  readonly block: Extract<Block, { t: 'heading' }>;
  readonly ctx: ViewCtx;
}) {
  const Tag = `h${block.level}` as 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6';
  return (
    <Tag id={block.id} className={cn('group/heading scroll-mt-4', HEADING_CLASS[block.level])}>
      {renderInlines(block.c, ctx)}
      {block.level > 1 && (
        <a
          href={`#${block.id}`}
          aria-label={`Link to ${block.text}`}
          className={cn(
            focusRing,
            'ms-1.5 inline-flex rounded-sm align-middle text-ink3 opacity-0 transition-opacity group-hover/heading:opacity-100 focus-visible:opacity-100 motion-reduce:transition-none',
          )}
          onClick={(event) => {
            event.preventDefault();
            ctx.onAnchor(block.id);
          }}
        >
          <Link2Icon aria-hidden="true" className="size-[0.8em]" />
        </a>
      )}
    </Tag>
  );
}

function renderBlocks(blocks: readonly Block[], ctx: ViewCtx): ReactNode[] {
  return blocks.map((block, index) => {
    switch (block.t) {
      case 'heading':
        return <HeadingView key={index} block={block} ctx={ctx} />;
      case 'paragraph':
        return (
          <p key={index} className="my-3 leading-relaxed">
            {renderInlines(block.c, ctx)}
          </p>
        );
      case 'code':
        return <CodeBlock key={index} code={block.code} lang={block.lang} title={block.title} />;
      case 'hr':
        return <hr key={index} className="my-8 border-0 border-t border-edge" />;
      case 'quote':
        return (
          <blockquote
            key={index}
            className="my-4 border-s-4 border-[var(--eh-line)] bg-[var(--eh-soft)] py-1 ps-4 pe-3 text-ink2 [&>p]:my-2"
          >
            {renderBlocks(block.blocks, ctx)}
          </blockquote>
        );
      case 'list': {
        const items = block.items.map((item, i) => <ListItemView key={i} item={item} ctx={ctx} />);
        const listClass =
          'my-3 flex flex-col gap-1.5 ps-6 leading-relaxed [&_ol]:my-1.5 [&_ul]:my-1.5';
        return block.ordered ? (
          <ol
            key={index}
            start={block.start === 1 ? undefined : block.start}
            className={cn(listClass, 'list-decimal')}
          >
            {items}
          </ol>
        ) : (
          <ul
            key={index}
            className={cn(
              listClass,
              block.items.some((item) => item.checked !== undefined)
                ? 'list-none ps-1'
                : 'list-disc',
            )}
          >
            {items}
          </ul>
        );
      }
      case 'table':
        return (
          <div
            key={index}
            role="region"
            aria-label={`Table: ${formatList(block.head.map(inlineText))}`}
            className="my-4 overflow-x-auto rounded-[var(--radius)] border border-edge print:overflow-visible"
            tabIndex={0}
          >
            <table className="w-full border-collapse text-[length:var(--fs-sm,13px)]">
              <thead className="bg-panel2">
                <tr>
                  {block.head.map((cell, col) => (
                    <th
                      key={col}
                      scope="col"
                      className={cn(
                        'border-b border-edge px-3 py-2 font-semibold whitespace-nowrap text-ink',
                        alignClass(block.align[col]),
                      )}
                    >
                      {renderInlines(cell, ctx)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {block.rows.map((row, r) => (
                  <tr key={r} className="border-b border-edge last:border-b-0 even:bg-panel2/50">
                    {row.map((cell, col) => (
                      <td
                        key={col}
                        className={cn(
                          'px-3 py-2 align-top text-ink2',
                          alignClass(block.align[col]),
                        )}
                      >
                        {renderInlines(cell, ctx)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
      case 'admonition': {
        const meta = ADMONITIONS[block.kind];
        const Icon = meta.icon;
        return (
          <aside
            key={index}
            className={cn(
              'my-4 rounded-[var(--radius)] border px-4 py-3 [&>*:last-child]:mb-0',
              meta.tone,
            )}
          >
            <p className="mb-1 flex items-center gap-1.5 text-[length:var(--fs-sm,13px)] font-semibold tracking-wide text-[color:var(--adm)] uppercase">
              <Icon aria-hidden="true" className="size-4" />
              {block.title ?? meta.label}
            </p>
            <div className="[&>p:first-child]:mt-0 [&>p:last-child]:mb-0">
              {renderBlocks(block.blocks, ctx)}
            </div>
          </aside>
        );
      }
      case 'jsx':
        return (
          <aside
            key={index}
            className="my-4 rounded-[var(--radius)] border border-dashed border-edge2 bg-panel2 px-4 py-3"
          >
            <p className="flex items-center gap-1.5 text-[length:var(--fs-sm,13px)] font-semibold text-ink2">
              <Code2Icon aria-hidden="true" className="size-4" />
              Interactive MDX content
            </p>
            <p className="mt-1 mb-2 text-[length:var(--fs-sm,13px)] text-ink3">
              This part of the page was a live React component on the original docs site. Its source
              is shown instead.
            </p>
            <pre className="overflow-x-auto rounded-[var(--radius)] bg-panel px-3 py-2 font-mono text-[length:var(--fs-xs,12px)] whitespace-pre text-ink2">
              <code>{block.source}</code>
            </pre>
          </aside>
        );
    }
    return null;
  });
}

/**
 * Renders parsed Markdown as React elements. `source` resolves relative
 * links; `onAnchor` handles in-page `#` links (the page scrolls and updates
 * the URL hash).
 */
export const MarkdownView = memo(function MarkdownView({
  blocks,
  source,
  onAnchor,
}: {
  readonly blocks: readonly Block[];
  readonly source: LinkSource;
  readonly onAnchor: (id: string) => void;
}) {
  return (
    <div className="min-w-0 text-[length:var(--fs,14px)] text-ink2">
      {renderBlocks(blocks, { source, onAnchor })}
    </div>
  );
});

/** Blocks without the leading `#` title, which the page header already shows. */
export function withoutTitle(blocks: readonly Block[]): readonly Block[] {
  const first = blocks[0];
  return first?.t === 'heading' && first.level === 1 ? blocks.slice(1) : blocks;
}

/**
 * The article's large title. The page header's `h1` carries the same text for
 * assistive tech, so this copy is presentational.
 */
export function ArticleTitle({ children }: { readonly children: ReactNode }) {
  return (
    <p aria-hidden="true" className={HEADING_CLASS[1]}>
      {children}
    </p>
  );
}
