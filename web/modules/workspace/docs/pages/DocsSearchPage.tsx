import { useDeferredValue, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ChevronRightIcon, FileTextIcon, SearchIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, Pager, SkeletonText } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { usePageKeys } from '@erp/components/pageKeys';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { useLoaded } from '../components/hooks';
import { ROW_FOCUS, ROW_LIST, ROW_PAD } from '../components/rows';
import { TextLink } from '../components/TextLink';
import { loadSearchIndex, peekSearchIndex } from '../lib/content';
import { docsPaths } from '../lib/paths';
import { groupHits, searchIndex, type SearchHit } from '../lib/search';

const loadIndex = () => loadSearchIndex();
const peekIndex = () => peekSearchIndex();
const RESULT_LIMIT = 60;

function hitPath(hit: SearchHit): string {
  return docsPaths.doc(hit.key, hit.anchor);
}

function Result({
  hit,
  domId,
  selected,
  showGroup,
  showSnippet,
}: {
  readonly hit: SearchHit;
  readonly domId: string;
  readonly selected: boolean;
  readonly showGroup: boolean;
  readonly showSnippet: boolean;
}) {
  return (
    <Link
      id={domId}
      to={hitPath(hit)}
      aria-current={selected ? 'true' : undefined}
      className={cn(
        ROW_FOCUS,
        ROW_PAD,
        'block border-s-2 transition-colors motion-reduce:transition-none',
        selected ? 'border-[var(--eh)] bg-[var(--eh-soft)]' : 'border-transparent hover:bg-panel2',
      )}
    >
      <span className="flex flex-wrap items-center gap-2">
        <FileTextIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
        <span
          className={cn(chromeText.sm, 'min-w-0 font-semibold break-words text-[var(--eh-ink)]')}
        >
          {hit.title}
        </span>
        {hit.heading && (
          <span className={cn(chromeText.xs, 'inline-flex min-w-0 items-center gap-0.5 text-ink2')}>
            <ChevronRightIcon aria-hidden="true" className="size-3 shrink-0 rtl:-scale-x-100" />
            <span className="min-w-0 break-words">{hit.heading}</span>
          </span>
        )}
        {showGroup && <Chip className="ms-auto">{hit.group}</Chip>}
      </span>
      {showSnippet && hit.snippet.length > 0 && (
        <span className={cn(chromeText.xs, 'mt-1 block leading-relaxed text-ink2')}>
          {hit.snippet.map((part, index) =>
            part.mark ? (
              <mark key={index} className="rounded-sm bg-[var(--eh-soft-2)] px-px text-ink">
                {part.text}
              </mark>
            ) : (
              <span key={index}>{part.text}</span>
            ),
          )}
        </span>
      )}
    </Link>
  );
}

/** Full-text search over every doc; `?q=` holds the query. */
export default function DocsSearchPage() {
  const [query, setText, applied] = useQueryText('q', { resets: ['page'] });
  const [, writeQuery] = useQueryParam('q', '');
  const [phrase, setPhrase] = useQueryParam('phrase', '');
  const [scope, setScope] = useQueryParam('scope', '');
  const [pageParam, setPage] = useQueryParam('page', '');
  const navigate = useNavigate();
  const idPrefix = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const statusId = `${idPrefix}-status`;
  const deferred = useDeferredValue(query);
  const index = useLoaded('index', loadIndex, peekIndex);
  const [cursor, setCursor] = useState<{ query: string; at: number }>({ query: '', at: 0 });
  const [showSnippets, setShowSnippets] = useScreenPref<boolean>('snippets', true);
  const [bySection, setBySection] = useScreenPref<boolean>('bySection', false);

  const ready = index.status === 'ready' ? index.value : undefined;
  const matched = useMemo(
    () =>
      ready
        ? searchIndex(ready, deferred, {
            exact: phrase === '1',
            headingsOnly: scope === 'headings',
          })
        : [],
    [ready, deferred, phrase, scope],
  );
  const pageCount = Math.ceil(matched.length / RESULT_LIMIT);
  const requested = Number(pageParam);
  const page =
    query === applied && Number.isSafeInteger(requested) && requested > 1
      ? Math.min(requested - 1, Math.max(0, pageCount - 1))
      : 0;
  const start = page * RESULT_LIMIT;
  const ranked = useMemo(() => matched.slice(start, start + RESULT_LIMIT), [matched, start]);
  const groups = useMemo(() => (bySection ? groupHits(ranked) : null), [bySection, ranked]);
  const hits = useMemo(
    () => (groups ? groups.flatMap((group) => group.hits) : ranked),
    [groups, ranked],
  );
  const resultKey = JSON.stringify([deferred, phrase, scope, page, bySection]);
  const selected = cursor.query === resultKey ? Math.min(cursor.at, hits.length - 1) : 0;
  const hitDomId = (at: number) => `${idPrefix}-hit-${at}`;

  const clearQuery = () => setText('');

  const resultList = (list: readonly SearchHit[], offset: number, label: string) => (
    <ol aria-label={label} className={ROW_LIST}>
      {list.map((hit, at) => (
        <li key={hit.key}>
          <Result
            hit={hit}
            domId={hitDomId(offset + at)}
            selected={offset + at === selected}
            showGroup={!groups}
            showSnippet={showSnippets}
          />
        </li>
      ))}
    </ol>
  );

  const moveCursor = (step: number): false | undefined => {
    if (!hits.length) return false;
    const at = (selected + step + hits.length) % hits.length;
    setCursor({ query: resultKey, at });
    document.getElementById(hitDomId(at))?.scrollIntoView?.({ block: 'nearest' });
    return undefined;
  };
  const openSelected = (): false | undefined => {
    const hit = hits[selected];
    if (!hit || query !== deferred) return false;
    if (query !== applied) writeQuery(query, { resets: ['page'] });
    void navigate(hitPath(hit));
    return undefined;
  };

  usePageKeys({
    j: { run: () => moveCursor(1), label: 'Highlight the next result' },
    k: { run: () => moveCursor(-1), label: 'Highlight the previous result' },
    Enter: {
      run: () => (cursor.query === resultKey ? openSelected() : false),
      label: 'Open the highlighted result',
    },
  });

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing) return;
    const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0;
    if (step !== 0 && moveCursor(step) !== false) event.preventDefault();
    else if (event.key === 'Enter' && openSelected() !== false) event.preventDefault();
  };
  const noMatches = noMatchesEmpty({
    query: deferred,
    onClear: clearQuery,
    clearLabel: 'Clear search',
    hint:
      phrase === '1' || scope === 'headings'
        ? 'Try searching all text or turn off exact phrase.'
        : 'Try fewer or different words.',
    action: <TextLink to={docsPaths.home}>Browse the library</TextLink>,
  });

  return (
    <ErpPage
      size="default"
      title="Search docs"
      description="Every doc, searched by title, heading, and text."
    >
      <ErpStack tight className="mx-auto w-full max-w-[52rem]">
        <ErpToolbar
          sticky
          label="Search options"
          start={
            <div role="search" className="min-w-0 flex-1">
              <SearchField
                id="erp-docs-search-page"
                name="docs-search-query"
                inputRef={inputRef}
                value={query}
                onChange={setText}
                onClear={clearQuery}
                label="Search the docs"
                placeholder="Search, e.g. finance, inventory, workflow, API"
                size="lg"
                slashFocus
                autoFocus
                onKeyDown={onKeyDown}
                aria-describedby={statusId}
              />
            </div>
          }
          end={
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
              <ErpSwitch label="Snippets" checked={showSnippets} onChange={setShowSnippets} />
              <ErpSwitch label="By section" checked={bySection} onChange={setBySection} />
              <ErpSwitch
                label="Exact phrase"
                checked={phrase === '1'}
                onChange={(value) => setPhrase(value ? '1' : null, { resets: ['page'] })}
              />
              <ErpSwitch
                label="Titles and headings only"
                checked={scope === 'headings'}
                onChange={(value) => setScope(value ? 'headings' : null, { resets: ['page'] })}
              />
            </div>
          }
        />
        <p
          id={statusId}
          role="status"
          className={cn(chromeText.xs, 'text-end text-ink3 tabular-nums')}
        >
          {index.status === 'loading'
            ? 'Indexing the docs…'
            : index.status === 'ready' && deferred.trim()
              ? page === 0
                ? showingOf(hits.length, matched.length, 'result')
                : `${formatCount(start + 1)}–${formatCount(start + hits.length)} of ${formatCount(matched.length)} results`
              : index.status === 'ready'
                ? `${countOf(index.value.size, 'page')} indexed`
                : ''}
        </p>
        {deferred.trim() && (
          <p className={cn(chromeText.sm, 'hidden text-ink2 print:block')}>
            Results for “{deferred.trim()}”
          </p>
        )}

        {index.status === 'loading' && <SkeletonText lines={6} />}
        {index.status === 'error' && (
          <LoadFailed
            title="Could not build the search index."
            hint="Check your connection and try again."
            onRetry={() => {
              index.retry();
              inputRef.current?.focus();
            }}
          />
        )}
        {index.status === 'ready' && !deferred.trim() && (
          <EmptyState
            icon={<SearchIcon />}
            title="Search the ERP docs"
            hint={
              'Type a word or phrase. Results match titles, headings, and text; use ↑\u00a0↓ and Enter to open one.'
            }
            action={<TextLink to={docsPaths.home}>Browse the library</TextLink>}
          />
        )}
        {index.status === 'ready' && deferred.trim() && hits.length === 0 && (
          <EmptyState {...noMatches} />
        )}
        {hits.length > 0 &&
          (groups ? (
            groups.map((group) => (
              <ErpSection
                key={group.group}
                title={group.group}
                count={group.hits.length}
                collapsible={false}
                landmark
                resetKeys={[deferred, showSnippets]}
              >
                {resultList(group.hits, group.offset, `${group.group} results`)}
              </ErpSection>
            ))
          ) : (
            <ErpSection
              title="Results"
              count={hits.length}
              collapsible={false}
              landmark
              resetKeys={[deferred, showSnippets]}
            >
              {resultList(hits, 0, 'Search results')}
            </ErpSection>
          ))}
        {pageCount > 1 && (
          <Pager
            page={page}
            pageCount={pageCount}
            label="Search result pages"
            onPageChange={(value) => {
              setPage(value ? String(value + 1) : null, { push: true });
              inputRef.current?.focus();
            }}
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
