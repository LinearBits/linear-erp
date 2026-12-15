import {
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react';
import { ArrowLeft, X } from 'lucide-react';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { AppHeader } from '../components/app/AppHeader';
import { tooltipProps } from '../components/app/useTooltip';
import { pageFromPathname, previousPage } from '../components/app/appNavigation';
import { useMediaQuery } from '../hooks/useMediaQuery';
import { subscribeKey } from '../lib/storage';
import { isTypingTarget } from '../lib/typingTarget';
import { useProjectStore } from '../store/projectStore';
import {
  type CustomTemplate,
  deleteCustomTemplate,
  customTemplateProduct,
  instantiateCustomTemplate,
  listCustomTemplates,
  subscribeCustomTemplates,
} from '../templates/customTemplates';
import {
  TEMPLATES,
  TEMPLATE_CATEGORIES,
  LABEL_TEMPLATES,
  LABEL_CATEGORIES,
  type LabelTemplate,
} from '@linearbits/label-templates';
import {
  type GalleryFilter,
  type SizeChoice,
  availableSearchSuggestions,
  countGalleryFilters,
  countGridColumns,
  defaultSizeChoice,
  filterGalleryTemplates,
  isNewProjectSearch,
  matchesCustomTemplateName,
  neighborKeyAfterRemoval,
  nextGridIndex,
  opensTemplateSheet,
  readGalleryParams,
  readGalleryTemplateId,
  recordedSheetState,
  templateSizeFromChoice,
  withSheetState,
  writeGallerySearch,
} from './galleryState';
import {
  loadTemplatePreferences,
  recordRecentTemplate,
  setTemplateGalleryDensity,
  templatePreferencesKey,
  toggleFavoriteTemplate,
  updateTemplatePreferences,
  type TemplateGalleryDensity,
  type TemplatePreferences,
} from '../templates/templatePreferences';
import { CardBoundary, dialogFallback, regionFallback } from '../components/app/RegionBoundary';
import { classNames, CustomTemplateCard, TemplateCard } from './GalleryCards';
import { GalleryEmptyResults } from './GalleryEmptyResults';
import { filterLabel, GalleryToolbar } from './GalleryToolbar';
import { startRequestedProject } from './requestedProject';
import {
  cardPreviewBox,
  scrollResultsToTop,
  useGridCellWidth,
  useStickyToolbar,
} from './galleryLayout';
import { TemplateDetail } from './TemplateDetail';
import { instantiateTemplate, templateSeedProduct } from '../templates/instantiate';
import './gallery.css';

export { CustomTemplateCard } from './GalleryCards';
export { SizeChooser } from './TemplateOptions';

interface TemplateGalleryPageProps {
  /** Another tab's clash with the open project, shown under the header. */
  banner?: ReactNode | undefined;
  mode?: 'templates' | 'labels' | undefined;
  onBackToEditor(): void;
  onUseTemplate(): void;
}

const SHEET_QUERY = '(max-width: 900px)';
const SEARCH_SUGGESTIONS = ['sale', 'ramadan', 'fashion', 'shelf', 'poster', 'عربي'] as const;

const LABEL_SEARCH_SUGGESTIONS = [
  'shipping',
  'barcode',
  'brother',
  'thermal',
  'address',
  'عربي',
] as const;

export function TemplateGalleryPage({
  banner,
  mode,
  onBackToEditor,
  onUseTemplate,
}: TemplateGalleryPageProps) {
  const isLabelsMode =
    mode === 'labels' ||
    pageFromPathname(typeof window === 'undefined' ? '' : window.location.pathname) === 'labels';
  const catalogTemplates = isLabelsMode ? LABEL_TEMPLATES : TEMPLATES;
  const categories = isLabelsMode ? LABEL_CATEGORIES : TEMPLATE_CATEGORIES;

  const settings = useProjectStore((state) => state.settings);
  const projectName = useProjectStore((state) => state.meta.name);
  const addLabel = useProjectStore((state) => state.addLabel);
  const addLabelWithProduct = useProjectStore((state) => state.addLabelWithProduct);
  const setEditingLabel = useProjectStore((state) => state.setEditingLabel);

  const [initialUrl] = useState(() =>
    readGalleryParams(typeof window === 'undefined' ? '' : window.location.search),
  );
  const [startsNewProject] = useState(
    () => typeof window !== 'undefined' && isNewProjectSearch(window.location.search),
  );
  const [query, setQuery] = useState(initialUrl.query);
  const [filter, setFilter] = useState<GalleryFilter>(initialUrl.filter);
  const [customTemplates, setCustomTemplates] = useState<CustomTemplate[]>(() =>
    listCustomTemplates(),
  );
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [activeId, setActiveId] = useState<string>(
    () =>
      (typeof window === 'undefined' ? null : readGalleryTemplateId(window.location.search)) ??
      catalogTemplates[0]!.id,
  );
  const [focusKey, setFocusKey] = useState<string | null>(null);
  const [preferences, setPreferences] = useState<TemplatePreferences>(() =>
    loadTemplatePreferences(),
  );
  const [themeByTemplate, setThemeByTemplate] = useState<Record<string, string>>({});
  const [sizeByTemplate, setSizeByTemplate] = useState<Record<string, SizeChoice>>({});
  const [poppedId, setPoppedId] = useState<string | null>(null);
  const isSheet = useMediaQuery(SHEET_QUERY);
  // A phone opened on a `?template=` link lands on that template's details.
  const [sheetOpen, setSheetOpen] = useState(() => {
    if (!isSheet || typeof window === 'undefined') return false;
    return opensTemplateSheet(window.history.state, window.location.search, (id) =>
      catalogTemplates.some((template) => template.id === id),
    );
  });
  const [cameFromStudio] = useState(() => previousPage() === 'editor');
  const [gridElement, setGridElement] = useState<HTMLDivElement | null>(null);

  // The editor takes a moment to open; a second press meanwhile would add the design again.
  const usedRef = useRef(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const mainRef = useRef<HTMLElement>(null);
  const toolbarRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const detailRef = useRef<HTMLElement>(null);
  const sheetCloseRef = useRef<HTMLButtonElement>(null);
  const sheetTriggerRef = useRef<HTMLButtonElement | null>(null);
  const itemRefs = useRef(new Map<string, HTMLButtonElement>());

  const hintId = useId();
  const detailTitleId = useId();
  const gridId = useId();
  const stuck = useStickyToolbar(rootRef, mainRef, toolbarRef);
  const cellWidth = useGridCellWidth(gridElement, preferences.density);

  useEffect(() => subscribeCustomTemplates(setCustomTemplates), []);

  useEffect(
    () => subscribeKey(templatePreferencesKey(), () => setPreferences(loadTemplatePreferences())),
    [],
  );

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const page = pageFromPathname(window.location.pathname);
      if (page !== 'templates' && page !== 'labels') return;
      const next = writeGallerySearch(window.location.search, {
        filter,
        query,
        template: activeId === catalogTemplates[0]!.id ? null : activeId,
      });
      if (next === window.location.search) return;
      window.history.replaceState(
        window.history.state,
        '',
        `${window.location.pathname}${next}${window.location.hash}`,
      );
    }, 150);
    return () => window.clearTimeout(timer);
  }, [filter, query, activeId, catalogTemplates]);

  useEffect(() => {
    const handlePop = () => {
      const page = pageFromPathname(window.location.pathname);
      if (page !== 'templates' && page !== 'labels') return;
      const next = readGalleryParams(window.location.search);
      setFilter(next.filter);
      setQuery(next.query);
      const templateId = readGalleryTemplateId(window.location.search);
      if (templateId) setActiveId(templateId);
    };
    window.addEventListener('popstate', handlePop);
    return () => window.removeEventListener('popstate', handlePop);
  }, []);

  const collections = useMemo(
    () => ({
      favoriteIds: preferences.favoriteIds,
      recentIds: preferences.recentIds,
    }),
    [preferences.favoriteIds, preferences.recentIds],
  );

  const favoriteIds = useMemo(() => new Set(preferences.favoriteIds), [preferences.favoriteIds]);

  const visibleCustom = useMemo(
    () => customTemplates.filter((template) => matchesCustomTemplateName(template.name, query)),
    [customTemplates, query],
  );

  const customNames = useMemo(
    () => customTemplates.map((template) => template.name),
    [customTemplates],
  );

  const filtered = useMemo(
    () => filterGalleryTemplates(catalogTemplates, filter, query, collections),
    [catalogTemplates, filter, query, collections],
  );

  const counts = useMemo(
    () => countGalleryFilters(catalogTemplates, query, collections, customNames),
    [catalogTemplates, query, collections, customNames],
  );

  const suggestions = useMemo(
    () =>
      availableSearchSuggestions(
        catalogTemplates,
        isLabelsMode ? LABEL_SEARCH_SUGGESTIONS : SEARCH_SUGGESTIONS,
        4,
      ),
    [catalogTemplates, isLabelsMode],
  );

  useEffect(() => {
    if (filtered.length > 0 && !filtered.some((template) => template.id === activeId)) {
      setActiveId(filtered[0]!.id);
    }
  }, [activeId, filtered]);

  const showingCustom = filter === 'custom';
  const itemKeys = useMemo(
    () =>
      showingCustom
        ? visibleCustom.map((template) => template.id)
        : filtered.map((template) => template.id),
    [showingCustom, visibleCustom, filtered],
  );
  const tabStopKey =
    focusKey !== null && itemKeys.includes(focusKey)
      ? focusKey
      : !showingCustom && itemKeys.includes(activeId)
        ? activeId
        : (itemKeys[0] ?? null);

  const active =
    filtered.find((template) => template.id === activeId) ?? filtered[0] ?? catalogTemplates[0];
  const hasDetail = filtered.length > 0;
  const themeFor = (template: LabelTemplate) =>
    template.themes.find((theme) => theme.id === themeByTemplate[template.id]) ??
    template.themes[0];
  const sizeChoiceFor = (template: LabelTemplate) =>
    sizeByTemplate[template.id] ?? defaultSizeChoice(template.defaultSizeId);
  const activeTheme = themeFor(active!);
  const activeChoice = sizeChoiceFor(active!);
  const activeSize = templateSizeFromChoice(activeChoice, active!.minSizeMm);
  const sheetVisible = isSheet && sheetOpen && hasDetail;

  const commitPreferences = (change: (stored: TemplatePreferences) => TemplatePreferences) => {
    setPreferences(updateTemplatePreferences(change));
  };

  const toggleFavorite = (templateId: string) => {
    const adding = !favoriteIds.has(templateId);
    commitPreferences((stored) => toggleFavoriteTemplate(stored, templateId));
    setPoppedId(adding ? templateId : null);
  };

  const changeDensity = (density: TemplateGalleryDensity) => {
    commitPreferences((stored) => setTemplateGalleryDensity(stored, density));
  };

  const applyTemplate = (template: LabelTemplate) => {
    if (usedRef.current || !startRequestedProject()) return;
    usedRef.current = true;
    const size = templateSizeFromChoice(sizeChoiceFor(template), template.minSizeMm);
    const data = instantiateTemplate({
      template,
      themeId: themeFor(template)!.id,
      size,
    });
    const sample = templateSeedProduct(
      template,
      useProjectStore.getState().settings.currency,
      useProjectStore.getState().productOrder.length,
    );
    if (template.category === 'ads' && !sample) {
      const { products, productOrder } = useProjectStore.getState();
      const wantsFashion = template.tags.includes('fashion') || template.tags.includes('clothing');
      data.productId =
        productOrder.find((id) => {
          const product = products[id];
          if (!product) return false;
          return wantsFashion ? Boolean(product.sizes?.length) : !product.sizes?.length;
        }) ??
        productOrder[0] ??
        null;
    }
    const nodeId = sample ? addLabelWithProduct(data, sample) : addLabel(data);
    setEditingLabel(nodeId);
    commitPreferences((stored) => recordRecentTemplate(stored, template.id));
    onUseTemplate();
  };

  const insertCustomTemplate = (template: CustomTemplate) => {
    if (usedRef.current || !startRequestedProject()) return;
    usedRef.current = true;
    const data = instantiateCustomTemplate(template);
    const product = customTemplateProduct(template, useProjectStore.getState().settings.currency);
    const nodeId = product ? addLabelWithProduct(data, product) : addLabel(data);
    setEditingLabel(nodeId);
    onUseTemplate();
  };

  const favoriteFromGrid = (templateId: string) => {
    const leaving = filter === 'favorites' && favoriteIds.has(templateId);
    const fallback = leaving ? neighborKeyAfterRemoval(itemKeys, templateId) : null;
    toggleFavorite(templateId);
    if (!leaving) return;
    setFocusKey(fallback);
    if (fallback) {
      setActiveId(fallback);
      itemRefs.current.get(fallback)?.focus();
      return;
    }
    window.requestAnimationFrame(() => {
      const emptyAction = rootRef.current?.querySelector<HTMLElement>(
        '.template-gallery__empty button',
      );
      (emptyAction ?? searchRef.current)?.focus();
    });
  };

  const removeCustomTemplate = (id: string) => {
    const fallback = neighborKeyAfterRemoval(itemKeys, id);
    deleteCustomTemplate(id);
    setCustomTemplates(listCustomTemplates());
    setDeletingId(null);
    setFocusKey(fallback);
    if (fallback) {
      window.requestAnimationFrame(() => itemRefs.current.get(fallback)?.focus());
    } else {
      searchRef.current?.focus();
    }
  };

  const selectFilter = (next: GalleryFilter) => {
    setFilter(next);
    setDeletingId(null);
    setFocusKey(null);
    const toolbar = toolbarRef.current;
    const root = rootRef.current;
    if (stuck && toolbar && root) scrollResultsToTop(root, toolbar);
  };

  const searchAll = (next: string) => {
    setQuery(next);
    selectFilter('all');
  };

  const selectTemplate = (templateId: string, trigger?: HTMLButtonElement) => {
    setActiveId(templateId);
    setFocusKey(templateId);
    if (isSheet && trigger) {
      sheetTriggerRef.current = trigger;
      setSheetOpen(true);
    }
  };

  const closeSheet = useCallback(() => {
    setSheetOpen(false);
    const trigger = sheetTriggerRef.current;
    (trigger?.isConnected ? trigger : itemRefs.current.get(activeId))?.focus();
  }, [activeId]);

  useEffect(() => {
    if (!isSheet || !hasDetail) setSheetOpen(false);
  }, [isSheet, hasDetail]);

  // This history entry remembers the sheet, so a reload or Back/Forward
  // shows the gallery as the user left it.
  useEffect(() => {
    const page = pageFromPathname(window.location.pathname);
    if (page !== 'templates' && page !== 'labels') return;
    const state: unknown = window.history.state;
    if (recordedSheetState(state) === sheetVisible) return;
    window.history.replaceState(
      withSheetState(state, sheetVisible),
      '',
      `${window.location.pathname}${window.location.search}${window.location.hash}`,
    );
  }, [sheetVisible]);

  useEffect(() => {
    if (!sheetVisible) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const frame = window.requestAnimationFrame(() => sheetCloseRef.current?.focus());
    return () => {
      window.cancelAnimationFrame(frame);
      document.body.style.overflow = previous;
    };
  }, [sheetVisible]);

  useEffect(() => {
    if (sheetVisible) return;
    const handleKey = (event: KeyboardEvent) => {
      if (
        event.key !== '/' ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        isTypingTarget(event.target)
      ) {
        return;
      }
      event.preventDefault();
      searchRef.current?.focus();
      searchRef.current?.select();
    };
    document.addEventListener('keydown', handleKey);
    return () => document.removeEventListener('keydown', handleKey);
  }, [sheetVisible]);

  const handleSheetKeyDown = (event: ReactKeyboardEvent<HTMLElement>) => {
    if (!sheetVisible) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      closeSheet();
      return;
    }
    if (event.key !== 'Tab' || !detailRef.current) return;
    const focusable = Array.from(
      detailRef.current.querySelectorAll<HTMLElement>(
        'button:not([disabled]), select, input, [tabindex="0"]',
      ),
    ).filter((element) => element.offsetParent !== null);
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last!.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first!.focus();
    }
  };

  const handleGridKeyDown = (
    event: ReactKeyboardEvent<HTMLButtonElement>,
    key: string,
    actions: { use(): void; favorite?: (() => void) | undefined },
  ) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    if (event.key === 'Enter') {
      event.preventDefault();
      actions.use();
      return;
    }
    if ((event.key === 'f' || event.key === 'F') && actions.favorite) {
      event.preventDefault();
      actions.favorite();
      return;
    }
    const style = gridElement ? getComputedStyle(gridElement) : null;
    const next = nextGridIndex(
      itemKeys.indexOf(key),
      event.key,
      itemKeys.length,
      style ? countGridColumns(style.gridTemplateColumns) : 1,
      style?.direction === 'rtl',
    );
    if (next === null) return;
    event.preventDefault();
    const nextKey = itemKeys[next];
    setFocusKey(nextKey!);
    if (!showingCustom) setActiveId(nextKey!);
    itemRefs.current.get(nextKey!)?.focus();
  };

  const registerItem = (key: string) => (element: HTMLButtonElement | null) => {
    if (element) itemRefs.current.set(key, element);
    else itemRefs.current.delete(key);
  };

  const previewBox = cardPreviewBox(preferences.density, cellWidth);

  const trimmedQuery = query.trim();
  const resultCount = showingCustom ? visibleCustom.length : filtered.length;
  const filtersActive = filter !== 'all' || trimmedQuery !== '';
  const resultNoun = showingCustom ? 'saved template' : isLabelsMode ? 'label' : 'template';

  return (
    <div className="template-gallery" ref={rootRef}>
      <AppHeader
        current={isLabelsMode ? 'labels' : 'templates'}
        actions={
          cameFromStudio ? (
            <button
              type="button"
              className="button button--small template-gallery__back"
              aria-label="Back to studio"
              {...tooltipProps('Back to studio')}
              onClick={onBackToEditor}
            >
              <ArrowLeft size={14} aria-hidden="true" />
              <span>Back to studio</span>
            </button>
          ) : undefined
        }
      />
      {banner}
      <section className="template-gallery__main" aria-label="Template gallery" ref={mainRef}>
        {isLabelsMode ? (
          <section className="template-gallery__hero">
            <p className="template-gallery__eyebrow">Label printer library</p>
            <h2>Print-ready labels for roll and thermal printers</h2>
            <p className="template-gallery__lede">
              Brother DK die-cut labels, DYMO rolls, and generic thermal stock for barcode stickers,
              shipping, and product tags. Every design prints to exact roll sizes.
            </p>
          </section>
        ) : (
          <section className="template-gallery__hero">
            <p className="template-gallery__eyebrow">Template library</p>
            <h2>Start with a retail-ready design</h2>
            <p className="template-gallery__lede">
              Arabic and English grocery ads, fashion campaigns, price tags and sale signs. Every
              template has editable pricing and prints to size.
            </p>
          </section>
        )}

        <div className="template-gallery__sentinel" aria-hidden="true" />
        <GalleryToolbar
          toolbarRef={toolbarRef}
          searchRef={searchRef}
          stuck={stuck}
          isLabelsMode={isLabelsMode}
          isSheet={isSheet}
          gridId={gridId}
          query={query}
          onQueryChange={setQuery}
          onSearchArrowDown={() => {
            const key = tabStopKey ?? itemKeys[0];
            if (key === undefined) return false;
            itemRefs.current.get(key)?.focus();
            return true;
          }}
          density={preferences.density}
          onDensityChange={changeDensity}
          categories={categories}
          filter={filter}
          counts={counts}
          onSelectFilter={selectFilter}
        />

        <div className={classNames('template-gallery__layout', hasDetail && 'has-detail')}>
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
                  type="button"
                  className="template-gallery__reset"
                  onClick={() => searchAll('')}
                >
                  <X size={13} aria-hidden="true" /> Clear filters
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
                className={`template-gallery__grid is-${preferences.density}`}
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
                          onFocusItem={() => setFocusKey(template.id)}
                          onGridKeyDown={(event) =>
                            handleGridKeyDown(event, template.id, {
                              use: () => insertCustomTemplate(template),
                            })
                          }
                          onInsert={() => insertCustomTemplate(template)}
                          onAskDelete={() => setDeletingId(template.id)}
                          onCancelDelete={() => {
                            setDeletingId(null);
                            itemRefs.current.get(template.id)?.focus();
                          }}
                          onConfirmDelete={() => removeCustomTemplate(template.id)}
                        />
                      </CardBoundary>
                    ))
                  : filtered.map((template) => (
                      <CardBoundary key={template.id} name="template card" resetKey={template}>
                        <TemplateCard
                          template={template}
                          theme={themeFor(template)!}
                          settings={settings}
                          active={template.id === active!.id}
                          favorite={favoriteIds.has(template.id)}
                          popping={poppedId === template.id}
                          tabbable={template.id === tabStopKey}
                          hintId={hintId}
                          previewBox={previewBox}
                          registerRef={registerItem(template.id)}
                          onFocusItem={() => setFocusKey(template.id)}
                          onGridKeyDown={(event) =>
                            handleGridKeyDown(event, template.id, {
                              use: () => applyTemplate(template),
                              favorite: () => favoriteFromGrid(template.id),
                            })
                          }
                          onSelect={(trigger) => selectTemplate(template.id, trigger)}
                          onUse={() => applyTemplate(template)}
                          onToggleFavorite={() => favoriteFromGrid(template.id)}
                          onPopEnd={() => setPoppedId(null)}
                        />
                      </CardBoundary>
                    ))}
              </div>
            ) : (
              <GalleryEmptyResults
                isLabelsMode={isLabelsMode}
                filter={filter}
                query={trimmedQuery}
                hasCustomTemplates={customTemplates.length > 0}
                counts={counts}
                suggestions={suggestions}
                onSelectFilter={selectFilter}
                onSearch={searchAll}
                onClearSearch={() => {
                  setQuery('');
                  searchRef.current?.focus();
                }}
                onOpenStudio={onBackToEditor}
              />
            )}
          </section>

          {hasDetail ? (
            <PanelBoundary
              what="the template details"
              resetKeys={[active!.id, activeTheme?.id, JSON.stringify(activeChoice)]}
              fallback={
                sheetVisible
                  ? dialogFallback('Template details', closeSheet)
                  : regionFallback('template preview')
              }
            >
              <TemplateDetail
                template={active!}
                theme={activeTheme}
                choice={activeChoice}
                size={activeSize}
                settings={settings}
                favorite={favoriteIds.has(active!.id)}
                isLabelsMode={isLabelsMode}
                isSheet={isSheet}
                open={sheetVisible}
                titleId={detailTitleId}
                panelRef={detailRef}
                closeRef={sheetCloseRef}
                startsNewProject={startsNewProject}
                projectName={projectName}
                onKeyDown={handleSheetKeyDown}
                onClose={closeSheet}
                onToggleFavorite={() => toggleFavorite(active!.id)}
                onThemeChange={(themeId) =>
                  setThemeByTemplate((current) => ({ ...current, [active!.id]: themeId }))
                }
                onSizeChange={(choice) =>
                  setSizeByTemplate((current) => ({ ...current, [active!.id]: choice }))
                }
                onUse={() => applyTemplate(active!)}
              />
            </PanelBoundary>
          ) : null}
        </div>
      </section>
    </div>
  );
}
