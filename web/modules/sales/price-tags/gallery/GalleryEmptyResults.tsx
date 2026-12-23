import { BookmarkPlusIcon, ClockIcon, LayoutGridIcon, SearchXIcon, StarIcon } from 'lucide-react';
import { countOf, formatCount } from '@erp/kit/format';
import { GalleryEmptyState } from './GalleryCards';
import { filterLabel } from './GalleryToolbar';
import { searchFallbacks, type GalleryFilter } from './galleryState';

/**
 * What the results area says when nothing is listed, always with a way on:
 * other categories or My templates that match the search, search ideas, or
 * the full library.
 */
export function GalleryEmptyResults({
  isLabelsMode,
  filter,
  query,
  hasCustomTemplates,
  counts,
  suggestions,
  onSelectFilter,
  onSearch,
  onClearSearch,
  onOpenStudio,
}: {
  isLabelsMode: boolean;
  filter: GalleryFilter;
  /** The trimmed search. */
  query: string;
  hasCustomTemplates: boolean;
  counts: Record<GalleryFilter, number>;
  suggestions: readonly string[];
  onSelectFilter(filter: GalleryFilter): void;
  /** Searches the whole library for `query` ('' browses all of it). */
  onSearch(query: string): void;
  onClearSearch(): void;
  onOpenStudio(): void;
}) {
  const showingCustom = filter === 'custom';
  const browseAllButton = (
    <button tabIndex={0} type="button" className="button" onClick={() => onSearch('')}>
      {isLabelsMode ? 'Browse all labels' : 'Browse all templates'}
    </button>
  );

  if (query !== '' && !(showingCustom && !hasCustomTemplates)) {
    const elsewhere = searchFallbacks(counts, filter);
    return (
      <GalleryEmptyState
        icon={<SearchXIcon size={22} />}
        title={`No ${isLabelsMode ? 'labels' : 'templates'} match “${query}”`}
        actions={
          <>
            {elsewhere.all > 0 ? (
              <button
                tabIndex={0}
                type="button"
                className="button button--primary"
                onClick={() => onSelectFilter('all')}
              >
                Search all categories ({formatCount(elsewhere.all)})
              </button>
            ) : null}
            {elsewhere.custom > 0 ? (
              <button
                tabIndex={0}
                type="button"
                className={elsewhere.all > 0 ? 'button' : 'button button--primary'}
                onClick={() => onSelectFilter('custom')}
              >
                Search my templates ({formatCount(elsewhere.custom)})
              </button>
            ) : null}
            <button tabIndex={0} type="button" className="button" onClick={onClearSearch}>
              Clear search
            </button>
          </>
        }
      >
        <p>
          {elsewhere.custom > 0
            ? `${countOf(elsewhere.custom, 'saved template')} in My templates ${
                elsewhere.custom === 1 ? 'matches' : 'match'
              } it.`
            : filter === 'all'
              ? 'Try a shorter word, a colour name, or an Arabic term.'
              : `Nothing in ${filterLabel(filter, isLabelsMode)} matches that search.`}
        </p>
        {!showingCustom ? (
          <p className="template-gallery__suggestions">
            <span>Try</span>
            {suggestions.map((suggestion) => (
              <button
                tabIndex={0}
                key={suggestion}
                type="button"
                className="template-gallery__suggestion"
                dir="auto"
                onClick={() => onSearch(suggestion)}
              >
                {suggestion}
              </button>
            ))}
          </p>
        ) : null}
      </GalleryEmptyState>
    );
  }
  if (showingCustom) {
    return (
      <GalleryEmptyState
        icon={<BookmarkPlusIcon size={22} />}
        title="No saved templates yet"
        actions={
          <>
            <button
              tabIndex={0}
              type="button"
              className="button button--primary"
              onClick={onOpenStudio}
            >
              Open the studio
            </button>
            {browseAllButton}
          </>
        }
      >
        <p>
          Open a design in the studio and choose “Save as template” in the Create panel. Saved
          templates are available in every project.
        </p>
      </GalleryEmptyState>
    );
  }
  if (filter === 'favorites') {
    return (
      <GalleryEmptyState
        icon={<StarIcon size={22} />}
        title="No favourites yet"
        actions={browseAllButton}
      >
        <p>
          Star a template — or press <kbd>F</kbd> on a focused card — to keep it one click away.
        </p>
      </GalleryEmptyState>
    );
  }
  if (filter === 'recent') {
    return (
      <GalleryEmptyState
        icon={<ClockIcon size={22} />}
        title="Nothing used yet"
        actions={browseAllButton}
      >
        <p>Templates you use appear here, most recent first.</p>
      </GalleryEmptyState>
    );
  }
  return (
    <GalleryEmptyState
      icon={<LayoutGridIcon size={22} />}
      title={
        filter === 'arabic'
          ? 'No Arabic templates yet'
          : `No ${filterLabel(filter, isLabelsMode).toLowerCase()} templates yet`
      }
      actions={browseAllButton}
    >
      <p>New layouts are added regularly. Browse the full library for now.</p>
    </GalleryEmptyState>
  );
}
