import { useEffect, useMemo, useRef, useState, type Ref } from 'react';
import { Navigate, useHref, useNavigate, useParams } from 'react-router-dom';
import {
  BookmarkIcon,
  BookOpenIcon,
  FileQuestionIcon,
  ListTreeIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  PanelRightCloseIcon,
  PanelRightOpenIcon,
  SearchIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Btn,
  cn,
  EmptyState,
  focusRing,
  RADIUS_CTRL,
  Skeleton,
  SkeletonText,
} from '@linearbits/sdk/ui';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpPage } from '@erp/components/ErpPage';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { firstControl, rescueFocus } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { usePageKeys } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { DocSidebar } from '../components/DocSidebar';
import { useActiveHeading, useAnchors, useLoaded } from '../components/hooks';
import { ArticleTitle, MarkdownView, withoutTitle } from '../components/MarkdownView';
import { useDocBookmark, useKnowledgePublish } from '../components/readerActions';
import { DocBreadcrumbs, DocPager } from '../components/ReaderNav';
import { TableOfContents } from '../components/TableOfContents';
import { TextLink } from '../components/TextLink';
import { docEntry } from '../lib/catalogIndex';
import { loadDoc, peekDoc } from '../lib/content';
import { tocOf } from '../lib/markdown';
import { docsPaths } from '../lib/paths';
import { DEFAULT_DOC_ID, isRetiredDoc, sectionById } from '../lib/sections';
import { sectionOf } from '../lib/tree';

const TREE_ID = 'docs-reader-tree';
const OUTLINE_ID = 'docs-reader-outline';

/** A pane's show/hide pair: after a toggle, focus moves to the button that took the other's place. */
function usePaneFocus(open: boolean) {
  const hideRef = useRef<HTMLButtonElement>(null);
  const showRef = useRef<HTMLButtonElement>(null);
  const pending = useRef(false);
  useEffect(() => {
    if (!pending.current) return;
    pending.current = false;
    (open ? hideRef : showRef).current?.focus();
  }, [open]);
  const arm = () => {
    pending.current = true;
  };
  return { hideRef, showRef, arm } as const;
}

function isShown(el: HTMLElement | null): el is HTMLElement {
  return el !== null && (typeof el.checkVisibility !== 'function' || el.checkVisibility());
}

function PaneButton({
  label,
  icon: Icon,
  expanded,
  controls,
  onClick,
  className,
  ref,
}: {
  readonly label: string;
  readonly icon: LucideIcon;
  readonly expanded: boolean;
  readonly controls?: string | undefined;
  readonly onClick: () => void;
  readonly className?: string | undefined;
  readonly ref?: Ref<HTMLButtonElement> | undefined;
}) {
  return (
    <button
      tabIndex={0}
      ref={ref}
      type="button"
      aria-label={label}
      title={label}
      aria-expanded={expanded}
      aria-controls={controls}
      onClick={onClick}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'grid size-7 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-ink pointer-coarse:size-8',
        className,
      )}
    >
      <Icon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
    </button>
  );
}

function Reader({ id }: { readonly id: string }) {
  const entry = docEntry(id);
  const section = sectionById(sectionOf(id));
  const navigate = useNavigate();
  const scroller = useRef<HTMLDivElement>(null);
  const tree = useRef<HTMLElement>(null);
  const article = useRef<HTMLElement>(null);
  const contentsRef = useRef<HTMLButtonElement>(null);
  const returnFocus = useRef(false);
  const retried = useRef(false);
  const [treeFor, setTreeFor] = useState<string | null>(null);
  const [treeDocked, setTreeDocked] = useScreenPref<boolean>('tree', true);
  const [outlineShown, setOutlineShown] = useScreenPref<boolean>('outline', true);
  const treeFocus = usePaneFocus(treeDocked);
  const { hideRef: treeHideRef, showRef: treeShowRef } = treeFocus;
  const outlineFocus = usePaneFocus(outlineShown);
  const [bookmarked, toggleBookmark] = useDocBookmark(id);
  const knowledge = useKnowledgePublish();
  const can = useErpCan();
  const backendOn = useBackendModuleOn();
  const canPublishToKnowledge = backendOn('knowledge') && can('documents:create');
  const showTree = treeFor === id;
  const doc = useLoaded(id, loadDoc, peekDoc);
  const parsed = doc.status === 'ready' ? doc.value : undefined;
  const toc = useMemo(() => (parsed ? tocOf(parsed) : []), [parsed]);
  const body = useMemo(() => (parsed ? withoutTitle(parsed.blocks) : []), [parsed]);
  const source = useMemo(() => ({ kind: 'doc', id }) as const, [id]);
  const onAnchor = useAnchors(doc.status === 'ready', scroller);
  const active = useActiveHeading(
    toc.map((heading) => heading.id),
    scroller,
  );
  const title = entry?.title ?? 'Doc';
  const current = toc.find((heading) => heading.id === active);
  const href = useHref({ pathname: docsPaths.doc(id), hash: current ? `#${current.id}` : '' });

  usePageKeys({ '/': { run: () => void navigate(docsPaths.search()), label: 'Search the docs' } });

  useEffect(() => {
    if (!retried.current || doc.status === 'error') return;
    retried.current = false;
    rescueFocus(() => (article.current ? firstControl(article.current) : null));
  }, [doc.status]);

  useEffect(() => {
    if (!showTree) return undefined;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      if (tree.current?.contains(document.activeElement)) returnFocus.current = true;
      setTreeFor(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [showTree]);

  useEffect(() => {
    if (showTree || !returnFocus.current) return;
    returnFocus.current = false;
    if (isShown(tree.current) && tree.current.contains(document.activeElement)) return;
    [contentsRef.current, treeHideRef.current, treeShowRef.current].find(isShown)?.focus();
  }, [showTree, treeHideRef, treeShowRef]);

  const closeTree = () => {
    returnFocus.current = true;
    setTreeFor(null);
  };
  const dockTree = (docked: boolean) => {
    treeFocus.arm();
    setTreeDocked(docked);
  };
  const showOutline = (shown: boolean) => {
    outlineFocus.arm();
    setOutlineShown(shown);
  };

  const publishToKnowledgeBase = () => {
    if (!parsed || !canPublishToKnowledge) return;
    void knowledge.publish({
      docId: id,
      title: parsed.title ?? title,
      category: section?.label ?? 'Documentation',
      blocks: body,
    });
  };

  return (
    <ErpPage
      title={title}
      eyebrow={section?.label}
      description={section ? `${section.label} · ${section.group}` : undefined}
      fill
      actions={
        <>
          <Btn
            ref={contentsRef}
            size="sm"
            variant="ghost"
            className="lg:hidden"
            icon={<ListTreeIcon aria-hidden="true" className="size-3.5" />}
            aria-expanded={showTree}
            aria-controls={TREE_ID}
            onClick={() => setTreeFor(showTree ? null : id)}
          >
            Contents
          </Btn>
          <Btn
            size="sm"
            variant="ghost"
            aria-pressed={bookmarked}
            icon={
              <BookmarkIcon
                aria-hidden="true"
                className={cn('size-3.5', bookmarked && 'fill-current')}
              />
            }
            onClick={toggleBookmark}
          >
            {bookmarked ? 'Saved' : 'Save doc'}
          </Btn>
          {parsed && (
            <CopyButton
              label={current ? `Copy link to ${current.text}` : 'Copy doc link'}
              value={new URL(href, window.location.href).toString()}
            />
          )}
          {canPublishToKnowledge && (doc.status === 'loading' || parsed !== undefined) && (
            <Btn
              size="sm"
              loading={knowledge.publishing}
              disabled={!parsed}
              icon={<BookOpenIcon aria-hidden="true" className="size-3.5" />}
              onClick={publishToKnowledgeBase}
            >
              {knowledge.publishing ? 'Publishing…' : 'Add to Knowledge Base'}
            </Btn>
          )}
          <ButtonLink
            to={docsPaths.search()}
            aria-keyshortcuts="/"
            icon={<SearchIcon aria-hidden="true" className="size-3.5" />}
          >
            Search
          </ButtonLink>
        </>
      }
    >
      <div className="relative flex min-h-0 flex-1 print:block">
        <aside
          ref={tree}
          id={TREE_ID}
          data-print="hide"
          className={cn(
            'w-64 shrink-0 overflow-y-auto border-e border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]',
            showTree
              ? 'absolute inset-y-0 start-0 z-20 shadow-lg lg:static lg:shadow-none'
              : treeDocked
                ? 'hidden lg:block'
                : 'hidden',
          )}
        >
          <DocSidebar
            sectionId={sectionOf(id)}
            activeId={id}
            headerAction={
              <PaneButton
                ref={treeFocus.hideRef}
                label={showTree ? 'Close contents' : 'Hide sidebar'}
                icon={PanelLeftCloseIcon}
                expanded
                controls={TREE_ID}
                onClick={() => (showTree ? closeTree() : dockTree(false))}
              />
            }
          />
        </aside>
        {!treeDocked && !showTree && (
          <div
            data-print="hide"
            className="hidden shrink-0 border-e border-edge bg-panel p-1.5 lg:block"
          >
            <PaneButton
              ref={treeFocus.showRef}
              label="Show sidebar"
              icon={PanelLeftOpenIcon}
              expanded={false}
              controls={TREE_ID}
              onClick={() => dockTree(true)}
            />
          </div>
        )}
        <div
          ref={scroller}
          className="relative min-w-0 flex-1 overflow-y-auto print:overflow-visible"
          onClick={showTree ? () => setTreeFor(null) : undefined}
        >
          <div className="mx-auto flex max-w-[76rem] gap-[calc(var(--erp-section-gap,1.25rem)*1.5)] px-[var(--hpad,1rem)] py-[var(--erp-section-gap,1.25rem)] lg:px-[calc(var(--hpad,1rem)*2)]">
            <article ref={article} className="min-w-0 max-w-[50rem] flex-1">
              <DocBreadcrumbs id={id} />
              {doc.status === 'loading' && (
                <>
                  <Skeleton className="mb-4 h-8 w-2/3" />
                  <SkeletonText lines={8} />
                </>
              )}
              {doc.status === 'error' && (
                <LoadFailed
                  title="Could not load this doc."
                  hint="Check your connection and try again."
                  onRetry={() => {
                    retried.current = true;
                    doc.retry();
                  }}
                />
              )}
              {parsed && (
                <>
                  <ArticleTitle>{parsed.title ?? title}</ArticleTitle>
                  <PanelBoundary what="this doc" resetKeys={[id]}>
                    <MarkdownView blocks={body} source={source} onAnchor={onAnchor} />
                  </PanelBoundary>
                  <DocPager id={id} />
                </>
              )}
            </article>
            {toc.length > 0 && (
              <aside
                data-print="hide"
                className={cn('hidden shrink-0 xl:block', outlineShown && 'w-56')}
              >
                <div className="sticky top-5">
                  {outlineShown ? (
                    <TableOfContents
                      key={id}
                      id={OUTLINE_ID}
                      headings={toc}
                      active={active}
                      onAnchor={onAnchor}
                      action={
                        <PaneButton
                          ref={outlineFocus.hideRef}
                          label="Hide page outline"
                          icon={PanelRightCloseIcon}
                          expanded
                          controls={OUTLINE_ID}
                          onClick={() => showOutline(false)}
                          className="-my-1"
                        />
                      }
                    />
                  ) : (
                    <PaneButton
                      ref={outlineFocus.showRef}
                      label="Show page outline"
                      icon={PanelRightOpenIcon}
                      expanded={false}
                      onClick={() => showOutline(true)}
                      className="border border-edge bg-panel"
                    />
                  )}
                </div>
              </aside>
            )}
          </div>
        </div>
      </div>
    </ErpPage>
  );
}

/** `/docs/read/<doc id>`: one doc with its section's sidebar, contents, and previous/next. */
export default function DocReaderPage() {
  const params = useParams();
  const id = (params['*'] ?? '').replace(/\.mdx?$/i, '').replace(/^\/+|\/+$/g, '');
  if (!id || id === '*') return <Navigate to={docsPaths.doc(DEFAULT_DOC_ID)} replace />;
  if (isRetiredDoc(id)) return <Navigate to={docsPaths.home} replace />;
  if (!docEntry(id)) {
    return (
      <ErpPage size="default" title="Doc not found">
        <div className="flex flex-1 items-center justify-center p-[calc(var(--erp-section-gap,1.25rem)*1.5)]">
          <EmptyState
            icon={<FileQuestionIcon />}
            title="There is no doc at this address"
            hint="It may have moved. Search the docs or start from the library."
            action={
              <span className="flex flex-wrap justify-center gap-2">
                <TextLink to={docsPaths.home}>Docs library</TextLink>
                <TextLink to={docsPaths.search(id.split('/').pop()?.replace(/[-_]/g, ' '))}>
                  Search
                </TextLink>
              </span>
            }
          />
        </div>
      </ErpPage>
    );
  }
  return <Reader key={sectionOf(id)} id={id} />;
}
