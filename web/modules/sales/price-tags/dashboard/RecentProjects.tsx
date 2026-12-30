import { useMemo, useRef, useState, type RefObject } from 'react';
import {
  ArrowDownAZIcon,
  ChevronDownIcon,
  Clock3Icon,
  LayoutGridIcon,
  ListIcon,
  PlusIcon,
  SearchIcon,
  UploadIcon,
  XIcon,
} from 'lucide-react';
import type { ProjectDoc, ProjectSummary } from '../lib/types';
import { tooltipProps } from '../components/app/useTooltip';
import { useMediaQuery } from '../hooks/useMediaQuery';
import {
  RECENT_PREVIEW_COUNT,
  SEARCH_THRESHOLD,
  filterProjects,
  pluralize,
  sortProjects,
  type ProjectSort,
} from './dashboardData';
import { EmptyProjectsIllustration } from './Illustrations';
import { ProjectCard } from './ProjectCard';
import { CardBoundary } from '../components/app/RegionBoundary';
import { appLink } from './navLink';

const NARROW_QUERY = '(max-width: 400px)';

interface RecentProjectsProps {
  projects: ProjectSummary[];
  currentId: string;
  liveDoc: ProjectDoc | null;
  now: number;
  highlightId: string | null;
  /** False while this browser can't save projects: storage is full or blocked. */
  writable: boolean;
  searchRef: RefObject<HTMLInputElement | null>;
  /** The search text and its setter when the page keeps it; local otherwise. */
  search?: readonly [string, (query: string) => void] | undefined;
  view?: readonly ['grid' | 'list', (view: 'grid' | 'list') => void];
  onOpen(id: string): void;
  /** Returns the copy's id, or null when no copy was made. */
  onDuplicate(id: string): string | null;
  onExport(id: string): void;
  onRename(id: string, name: string): void;
  onDelete(id: string): void;
  onNewProject(): void;
  onImport(): void;
}

export function RecentProjects({
  projects,
  currentId,
  liveDoc,
  now,
  highlightId,
  writable,
  searchRef,
  search,
  view,
  onOpen,
  onDuplicate,
  onExport,
  onRename,
  onDelete,
  onNewProject,
  onImport,
}: RecentProjectsProps) {
  const localQuery = useState('');
  const [query, setQuery] = search ?? localQuery;
  const [sort, setSort] = useState<ProjectSort>('recent');
  const [showAll, setShowAll] = useState(false);
  const browseRef = useRef<HTMLAnchorElement>(null);
  const clearRef = useRef<HTMLButtonElement>(null);
  const openButtons = useRef(new Map<string, HTMLButtonElement>());
  // The narrowest phones leave the field too little room for the full hint.
  const narrow = useMediaQuery(NARROW_QUERY);

  const searchable = projects.length > SEARCH_THRESHOLD;
  const searching = searchable && query.trim() !== '';
  const sorted = useMemo(
    () => sortProjects(projects, searchable ? sort : 'recent'),
    [projects, searchable, sort],
  );
  const matches = useMemo(
    () => (searching ? filterProjects(sorted, query) : sorted),
    [searching, sorted, query],
  );
  const visible = searching || showAll ? matches : matches.slice(0, RECENT_PREVIEW_COUNT);
  const hiddenCount = matches.length - visible.length;

  if (projects.length === 0) {
    return (
      <section className="dash-section dash-o-recent" aria-labelledby="dash-recent-title">
        <div className="dash-section__header">
          <h2 id="dash-recent-title" className="dash-section__title">
            Recent projects
          </h2>
        </div>
        <div className="dash-empty">
          <EmptyProjectsIllustration />
          {writable ? (
            <>
              <h3 className="dash-empty__title">Your projects will live here</h3>
              <p className="dash-empty__copy">
                Everything you design is saved in this browser as you work. Start from a template,
                or bring a project file from another computer.
              </p>
            </>
          ) : (
            <>
              <h3 className="dash-empty__title">Work won’t be kept in this browser</h3>
              <p className="dash-empty__copy">
                Its storage is full or blocked, so projects can’t be saved here. Start from a
                template or a project file, then export a project file to keep your work.
              </p>
            </>
          )}
          <div className="dash-empty__actions">
            <a ref={browseRef} className="button button--primary" {...appLink('templates')}>
              <PlusIcon size={16} strokeWidth={2.2} aria-hidden="true" />
              Browse templates
            </a>
            <button tabIndex={0} type="button" className="button" onClick={onImport}>
              <UploadIcon size={15} strokeWidth={2} aria-hidden="true" />
              Import a project file
            </button>
          </div>
        </div>
      </section>
    );
  }

  const registerOpen = (id: string) => (element: HTMLButtonElement | null) => {
    if (element) openButtons.current.set(id, element);
    else openButtons.current.delete(id);
  };

  /** A card's title, or with no card left, the empty state's first action. */
  const focusCard = (id: string | null) => {
    const target =
      id === null ? (browseRef.current ?? clearRef.current) : openButtons.current.get(id);
    target?.focus();
  };

  // Focus moves once the list has re-rendered after an action. Nothing waits
  // in state for a card to take it, so a card that mounts later (a search
  // emptying and refilling the list) leaves focus where the user put it.
  const afterRender = (move: () => void) => {
    window.requestAnimationFrame(move);
  };

  const neighborOf = (id: string): string | null => {
    const index = visible.findIndex((project) => project.id === id);
    const next = visible[index + 1] ?? visible[index - 1] ?? null;
    return next ? next.id : null;
  };

  /** A card the action took off the list hands focus to its neighbour. */
  const focusNeighborIfGone = (id: string) => {
    const next = neighborOf(id);
    afterRender(() => {
      if (!openButtons.current.has(id)) focusCard(next);
    });
  };

  const handleOpen = (id: string) => {
    onOpen(id);
    focusNeighborIfGone(id);
  };

  const handleRename = (id: string, name: string) => {
    onRename(id, name);
    focusNeighborIfGone(id);
  };

  const handleDuplicate = (id: string) => {
    const copyId = onDuplicate(id);
    if (copyId) afterRender(() => focusCard(copyId));
  };

  const handleDelete = (id: string) => {
    const next = neighborOf(id);
    onDelete(id);
    // A delete storage refused leaves the card, which keeps focus.
    afterRender(() => focusCard(openButtons.current.has(id) ? id : next));
  };

  return (
    <section className="dash-section dash-o-recent" aria-labelledby="dash-recent-title">
      <div className="dash-section__header dash-section__header--tools">
        <div className="dash-section__heading">
          <h2 id="dash-recent-title" className="dash-section__title">
            Recent projects
          </h2>
          <span className="dash-count" aria-label={`${projects.length} total`}>
            {projects.length}
          </span>
        </div>
        <div className="dash-tools">
          {view && (
            <div className="dash-segmented" role="group" aria-label="Project view">
              {(['grid', 'list'] as const).map((mode) => {
                const Icon = mode === 'grid' ? LayoutGridIcon : ListIcon;
                const label = mode === 'grid' ? 'Project grid' : 'Project list';
                return (
                  <button
                    key={mode}
                    type="button"
                    aria-label={label}
                    aria-pressed={mode === view[0]}
                    tabIndex={0}
                    {...tooltipProps(label)}
                    onClick={() => view[1](mode)}
                  >
                    <Icon size={15} aria-hidden="true" />
                  </button>
                );
              })}
            </div>
          )}
          {searchable ? (
            <>
              <div className="dash-search">
                <SearchIcon
                  className="dash-search__icon"
                  size={15}
                  strokeWidth={2}
                  aria-hidden="true"
                />
                <input
                  ref={searchRef}
                  type="search"
                  className="dash-search__input"
                  dir="auto"
                  placeholder={narrow ? 'Search' : 'Search projects'}
                  aria-label="Search projects"
                  title="Combine a project name with has:products, has:labels or is:empty. Use id:PROJECT-ID for an exact match."
                  aria-keyshortcuts="/"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key !== 'Escape') return;
                    event.preventDefault();
                    if (query) setQuery('');
                    else event.currentTarget.blur();
                  }}
                />
                {query ? (
                  <button
                    type="button"
                    className="dash-search__clear"
                    aria-label="Clear search"
                    tabIndex={0}
                    {...tooltipProps('Clear search', 'esc')}
                    onClick={() => {
                      setQuery('');
                      searchRef.current?.focus();
                    }}
                  >
                    <XIcon size={14} strokeWidth={2} aria-hidden="true" />
                  </button>
                ) : (
                  <kbd className="dash-search__kbd" aria-hidden="true">
                    /
                  </kbd>
                )}
              </div>
              <div className="dash-segmented" role="group" aria-label="Sort projects">
                <button
                  type="button"
                  aria-pressed={sort === 'recent'}
                  aria-label="Recent"
                  tabIndex={0}
                  {...tooltipProps('Sort by last edited')}
                  onClick={() => setSort('recent')}
                >
                  <Clock3Icon size={14} strokeWidth={2} aria-hidden="true" />
                  <span>Recent</span>
                </button>
                <button
                  type="button"
                  aria-pressed={sort === 'name'}
                  aria-label="A–Z"
                  tabIndex={0}
                  {...tooltipProps('Sort by name')}
                  onClick={() => setSort('name')}
                >
                  <ArrowDownAZIcon size={14} strokeWidth={2} aria-hidden="true" />
                  <span>A–Z</span>
                </button>
              </div>
            </>
          ) : null}
          <button
            tabIndex={0}
            type="button"
            className="button button--small dash-new-project"
            onClick={onNewProject}
            title="Start an empty project and pick its first design"
          >
            <PlusIcon size={14} strokeWidth={2.2} aria-hidden="true" />
            New project
          </button>
        </div>
      </div>

      {matches.length === 0 ? (
        <div className="dash-empty dash-empty--compact" role="status">
          <SearchIcon size={20} strokeWidth={1.75} aria-hidden="true" />
          <p className="dash-empty__title">No projects match “{query.trim()}”</p>
          <button
            tabIndex={0}
            ref={clearRef}
            type="button"
            className="button button--small"
            onClick={() => {
              setQuery('');
              searchRef.current?.focus();
            }}
          >
            Clear search
          </button>
        </div>
      ) : (
        <ul className="dash-projects" data-view={view?.[0] ?? 'grid'} role="list">
          {visible.map((summary) => (
            <li key={summary.id} className="dash-projects__item">
              <CardBoundary name="project card" resetKey={summary}>
                <ProjectCard
                  summary={summary}
                  isCurrent={summary.id === currentId}
                  liveDoc={summary.id === currentId ? liveDoc : null}
                  now={now}
                  highlight={summary.id === highlightId}
                  registerOpen={registerOpen(summary.id)}
                  onOpen={handleOpen}
                  onDuplicate={handleDuplicate}
                  onExport={onExport}
                  onRename={handleRename}
                  onDelete={handleDelete}
                />
              </CardBoundary>
            </li>
          ))}
        </ul>
      )}

      {!searching && matches.length > RECENT_PREVIEW_COUNT ? (
        <div className="dash-more">
          <button
            tabIndex={0}
            type="button"
            className="dash-more__button"
            aria-expanded={showAll}
            onClick={() => setShowAll((value) => !value)}
          >
            {showAll ? 'Show fewer' : `Show all ${pluralize(matches.length, 'project')}`}
            <ChevronDownIcon
              size={15}
              strokeWidth={2}
              aria-hidden="true"
              className={showAll ? 'is-flipped' : undefined}
            />
          </button>
          {!showAll && hiddenCount > 0 ? (
            <span className="dash-more__hint">{hiddenCount} more</span>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
