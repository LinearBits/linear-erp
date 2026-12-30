import { useMemo, useRef } from 'react';
import { Link } from 'react-router-dom';
import { HistoryIcon, PenLineIcon, StarIcon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  focusRing,
  RADIUS_CTRL,
  Skeleton,
  SkeletonText,
} from '@linearbits/sdk/ui';
import { formatDate } from '@erp/kit/format';
import { erpModulePath, erpPathInCompany } from '@erp/erpPaths';
import { useErpSession } from '@erp/hooks/useErpSession';
import { CopyButton } from '@erp/components/CopyButton';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { ArticleBody } from './ArticleBody';
import { ArticleNavigation } from './ArticleNavigation';
import { articleBlocks } from '../lib/articleText';
import { readingMinutes } from '../lib/editor';
import { editorPath } from '../lib/paths';
import { recordText } from '../lib/record';

const ICON_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  'grid size-8 shrink-0 place-items-center hover:bg-panel2',
);

/** One published article as readers see it, with save, history, and edit at hand. */
export function ArticleView({
  id,
  saved,
  onToggleSave,
  canEdit,
  narrow,
}: {
  readonly id: string;
  readonly saved: boolean;
  readonly onToggleSave: () => void;
  readonly canEdit: boolean;
  /** Keeps lines to a comfortable reading length. */
  readonly narrow: boolean;
}) {
  const article = useErpResource(`entity:Document:record:${id}`, (signal) =>
    getEntity('Document', id, signal),
  );
  const record = article.data;
  const reader = useRef<HTMLElement>(null);
  const session = useErpSession();
  const blocks = useMemo(() => articleBlocks(record?.['content']), [record]);

  if (article.error && !record) {
    return (
      <LoadFailed
        title="Could not open this article"
        error={article.error}
        onRetry={article.reload}
        bare
      />
    );
  }
  if (!record) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-6 w-2/3" ariaLabel="Loading article" />
        <SkeletonText />
      </div>
    );
  }
  if (record['status'] !== 'published' || (!canEdit && record['is_public'] !== true)) {
    return (
      <p role="status" className={cn(chromeText.sm, 'text-ink3')}>
        This article is unavailable in the knowledge base.
      </p>
    );
  }
  const path = `${erpModulePath('knowledge')}?article=${encodeURIComponent(id)}`;
  const selection = session.status === 'ready' ? session.selection : undefined;
  const href = selection?.companyId
    ? erpPathInCompany(path, selection.tenantId, selection.companyId)
    : path;
  const category = recordText(record, 'category').trim();
  const author = recordText(record, 'author_name').trim();
  const content = recordText(record, 'content');
  const updated = formatDate(record['updated_at']) !== '';
  return (
    <article
      ref={reader}
      aria-labelledby={`article-${id}`}
      className={cn(narrow && 'mx-auto max-w-[72ch]')}
    >
      <header className="mb-4 border-b border-edge pb-3">
        <div className="flex items-start gap-2">
          <h2
            id={`article-${id}`}
            className={cn(chromeText.title, 'min-w-0 flex-1 break-words text-ink')}
          >
            {recordText(record, 'title').trim() || 'Untitled article'}
          </h2>
          <div data-print="hide" className="flex shrink-0 items-start gap-2">
            <CopyButton
              label="Copy article link"
              value={new URL(href, window.location.origin).href}
            />
            <button
              tabIndex={0}
              type="button"
              aria-pressed={saved}
              aria-label={saved ? 'Remove from saved articles' : 'Save this article'}
              title={saved ? 'Saved' : 'Save for later'}
              onClick={onToggleSave}
              className={cn(ICON_BUTTON, saved ? 'text-warn' : 'text-ink3 hover:text-ink')}
            >
              <StarIcon aria-hidden="true" className={cn('size-4', saved && 'fill-current')} />
            </button>
            {canEdit && (
              <>
                <Link
                  to={editorPath(id, true)}
                  title="Version history"
                  aria-label="Version history"
                  className={cn(ICON_BUTTON, 'text-ink3 hover:text-ink')}
                >
                  <HistoryIcon aria-hidden="true" className="size-4" />
                </Link>
                <ButtonLink
                  to={editorPath(id)}
                  icon={<PenLineIcon aria-hidden="true" className="size-3.5" />}
                  className="shrink-0"
                >
                  Edit
                </ButtonLink>
              </>
            )}
          </div>
        </div>
        <p className={cn(chromeText.xs, 'mt-1.5 flex flex-wrap items-center gap-2 text-ink3')}>
          {category && (
            <Chip tone="accent" icon={null}>
              {category}
            </Chip>
          )}
          {author && <span>By {author}</span>}
          {content && <span>{`${readingMinutes(content)} min read`}</span>}
          {updated && (
            <span>
              Updated <Timestamp value={record['updated_at']} />
            </span>
          )}
        </p>
      </header>
      {blocks.length ? (
        <>
          <ArticleNavigation blocks={blocks} article={reader} />
          <ArticleBody blocks={blocks} />
        </>
      ) : (
        <p className={cn(chromeText.sm, 'text-ink3')}>This article has no text yet.</p>
      )}
    </article>
  );
}
