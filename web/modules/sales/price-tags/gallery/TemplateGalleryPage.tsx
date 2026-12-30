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
import { ArrowLeftIcon } from 'lucide-react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { AppHeader } from '../components/app/AppHeader';
import { tooltipProps } from '../components/app/useTooltip';
import { pageFromPathname, previousPage } from '../components/app/appNavigation';
import { useMediaQuery } from '../hooks/useMediaQuery';
import { subscribeKey } from '../lib/storage';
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
  arrangeGallery,
  countGalleryFilters,
  countGridColumns,
  defaultSizeChoice,
  filterGalleryTemplates,
  isNewProjectSearch,
  matchesCustomTemplateName,
  neighborKeyAfterRemoval,
  nextGridIndex,
  templateSizeFromChoice,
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
import { dialogFallback, regionFallback } from '../components/app/RegionBoundary';
import { classNames } from './GalleryCards';
import { GalleryToolbar } from './GalleryToolbar';
import { TemplateGalleryHero, TemplateGalleryResults } from './TemplateGalleryResults';
import { startRequestedProject } from './requestedProject';
import {
  cardPreviewBox,
  scrollResultsToTop,
  useGridCellWidth,
  useStickyToolbar,
} from './galleryLayout';
import { TemplateDetail } from './TemplateDetail';
import {
  handleGallerySheetKeyDown,
  useGalleryEffects,
  readGalleryHistory,
  type GalleryHistory,
} from './useGalleryEffects';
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
  const runtime = useAppRuntime();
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

  const [initialUrl] = useState(readGalleryHistory);
  const [startsNewProject] = useState(
    () => typeof window !== 'undefined' && isNewProjectSearch(window.location.search),
  );
  const [query, setQuery] = useState(initialUrl.query);
  const [filter, setFilter] = useState<GalleryFilter>(initialUrl.filter);
  const [view, setView] = useState(initialUrl.view);
  const [customTemplates, setCustomTemplates] = useState<CustomTemplate[]>(() =>
    listCustomTemplates(),
  );
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [activeId, setActiveId] = useState(initialUrl.templateId ?? catalogTemplates[0]!.id);
  const [focusKey, setFocusKey] = useState<string | null>(null);
  const [preferences, setPreferences] = useState<TemplatePreferences>(() =>
    loadTemplatePreferences(),
  );
  const [themeByTemplate, setThemeByTemplate] = useState<Record<string, string>>({});
  const [sizeByTemplate, setSizeByTemplate] = useState<Record<string, SizeChoice>>({});
  const [poppedId, setPoppedId] = useState<string | null>(null);
  const isSheet = useMediaQuery(SHEET_QUERY);
  // A phone opened on a `?template=` link lands on that template's details.
  const [sheetOpen, setSheetOpen] = useState(
    () =>
      isSheet &&
      initialUrl.open &&
      catalogTemplates.some((item) => item.id === initialUrl.templateId),
  );
  const [cameFromStudio] = useState(() => previousPage(runtime) === 'editor');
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

  const handlePopParams = useCallback(
    (next: GalleryHistory) => {
      setFilter(next.filter);
      setQuery(next.query);
      setView(next.view);
      setActiveId(next.templateId ?? catalogTemplates[0]!.id);
      setFocusKey(null);
      setSheetOpen(
        isSheet && next.open && catalogTemplates.some((item) => item.id === next.templateId),
      );
    },
    [catalogTemplates, isSheet],
  );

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
    () =>
      arrangeGallery(filterGalleryTemplates(catalogTemplates, filter, query, collections), view),
    [catalogTemplates, filter, query, collections, view],
  );

  const counts = useMemo(
    () =>
      countGalleryFilters(arrangeGallery(catalogTemplates, view), query, collections, customNames),
    [catalogTemplates, query, collections, customNames, view],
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

  /** Takes the page for one template; false when it is taken or the user kept the open project. */
  const claimTemplate = async () => {
    if (usedRef.current) return false;
    usedRef.current = true;
    usedRef.current = await startRequestedProject();
    return usedRef.current;
  };

  const applyTemplate = async (template: LabelTemplate) => {
    if (!(await claimTemplate())) return;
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

  const insertCustomTemplate = async (template: CustomTemplate) => {
    if (!(await claimTemplate())) return;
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
    if (next === 'custom') setView({ order: '', shape: '' });
    setFilter(next);
    setDeletingId(null);
    setFocusKey(null);
    const toolbar = toolbarRef.current;
    const root = rootRef.current;
    if (stuck && toolbar && root) scrollResultsToTop(root, toolbar);
  };

  const searchAll = (next: string) => {
    setView({ order: '', shape: '' });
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

  useGalleryEffects({
    view,
    filter,
    query,
    activeId: hasDetail ? activeId : catalogTemplates[0]!.id,
    defaultTemplateId: catalogTemplates[0]!.id,
    sheetVisible,
    sheetCloseRef,
    searchRef,
    onPopParams: handlePopParams,
  });

  const handleSheetKeyDown = (event: ReactKeyboardEvent<HTMLElement>) =>
    handleGallerySheetKeyDown(event, sheetVisible, detailRef.current, closeSheet);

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
  const filtersActive = filter !== 'all' || trimmedQuery !== '' || !!view.shape || !!view.order;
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
              tabIndex={0}
              {...tooltipProps('Back to studio')}
              onClick={onBackToEditor}
            >
              <ArrowLeftIcon size={14} aria-hidden="true" />
              <span>Back to studio</span>
            </button>
          ) : undefined
        }
      />
      {banner}
      <section className="template-gallery__main" aria-label="Template gallery" ref={mainRef}>
        <TemplateGalleryHero isLabelsMode={isLabelsMode} />

        <div className="template-gallery__sentinel" aria-hidden="true" />
        <GalleryToolbar
          view={view}
          onViewChange={setView}
          activeId={hasDetail ? active!.id : null}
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
          <TemplateGalleryResults
            isLabelsMode={isLabelsMode}
            filter={filter}
            query={query}
            trimmedQuery={trimmedQuery}
            showingCustom={showingCustom}
            resultCount={resultCount}
            resultNoun={resultNoun}
            filtersActive={filtersActive}
            hintId={hintId}
            gridId={gridId}
            density={preferences.density}
            tabStopKey={tabStopKey}
            previewBox={previewBox}
            visibleCustom={visibleCustom}
            hasCustomTemplates={customTemplates.length > 0}
            filtered={filtered}
            activeId={active!.id}
            favoriteIds={favoriteIds}
            poppedId={poppedId}
            deletingId={deletingId}
            settings={settings}
            counts={counts}
            suggestions={suggestions}
            themeFor={(template) => themeFor(template)!}
            setGridElement={setGridElement}
            registerItem={registerItem}
            onFocusItem={setFocusKey}
            onGridKeyDown={handleGridKeyDown}
            onInsertCustom={(template) => void insertCustomTemplate(template)}
            onAskDeleteCustom={setDeletingId}
            onCancelDeleteCustom={(id) => {
              setDeletingId(null);
              itemRefs.current.get(id)?.focus();
            }}
            onConfirmDeleteCustom={removeCustomTemplate}
            onSelectTemplate={selectTemplate}
            onApplyTemplate={(template) => void applyTemplate(template)}
            onToggleFavorite={favoriteFromGrid}
            onPopEnd={() => setPoppedId(null)}
            onSelectFilter={selectFilter}
            onSearchAll={searchAll}
            onClearSearch={() => {
              setQuery('');
              searchRef.current?.focus();
            }}
            onOpenStudio={onBackToEditor}
          />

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
                onUse={() => void applyTemplate(active!)}
              />
            </PanelBoundary>
          ) : null}
        </div>
      </section>
    </div>
  );
}
