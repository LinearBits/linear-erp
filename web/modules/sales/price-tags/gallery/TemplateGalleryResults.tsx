import type { KeyboardEvent as ReactKeyboardEvent } from 'react';
import { XIcon } from 'lucide-react';
import { formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import type { ProjectSettings } from '../types';
import type { CustomTemplate } from '../templates/customTemplates';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';
import type { TemplateGalleryDensity } from '../templates/templatePreferences';
import type { GalleryFilter, GalleryFilterCounts } from './galleryState';
import { CardBoundary } from '../components/app/RegionBoundary';
import { CustomTemplateCard, TemplateCard } from './GalleryCards';
import { GalleryEmptyResults } from './GalleryEmptyResults';
import { filterLabel } from './GalleryToolbar';

export interface TemplateGalleryResultsProps {
  isLabelsMode: boolean;
  filter: GalleryFilter;
  query: string;
  trimmedQuery: string;
  showingCustom: boolean;
  resultCount: number;
  resultNoun: string;
  filtersActive: boolean;
  hintId: string;
  gridId: string;
  density: TemplateGalleryDensity;
  tabStopKey: string | null;
  previewBox: { width: number; height: number; max: number };
  visibleCustom: CustomTemplate[];
  hasCustomTemplates: boolean;
  filtered: LabelTemplate[];
  activeId: string;
  favoriteIds: ReadonlySet<string>;
  poppedId: string | null;
  deletingId: string | null;
  settings: ProjectSettings;
  counts: GalleryFilterCounts;
  suggestions: readonly string[];
  themeFor(template: LabelTemplate): TemplateTheme;
  setGridElement(el: HTMLDivElement | null): void;
  registerItem(key: string): (element: HTMLButtonElement | null) => void;
  onFocusItem(key: string): void;
  onGridKeyDown(
    event: ReactKeyboardEvent<HTMLButtonElement>,
    key: string,
    actions: { use(): void; favorite?: (() => void) | undefined },
  ): void;
  onInsertCustom(template: CustomTemplate): void;
  onAskDeleteCustom(id: string): void;
  onCancelDeleteCustom(id: string): void;
  onConfirmDeleteCustom(id: string): void;
  onSelectTemplate(id: string, trigger?: HTMLButtonElement): void;
  onApplyTemplate(template: LabelTemplate): void;
  onToggleFavorite(id: string): void;
  onPopEnd(): void;
  onSelectFilter(next: GalleryFilter): void;
  onSearchAll(next: string): void;
  onClearSearch(): void;
  onOpenStudio(): void;
}

export function TemplateGalleryHero({ isLabelsMode }: { isLabelsMode: boolean }) {
  if (isLabelsMode) {
    return (
      <section className="template-gallery__hero">
        <p className="template-gallery__eyebrow">Label printer library</p>
        <h2>Print-ready labels for roll and thermal printers</h2>
        <p className="template-gallery__lede">
          Brother DK die-cut labels, DYMO rolls, and generic thermal stock for barcode stickers,
          shipping, and product tags. Every design prints to exact roll sizes.
        </p>
      </section>
    );
  }
  return (
    <section className="template-gallery__hero">
      <p className="template-gallery__eyebrow">Template library</p>
      <h2>Start with a retail-ready design</h2>
      <p className="template-gallery__lede">
        Arabic and English grocery ads, fashion campaigns, price tags and sale signs. Every template
        has editable pricing and prints to size.
      </p>
    </section>
  );
}

export function TemplateGalleryResults({
  isLabelsMode,
  filter,
  trimmedQuery,
  showingCustom,
  resultCount,
  resultNoun,
  filtersActive,
  hintId,
  gridId,
  density,
  tabStopKey,
  previewBox,
  visibleCustom,
  hasCustomTemplates,
  filtered,
  activeId,
  favoriteIds,
  poppedId,
  deletingId,
  settings,
  counts,
  suggestions,
  themeFor,
  setGridElement,
  registerItem,
  onFocusItem,
  onGridKeyDown,
  onInsertCustom,
  onAskDeleteCustom,
  onCancelDeleteCustom,
  onConfirmDeleteCustom,
  onSelectTemplate,
  onApplyTemplate,
  onToggleFavorite,
  onPopEnd,
  onSelectFilter,
  onSearchAll,
  onClearSearch,
  onOpenStudio,
}: TemplateGalleryResultsProps) {
  return (
    <section
      className="template-gallery__results"
      aria-label={isLabelsMode ? 'Labels' : 'Templates'}
    >
      <div className="template-gallery__summary">
        <p className="template-gallery__summary-text" aria-live="polite">
          <strong>{formatCount(resultCount)}</strong> {plural(resultCount, resultNoun)}
          {filter !== 'all' && !showingCustom ? (
            <>
              {' '}
              in <strong>{filterLabel(filter, isLabelsMode)}</strong>
            </>
          ) : null}
          {trimmedQuery !== '' ? (
            <>
              {' '}
              matching “<strong dir="auto">{trimmedQuery}</strong>”
            </>
          ) : null}
        </p>
        {filtersActive ? (
          <button
            tabIndex={0}
            type="button"
            className="template-gallery__reset"
            onClick={() => onSearchAll('')}
          >
            <XIcon size={13} aria-hidden="true" /> Clear filters
          </button>
        ) : null}
        <p className="template-gallery__keys" id={hintId} hidden={resultCount === 0}>
          <span className="template-gallery__keys-group">
            <kbd aria-hidden="true">←</kbd>
            <kbd aria-hidden="true">→</kbd>
            <kbd aria-hidden="true">↑</kbd>
            <kbd aria-hidden="true">↓</kbd>
            <span aria-hidden="true">browse</span>
            <span className="template-gallery__sr">Arrow keys move between templates.</span>
          </span>
          <span className="template-gallery__keys-group">
            <kbd aria-hidden="true">↵</kbd>
            <span aria-hidden="true">{showingCustom ? 'add' : 'use'}</span>
            <span className="template-gallery__sr">
              {showingCustom ? 'Enter adds it to the canvas.' : 'Enter uses the template.'}
            </span>
          </span>
          {!showingCustom ? (
            <span className="template-gallery__keys-group">
              <kbd aria-hidden="true">F</kbd>
              <span aria-hidden="true">favourite</span>
              <span className="template-gallery__sr">F toggles favourite.</span>
            </span>
          ) : null}
        </p>
      </div>

      {resultCount > 0 ? (
        <div
          ref={setGridElement}
          id={gridId}
          className={`template-gallery__grid is-${density}`}
          role="list"
          aria-label={
            showingCustom ? 'My templates' : `${filterLabel(filter, isLabelsMode)} templates`
          }
        >
          {showingCustom
            ? visibleCustom.map((template) => (
                <CardBoundary key={template.id} name="template card" resetKey={template}>
                  <CustomTemplateCard
                    template={template}
                    settings={settings}
                    confirming={deletingId === template.id}
                    tabbable={template.id === tabStopKey}
                    hintId={hintId}
                    previewBox={previewBox}
                    registerRef={registerItem(template.id)}
                    onFocusItem={() => onFocusItem(template.id)}
                    onGridKeyDown={(event) =>
                      onGridKeyDown(event, template.id, {
                        use: () => onInsertCustom(template),
                      })
                    }
                    onInsert={() => onInsertCustom(template)}
                    onAskDelete={() => onAskDeleteCustom(template.id)}
                    onCancelDelete={() => onCancelDeleteCustom(template.id)}
                    onConfirmDelete={() => onConfirmDeleteCustom(template.id)}
                  />
                </CardBoundary>
              ))
            : filtered.map((template) => (
                <CardBoundary key={template.id} name="template card" resetKey={template}>
                  <TemplateCard
                    template={template}
                    theme={themeFor(template)}
                    settings={settings}
                    active={template.id === activeId}
                    favorite={favoriteIds.has(template.id)}
                    popping={poppedId === template.id}
                    tabbable={template.id === tabStopKey}
                    hintId={hintId}
                    previewBox={previewBox}
                    registerRef={registerItem(template.id)}
                    onFocusItem={() => onFocusItem(template.id)}
                    onGridKeyDown={(event) =>
                      onGridKeyDown(event, template.id, {
                        use: () => onApplyTemplate(template),
                        favorite: () => onToggleFavorite(template.id),
                      })
                    }
                    onSelect={(trigger) => onSelectTemplate(template.id, trigger)}
                    onUse={() => onApplyTemplate(template)}
                    onToggleFavorite={() => onToggleFavorite(template.id)}
                    onPopEnd={onPopEnd}
                  />
                </CardBoundary>
              ))}
        </div>
      ) : (
        <GalleryEmptyResults
          isLabelsMode={isLabelsMode}
          filter={filter}
          query={trimmedQuery}
          hasCustomTemplates={hasCustomTemplates}
          counts={counts}
          suggestions={suggestions}
          onSelectFilter={onSelectFilter}
          onSearch={onSearchAll}
          onClearSearch={onClearSearch}
          onOpenStudio={onOpenStudio}
        />
      )}
    </section>
  );
}
