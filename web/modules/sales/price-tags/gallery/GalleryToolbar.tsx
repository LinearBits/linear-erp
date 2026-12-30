import { useEffect, useRef, useState } from 'react';
import type { KeyboardEvent as ReactKeyboardEvent, ReactNode, RefObject } from 'react';
import {
  BookmarkPlusIcon,
  ClockIcon,
  Grid3x3Icon,
  LayoutGridIcon,
  SearchIcon,
  StarIcon,
  XIcon,
} from 'lucide-react';
import { countOf, formatCount } from '@erp/kit/format';
import { LABEL_CATEGORIES, TEMPLATE_CATEGORIES } from '@linearbits/label-templates';
import { tooltipProps } from '../components/app/useTooltip';
import type { TemplateGalleryDensity } from '../templates/templatePreferences';
import { classNames } from './GalleryCards';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { writeGallerySearch, type galleryView, type GalleryFilter } from './galleryState';

type GalleryCategory = (typeof TEMPLATE_CATEGORIES)[number] | (typeof LABEL_CATEGORIES)[number];

const categoryNames = (categories: readonly GalleryCategory[]) =>
  Object.fromEntries(categories.map((entry) => [entry.id, entry.name]));

/** `own` is the gallery's own category list: its names win where both lists share an id. */
const filterLabels = (
  own: readonly GalleryCategory[],
  other: readonly GalleryCategory[],
): Record<GalleryFilter, string> => ({
  all: 'All',
  ads: 'Ad designs',
  grocery: 'Grocery',
  clothing: 'Clothing',
  sale: 'Sale',
  seasonal: 'Seasonal',
  minimal: 'Minimal',
  bold: 'Bold',
  labels: 'Labels',
  shipping: 'Shipping',
  address: 'Address',
  barcode: 'Barcode',
  product: 'Product & Shelf',
  badges: 'Badges',
  brother: 'Brother DK',
  thermal: 'Thermal Rolls',
  ...categoryNames(other),
  ...categoryNames(own),
  arabic: 'Arabic',
  favorites: 'Favorites',
  recent: 'Recent',
  custom: 'My templates',
});

const RETAIL_FILTER_LABELS = filterLabels(TEMPLATE_CATEGORIES, LABEL_CATEGORIES);
const LABEL_FILTER_LABELS = filterLabels(LABEL_CATEGORIES, TEMPLATE_CATEGORIES);

/**
 * A filter's name as its pill shows it. The retail and the label galleries
 * share category ids such as "sale" under different names.
 */
export function filterLabel(filter: GalleryFilter, isLabelsMode: boolean): string {
  return (isLabelsMode ? LABEL_FILTER_LABELS : RETAIL_FILTER_LABELS)[filter];
}

/**
 * The gallery's sticky toolbar: the search (focused by "/"), the card-size
 * segments, and the filter pills with their live counts.
 */
function revealFilter(strip: HTMLElement, button: HTMLElement) {
  const row = strip.getBoundingClientRect();
  const item = button.getBoundingClientRect();
  const inset = 8;
  if (item.left < row.left + inset) strip.scrollLeft += item.left - row.left - inset;
  else if (item.right > row.right - inset) strip.scrollLeft += item.right - row.right + inset;
}

function moveFilterFocus(event: ReactKeyboardEvent<HTMLDivElement>) {
  if (
    event.altKey ||
    event.metaKey ||
    event.ctrlKey ||
    !['Home', 'End', 'ArrowLeft', 'ArrowRight'].includes(event.key)
  )
    return;
  const host = event.currentTarget;
  const buttons = Array.from(host.querySelectorAll('button'));
  const index = buttons.findIndex((button) => button === event.target);
  if (index === -1) return;
  const rtl = getComputedStyle(host).direction === 'rtl';
  const step = (event.key === 'ArrowRight') !== rtl ? 1 : -1;
  const next =
    event.key === 'Home'
      ? 0
      : event.key === 'End'
        ? buttons.length - 1
        : (index + step + buttons.length) % buttons.length;
  event.preventDefault();
  event.stopPropagation();
  buttons[next]?.focus({ preventScroll: true });
}

export function GalleryToolbar({
  view,
  onViewChange,
  activeId,
  toolbarRef,
  searchRef,
  stuck,
  isLabelsMode,
  isSheet,
  gridId,
  query,
  onQueryChange,
  onSearchArrowDown,
  density,
  onDensityChange,
  categories,
  filter,
  counts,
  onSelectFilter,
}: {
  view: ReturnType<typeof galleryView>;
  onViewChange(view: ReturnType<typeof galleryView>): void;
  activeId: string | null;
  toolbarRef: RefObject<HTMLDivElement | null>;
  searchRef: RefObject<HTMLInputElement | null>;
  stuck: boolean;
  isLabelsMode: boolean;
  isSheet: boolean;
  gridId: string;
  query: string;
  onQueryChange(query: string): void;
  /** Moves focus into the results; false when there is nothing to focus. */
  onSearchArrowDown(): boolean;
  density: TemplateGalleryDensity;
  onDensityChange(density: TemplateGalleryDensity): void;
  categories: readonly GalleryCategory[];
  filter: GalleryFilter;
  counts: Record<GalleryFilter, number>;
  onSelectFilter(filter: GalleryFilter): void;
}) {
  const filtersRef = useRef<HTMLDivElement>(null);
  const [copyMessage, setCopyMessage] = useState('');
  useEffect(() => setCopyMessage(''), [activeId, view, filter, query]);
  useEffect(() => {
    const strip = filtersRef.current;
    if (!strip) return;
    const reveal = () => {
      const button =
        strip.querySelector<HTMLButtonElement>('button:focus') ??
        strip.querySelector<HTMLButtonElement>('[aria-pressed="true"]');
      if (button) revealFilter(strip, button);
    };
    reveal();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(reveal);
    observer.observe(strip);
    return () => observer.disconnect();
  }, [filter, isLabelsMode]);
  const renderPill = (id: GalleryFilter, content: ReactNode, extraClass?: string) => {
    const selected = filter === id;
    const count = counts[id];
    return (
      <button
        tabIndex={0}
        key={id}
        type="button"
        className={classNames(
          'template-gallery__pill',
          extraClass,
          selected && 'is-active',
          count === 0 && !selected && 'is-empty',
        )}
        aria-pressed={selected}
        aria-label={`${filterLabel(id, isLabelsMode)}, ${countOf(count, 'template')}`}
        onClick={() => onSelectFilter(id)}
      >
        {content}
        <span className="template-gallery__count" aria-hidden="true">
          {formatCount(count)}
        </span>
      </button>
    );
  };

  const onSearchKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      if (query !== '') onQueryChange('');
      else event.currentTarget.blur();
    } else if (event.key === 'ArrowDown' && onSearchArrowDown()) {
      event.preventDefault();
    }
  };

  return (
    <div ref={toolbarRef} className={classNames('template-gallery__toolbar', stuck && 'is-stuck')}>
      <div className="template-gallery__toolbar-row">
        <div className="template-gallery__search">
          <SearchIcon size={16} aria-hidden="true" />
          <input
            ref={searchRef}
            type="search"
            aria-label={isLabelsMode ? 'Search labels' : 'Search templates'}
            aria-controls={gridId}
            aria-keyshortcuts="/"
            placeholder={
              isLabelsMode
                ? isSheet
                  ? 'Search labels · ابحث'
                  : 'Search labels, printers or roll sizes · ابحث'
                : isSheet
                  ? 'Search templates · ابحث'
                  : 'Search templates, tags or colors · ابحث'
            }
            value={query}
            maxLength={120}
            onChange={(event) => onQueryChange(event.target.value)}
            onKeyDown={onSearchKeyDown}
          />
          {query !== '' ? (
            <button
              type="button"
              className="template-gallery__search-clear"
              aria-label="Clear search"
              tabIndex={0}
              {...tooltipProps('Clear search', 'esc')}
              onClick={() => {
                onQueryChange('');
                searchRef.current?.focus();
              }}
            >
              <XIcon size={14} aria-hidden="true" />
            </button>
          ) : (
            <kbd className="template-gallery__kbd" aria-hidden="true">
              /
            </kbd>
          )}
        </div>
        <div className="template-gallery__density" role="group" aria-label="Card size">
          <button
            type="button"
            className={density === 'comfortable' ? 'is-active' : ''}
            aria-pressed={density === 'comfortable'}
            aria-label="Comfortable cards"
            onClick={() => onDensityChange('comfortable')}
            tabIndex={0}
            {...tooltipProps('Comfortable — larger previews')}
          >
            <LayoutGridIcon size={14} aria-hidden="true" />
            <span>Comfortable</span>
          </button>
          <button
            type="button"
            className={density === 'compact' ? 'is-active' : ''}
            aria-pressed={density === 'compact'}
            aria-label="Compact cards"
            onClick={() => onDensityChange('compact')}
            tabIndex={0}
            {...tooltipProps('Compact — more templates per row')}
          >
            <Grid3x3Icon size={14} aria-hidden="true" />
            <span>Compact</span>
          </button>
        </div>
      </div>

      {filter !== 'custom' && (
        <div className="template-gallery__options">
          <select
            aria-label="Default template orientation"
            value={view.shape}
            onChange={(event) => onViewChange({ ...view, shape: event.target.value })}
          >
            <option value="">All shapes</option>
            <option value="portrait">Portrait</option>
            <option value="landscape">Landscape</option>
            <option value="square">Square</option>
          </select>
          <select
            aria-label="Template order"
            value={view.order}
            onChange={(event) => onViewChange({ ...view, order: event.target.value })}
          >
            <option value="">Default order</option>
            <option value="name">Name A–Z</option>
            <option value="size">Smallest first</option>
          </select>
          <button
            tabIndex={0}
            className="button button--small"
            type="button"
            onClick={async () => {
              const search = writeGallerySearch('', { ...view, query, filter, template: activeId });
              const copied = await writeTextToClipboard(
                `${window.location.origin}${window.location.pathname}${search}`,
              );
              setCopyMessage(copied ? 'Link copied' : 'Could not copy link');
            }}
          >
            Copy gallery link
          </button>
          <span role="status">{copyMessage}</span>
        </div>
      )}
      <div
        className="template-gallery__filters"
        ref={filtersRef}
        onKeyDown={moveFilterFocus}
        onFocus={(event) => {
          if (event.target instanceof HTMLButtonElement)
            revealFilter(event.currentTarget, event.target);
        }}
        role="group"
        aria-label={isLabelsMode ? 'Filter labels' : 'Filter templates'}
      >
        {categories.map((entry) => renderPill(entry.id, <span>{entry.name}</span>))}
        <span className="template-gallery__filter-divider" aria-hidden="true" />
        {renderPill(
          'arabic',
          <span>
            <span lang="ar" dir="rtl">
              العربية
            </span>{' '}
            · Arabic
          </span>,
        )}
        {renderPill(
          'favorites',
          <>
            <StarIcon size={13} aria-hidden="true" />
            <span>Favorites</span>
          </>,
        )}
        {renderPill(
          'recent',
          <>
            <ClockIcon size={13} aria-hidden="true" />
            <span>Recent</span>
          </>,
        )}
        {!isLabelsMode &&
          renderPill(
            'custom',
            <>
              <BookmarkPlusIcon size={13} aria-hidden="true" />
              <span>My templates</span>
            </>,
          )}
      </div>
    </div>
  );
}
