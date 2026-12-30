import { useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { BookOpenIcon, FileTextIcon, StarIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  focusRing,
  Pager,
  Skeleton,
  SkeletonText,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { useListCursor } from '@erp/components/pageKeys';
import { ArticleView } from '../components/ArticleView';
import { articlesPath, editorPath } from '../lib/paths';
import { recordText } from '../lib/record';
import { useBookmarks } from '../hooks/useBookmarks';

const PAGE_SIZE = 20;
const LIST_FIELDS = ['id', 'title', 'category', 'author_name', 'updated_at'];
const SHOW = ['all', 'saved'] as const;
type Show = (typeof SHOW)[number];

const text = (record: ErpRecord | undefined, key: string) => recordText(record, key).trim();
const idOf = (record: ErpRecord) => (typeof record.id === 'string' ? record.id : '');

/**
 * `/erp/knowledge`: the published knowledge base (linear-erp `KnowledgeBase`
 * read view), with the reader's saved articles (`?show=saved`), the search
 * (`?q=`) and the open article (`?article=`) in the URL, and, for editors, a
 * way into the editor and an article's version history. Bodies are shown as
 * text only, never as stored HTML. `j`/`k` move through the list, Enter opens,
 * `n` writes a new article.
 */
export default function KnowledgeBasePage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const [query, setQuery, q] = useQueryText('q');
  const [show, setShowParam] = useQueryParam<Show>('show', 'all', { allowed: SHOW });
  const [article, setArticle] = useQueryParam('article', '');
  // The page belongs to the search it was chosen for; a new search starts at the first page.
  const [paging, setPaging] = useState({ q, page: 0 });
  if (paging.q !== q) setPaging({ q, page: 0 });
  const page = paging.q === q ? paging.page : 0;
  const [narrow, setNarrow] = useScreenPref<boolean>('narrowText', true);

  const manages = can('documents:edit');
  const canWrite = can('documents:create');
  const [bookmarks, toggleBookmark] = useBookmarks();
  const showSaved = show === 'saved';
  const savedDocs = useErpResource(
    showSaved && bookmarks.length > 0
      ? `entity:Document:knowledge-saved:${bookmarks.join(',')}`
      : null,
    (signal) => fetchEntitiesById('Document', bookmarks, signal),
  );
  const list = useErpResource(`entity:Document:published:${manages}:${page}:${q}`, (signal) =>
    listEntities('Document', {
      page: page + 1,
      size: PAGE_SIZE,
      q,
      sort: '-updated_at',
      searchFields: ['title', 'category'],
      filter: manages ? { status: 'published' } : { status: 'published', is_public: true },
      fields: LIST_FIELDS,
      signal,
    }),
  );
  const savedRows = useMemo(() => {
    const byId = new Map((savedDocs.data ?? []).map((d) => [String(d.id), d]));
    const needle = q.trim().toLowerCase();
    return bookmarks
      .map((b) => byId.get(b))
      .filter((d): d is ErpRecord => d !== undefined)
      .filter((d) => d['status'] === 'published' && (manages || d['is_public'] === true))
      .filter(
        (d) =>
          !needle ||
          [text(d, 'title'), text(d, 'category')].some((value) =>
            value.toLowerCase().includes(needle),
          ),
      );
  }, [savedDocs.data, bookmarks, q, manages]);
  const source = showSaved ? savedDocs : list;
  const rows = showSaved ? savedRows : (list.data?.items ?? []);
  const total = showSaved ? savedRows.length : (list.data?.total ?? 0);
  const pageCount = showSaved ? 1 : Math.max(1, Math.ceil(total / PAGE_SIZE));
  const hasData = source.data !== undefined;
  const loading = source.loading && !hasData;
  const failed = source.error !== null && !hasData;
  const firstId = rows[0] ? idOf(rows[0]) || null : null;
  const selected = article || firstId;
  const listLabel = showSaved ? 'Saved articles' : 'Published articles';
  const searched = q.trim();
  const firstVisit =
    !showSaved &&
    !searched &&
    !article &&
    page === 0 &&
    list.data !== undefined &&
    !list.error &&
    rows.length === 0;
  const write = () => void navigate(editorPath());

  const open = (id: string) => {
    if (id) setArticle(id);
  };

  const { setActiveKey, rowProps } = useListCursor(rows, idOf, {
    onOpen: (row) => open(idOf(row)),
    enabled: rows.length > 0,
  });

  const setShow = (value: Show) => {
    setShowParam(value, { push: true });
    setArticle(null);
  };

  const refresh = () => {
    list.reload();
    if (showSaved) savedDocs.reload();
  };

  let listBody: ReactNode;
  if (loading) {
    listBody = (
      <div className="flex flex-col gap-1.5" aria-busy="true">
        {Array.from({ length: 5 }, (_, i) => (
          <Skeleton key={i} className="h-10 w-full" ariaLabel="Loading articles" />
        ))}
      </div>
    );
  } else if (failed) {
    listBody = (
      <LoadFailed
        title="Could not load articles"
        error={source.error}
        onRetry={source.reload}
        bare
      />
    );
  } else if (rows.length === 0 && searched) {
    listBody = (
      <NoMatches
        title={
          showSaved ? `No saved articles match “${searched}”` : `No articles match “${searched}”`
        }
        hint={
          showSaved
            ? 'The search looks at saved article titles and categories.'
            : 'The search looks at article titles and categories.'
        }
        onClear={() => setQuery('')}
        clearLabel="Clear the search"
        bare
      />
    );
  } else if (rows.length === 0 && showSaved) {
    listBody = (
      <EmptyState
        icon={<StarIcon />}
        title="No saved articles"
        hint="Open an article and press the star to keep it here."
        action={
          <Btn variant="ghost" onClick={() => setShow('all')}>
            Browse published articles
          </Btn>
        }
      />
    );
  } else if (rows.length === 0) {
    listBody = (
      <EmptyState
        icon={<FileTextIcon />}
        title="No published articles yet"
        hint="Articles show here once a reviewer approves them."
      />
    );
  } else {
    listBody = (
      <ul className="flex flex-col gap-0.5" aria-label={listLabel}>
        {rows.map((row, index) => {
          const id = idOf(row);
          const active = id !== '' && id === selected;
          const category = text(row, 'category');
          const dated = formatDate(row['updated_at']) !== '';
          return (
            <li key={id || index}>
              <button
                type="button"
                disabled={!id}
                aria-current={active ? 'true' : undefined}
                tabIndex={!id ? -1 : 0}
                {...(id ? rowProps(id) : {})}
                onClick={() => {
                  setActiveKey(id);
                  open(id);
                }}
                className={cn(
                  focusRing,
                  'erp-cursor-row w-full rounded-md border px-2.5 py-2 text-start transition-colors motion-reduce:transition-none',
                  active
                    ? 'border-edge2 bg-accentbg'
                    : 'border-transparent hover:border-edge hover:bg-panel2',
                )}
              >
                <span
                  className={cn(
                    chromeText.sm,
                    'block truncate font-medium',
                    active ? 'text-accent' : 'text-ink',
                  )}
                >
                  {text(row, 'title') || 'Untitled article'}
                </span>
                {(category || dated) && (
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                    {category}
                    {category && dated && ' · '}
                    <Timestamp value={row['updated_at']} show="date" />
                  </span>
                )}
              </button>
            </li>
          );
        })}
      </ul>
    );
  }

  let reader: ReactNode;
  if (selected) {
    reader = (
      <PanelBoundary what="this article" resetKeys={[selected]} bare>
        <ArticleView
          key={selected}
          id={selected}
          saved={bookmarks.includes(selected)}
          onToggleSave={() => toggleBookmark(selected)}
          canEdit={manages}
          narrow={narrow}
        />
      </PanelBoundary>
    );
  } else if (loading) {
    reader = (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-6 w-2/3" ariaLabel="Loading article" />
        <SkeletonText />
      </div>
    );
  } else {
    reader = <EmptyState icon={<BookOpenIcon />} title="Choose an article to read it." />;
  }

  return (
    <ErpPage
      size="default"
      icon={BookOpenIcon}
      eyebrow="Knowledge"
      title="Knowledge base"
      description="Articles your team wrote and a reviewer approved, for everyone in the workspace to read."
      actions={
        <>
          <RefreshButton
            loading={source.loading}
            onClick={refresh}
            updatedAt={source.updatedAt ?? null}
          />
          {canWrite && (
            <Btn variant="ghost" onClick={() => void navigate(articlesPath())}>
              Review queue
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find articles"
          sticky
          stickyFrom="lg"
          start={
            <>
              <Segments
                label="Articles to list"
                options={[
                  { value: 'all', label: 'Published' },
                  { value: 'saved', label: 'Saved', count: bookmarks.length },
                ]}
                value={show}
                onChange={setShow}
              />
              <SearchField
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                label="Search articles"
                className="w-full max-w-xs"
                slashFocus
              />
            </>
          }
          end={
            <>
              <ErpSwitch label="Narrow reading column" checked={narrow} onChange={setNarrow} />
              {canWrite && !firstVisit && <NewButton label="Write an article" onClick={write} />}
            </>
          }
        />

        {firstVisit ? (
          <EmptyStatePresentational
            icon={BookOpenIcon}
            title={canWrite ? 'Publish your first article' : 'No published articles yet'}
            description={
              canWrite
                ? 'Write an article and submit it for review; it appears here once approved.'
                : 'Articles show here once a reviewer approves them.'
            }
          >
            {canWrite && <NewButton label="Write an article" onClick={write} />}
          </EmptyStatePresentational>
        ) : (
          <ErpColumns from="md" template="minmax(14rem, 20rem) minmax(0, 1fr)">
            <ErpSection
              id="article-list"
              title={listLabel}
              count={loading || failed ? undefined : total}
              landmark
              resetKeys={[show, q, page]}
              data-print="hide"
              className="min-w-0 md:sticky md:top-0 md:max-h-[calc(100dvh-8rem)] md:overflow-y-auto lg:top-[var(--erp-sticky-offset,0px)] lg:max-h-[calc(100dvh_-_8rem_-_var(--erp-sticky-offset,0px))]"
            >
              <div className="flex flex-col gap-2 p-1.5">
                {source.error && hasData && (
                  <LoadFailedLine
                    quiet
                    what="the articles"
                    error={source.error}
                    onRetry={source.reload}
                  />
                )}
                {listBody}
              </div>
              {pageCount > 1 && (
                <div className="border-t border-edge p-1.5">
                  <Pager
                    page={page}
                    pageCount={pageCount}
                    onPageChange={(next) => setPaging({ q, page: next })}
                    label="Article pages"
                  />
                </div>
              )}
            </ErpSection>
            <ErpSection
              collapsible={false}
              padded
              className="min-w-0"
              bodyClassName="sm:p-[calc(var(--erp-panel-pad,0.75rem)*1.5)]"
            >
              {reader}
            </ErpSection>
          </ErpColumns>
        )}
      </ErpStack>
    </ErpPage>
  );
}
