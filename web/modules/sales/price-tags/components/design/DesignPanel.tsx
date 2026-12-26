import {
  lazy,
  Suspense,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from 'react';
import {
  AlertCircleIcon,
  BookmarkPlusIcon,
  CheckIcon,
  ChevronRightIcon,
  GripVerticalIcon,
  LayoutTemplateIcon,
  PackageIcon,
  SparklesIcon,
  TagIcon,
} from 'lucide-react';
import type { LabelNodeShape } from '../../lib/types';
import { AD_BLOCK_MIME, AD_BLOCKS, type AdBlockKind } from '../../lib/adBlocks';
import { BADGE_LANGUAGES, type BadgeId, type BadgeLanguage } from '../../lib/badges';
import { useProjectStore } from '../../store/projectStore';
import { Segmented } from '../inspector/controls';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { regionFallback } from '../app/RegionBoundary';
import { BadgesSection } from './BadgesSection';
import { insertAdBlock, insertBadge, subscribeCreateInserts } from './badgeInsert';
import { BrandKitPanel } from './BrandKitPanel';
import {
  adChecklist,
  readBadgeLanguage,
  readPanelTab,
  writeBadgeLanguage,
  writePanelTab,
  type PanelTab,
} from './designPanelModel';
import {
  BlockArt,
  Checklist,
  CreateSection,
  NO_TARGET_HINT,
  OfferDetails,
} from './DesignPanelParts';
import { Note } from './Note';
import { navigateTo } from '../app/appNavigation';
import { ProductPhotoSection } from './ProductPhotoSection';
import { useSaveTemplateForm } from './useSaveTemplateForm';
import './designPanel.css';
import type { JSX } from 'react';

const ProductsPanel = lazy(() =>
  import('../products/ProductsPanel').then((module) => ({ default: module.ProductsPanel })),
);

interface DesignPanelProps {
  /** Opens the CSV import, from dropped files if given; onImported receives the result line. */
  onOpenImport(onImported: (notice: string) => void, files?: readonly File[]): void;
  onMatchPhotos(files: File[], onImported: (notice: string) => void): void;
  onOpenTemplates(): void;
  /** A new value switches to the Create tab and opens the brand kit. */
  brandKitRequest?: number | undefined;
  /** A new request object switches to the Products tab and opens that product. */
  productRequest?: { productId: string; isNew?: boolean | undefined } | null | undefined;
}

/**
 * Selecting a different node ends a stale editing session, mirroring
 * useKeyboardShortcuts.ts, so the panel and the canvas never disagree about
 * which design an action lands on.
 */
export function activeLabelId(
  nodes: readonly LabelNodeShape[],
  editingLabelId: string | null,
): string | null {
  const selected = nodes.filter((node) => node.selected);
  const editingIsLive =
    editingLabelId !== null &&
    (selected.length === 0 || selected.some((node) => node.id === editingLabelId));
  if (editingIsLive) return editingLabelId;
  if (selected.length === 1) return selected[0]!.id;
  if (nodes.length === 1) return nodes[0]!.id;
  return null;
}

function targetNodeId(): string | null {
  const state = useProjectStore.getState();
  return activeLabelId(state.nodes, state.editingLabelId);
}

export function DesignPanel({
  onOpenImport,
  onMatchPhotos,
  onOpenTemplates,
  brandKitRequest,
  productRequest,
}: DesignPanelProps): JSX.Element {
  const baseId = useId();
  const [tab, setTab] = useState<PanelTab>(() => readPanelTab());
  const [productToOpen, setProductToOpen] = useState<DesignPanelProps['productRequest']>(null);
  const [blockError, setBlockError] = useState<string | null>(null);
  const [addedBlock, setAddedBlock] = useState<AdBlockKind | null>(null);
  const [draggingBlock, setDraggingBlock] = useState<AdBlockKind | null>(null);
  const [announcement, setAnnouncement] = useState('');
  const [wording, setWording] = useState<BadgeLanguage>(readBadgeLanguage);
  const fileInput = useRef<HTMLInputElement>(null);
  const tabRefs = useRef<Record<PanelTab, HTMLButtonElement | null>>({
    create: null,
    products: null,
  });
  const nodes = useProjectStore((state) => state.nodes);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const products = useProjectStore((state) => state.products);
  const productCount = useProjectStore((state) => state.productOrder.length);
  const settings = useProjectStore((state) => state.settings);
  const currency = settings.currency;
  const locale = settings.locale;
  const updateProduct = useProjectStore((state) => state.updateProduct);

  const activeNode = useMemo(() => {
    const id = activeLabelId(nodes, editingLabelId);
    return nodes.find((node) => node.id === id) ?? null;
  }, [editingLabelId, nodes]);
  const activeProduct = activeNode?.data.productId
    ? (products[activeNode.data.productId] ?? null)
    : null;
  const checklist = useMemo(
    () => (activeNode ? adChecklist(activeNode.data, activeProduct) : null),
    [activeNode, activeProduct],
  );
  const templateForm = useSaveTemplateForm({ activeNode, products, currency });

  useEffect(() => {
    if (addedBlock === null) return;
    const timer = window.setTimeout(() => setAddedBlock(null), 1400);
    return () => window.clearTimeout(timer);
  }, [addedBlock]);

  useEffect(
    () =>
      subscribeCreateInserts((insert) => {
        setAnnouncement(insert.message);
        if (insert.kind === 'block') setAddedBlock(insert.id);
      }),
    [],
  );

  useEffect(() => {
    if (!brandKitRequest) return;
    setTab('create');
    writePanelTab('create');
  }, [brandKitRequest]);

  useEffect(() => {
    if (!productRequest) return;
    setTab('products');
    writePanelTab('products');
    setProductToOpen(productRequest);
  }, [productRequest]);

  const selectTab = (next: PanelTab, focus = false) => {
    setTab(next);
    writePanelTab(next);
    if (focus) tabRefs.current[next]?.focus();
  };

  const onTabKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    let next: PanelTab | null = null;
    if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
      next = tab === 'create' ? 'products' : 'create';
    }
    if (event.key === 'Home') next = 'create';
    if (event.key === 'End') next = 'products';
    if (next === null) return;
    event.preventDefault();
    event.stopPropagation();
    selectTab(next, true);
  };

  const chooseWording = (next: BadgeLanguage) => {
    setWording(next);
    writeBadgeLanguage(next);
  };

  const addBlock = (kind: AdBlockKind) => {
    const node = insertAdBlock(targetNodeId(), kind, wording);
    if (!node) {
      setBlockError('Select a design first, then add the block.');
      return;
    }
    setBlockError(null);
  };

  const addBadge = (id: BadgeId, language: BadgeLanguage): boolean =>
    insertBadge(targetNodeId(), id, language) !== null;

  return (
    <div className="design-panel">
      <div className="design-panel__tabs">
        <div
          className="design-panel__segmented"
          role="tablist"
          aria-label="Sidebar"
          onKeyDown={onTabKeyDown}
        >
          {(['create', 'products'] as const).map((id) => {
            const selected = tab === id;
            const Icon = id === 'create' ? SparklesIcon : PackageIcon;
            return (
              <button
                key={id}
                ref={(element) => {
                  tabRefs.current[id] = element;
                }}
                type="button"
                role="tab"
                id={`${baseId}-tab-${id}`}
                aria-selected={selected}
                aria-controls={`${baseId}-panel`}
                tabIndex={selected ? 0 : -1}
                className={selected ? 'is-active' : ''}
                onClick={() => selectTab(id)}
              >
                <Icon size={13} aria-hidden="true" />
                {id === 'create' ? 'Create' : 'Products'}
                {id === 'products' ? (
                  <span className="design-panel__tab-count">
                    <span className="lp-sr-only">, </span>
                    {productCount}
                  </span>
                ) : null}
              </button>
            );
          })}
        </div>
      </div>

      <div
        role="tabpanel"
        id={`${baseId}-panel`}
        aria-labelledby={`${baseId}-tab-${tab}`}
        className="design-panel__tabpanel"
      >
        {tab === 'products' ? (
          <PanelBoundary what="the products panel" fallback={regionFallback('products panel')}>
            <Suspense fallback={<span role="status">Loading products…</span>}>
              <ProductsPanel
                onOpenImport={onOpenImport}
                onMatchPhotos={onMatchPhotos}
                openProductId={productToOpen?.productId ?? null}
                openProductIsNew={productToOpen?.isNew}
                onProductOpened={() => setProductToOpen(null)}
              />
            </Suspense>
          </PanelBoundary>
        ) : (
          <>
            <section className="design-panel__hero" aria-labelledby={`${baseId}-hero`}>
              <TagIcon
                className="design-panel__hero-mark"
                size={96}
                strokeWidth={1.25}
                aria-hidden="true"
              />
              <span className="design-panel__eyebrow">
                <SparklesIcon size={12} aria-hidden="true" />
                Retail creative studio
              </span>
              <h2 id={`${baseId}-hero`}>Build the whole design</h2>
              <p>Drop in a product photo, then add ready-made price and promotion blocks.</p>
              {checklist ? (
                <Checklist
                  steps={checklist}
                  onAction={(id) => {
                    if (id === 'photo') fileInput.current?.click();
                    if (id === 'product') selectTab('products');
                    if (id === 'price') addBlock('price-lockup');
                  }}
                />
              ) : (
                <p className="design-panel__hero-hint">Select a design on the canvas to start.</p>
              )}
            </section>

            <ProductPhotoSection
              activeNode={activeNode}
              fileInputRef={fileInput}
              targetNodeId={targetNodeId}
              onAnnouncement={setAnnouncement}
            />

            {activeProduct ? (
              <OfferDetails
                key={activeProduct.id}
                product={activeProduct}
                currency={currency}
                locale={locale}
                onUpdate={(patch) => updateProduct(activeProduct.id, patch)}
              />
            ) : (
              <section className="design-panel__section">
                <div className="design-panel__offer-empty">
                  <span className="design-panel__offer-icon" aria-hidden="true">
                    <PackageIcon size={16} />
                  </span>
                  <div>
                    <strong>Add editable offer details</strong>
                    <span>Bind a product to this design to control its name and prices.</span>
                    <button
                      tabIndex={0}
                      type="button"
                      className="button button--small"
                      onClick={() => selectTab('products')}
                    >
                      Choose a product
                      <ChevronRightIcon size={13} aria-hidden="true" className="pt-flip-rtl" />
                    </button>
                  </div>
                </div>
              </section>
            )}

            <BrandKitPanel target={activeNode} openRequest={brandKitRequest} />

            <section className="design-panel__section" aria-labelledby={`${baseId}-wording`}>
              <div className="design-panel__section-heading">
                <div>
                  <strong id={`${baseId}-wording`}>Wording</strong>
                  <span>For the building blocks and badges below</span>
                </div>
              </div>
              <Segmented
                ariaLabel="Wording"
                value={wording}
                onChange={chooseWording}
                options={BADGE_LANGUAGES}
              />
            </section>

            <CreateSection
              id="blocks"
              title="Building blocks"
              subtitle={
                activeNode ? 'Drag onto a design, or click to add' : 'Select a design first'
              }
            >
              <ul className="design-panel__blocks">
                {AD_BLOCKS.map((block) => {
                  const added = addedBlock === block.id;
                  return (
                    <li key={block.id}>
                      <button
                        tabIndex={!activeNode ? -1 : 0}
                        type="button"
                        className={`design-panel__block${draggingBlock === block.id ? ' is-dragging' : ''}${added ? ' is-added' : ''}`}
                        draggable={Boolean(activeNode)}
                        disabled={!activeNode}
                        title={
                          activeNode
                            ? `Add to ${activeNode.data.name} — or drag to place it`
                            : NO_TARGET_HINT
                        }
                        aria-label={
                          activeNode
                            ? `${block.name}: ${block.description}`
                            : `${block.name} (select a design first)`
                        }
                        onDragStart={(event) => {
                          event.dataTransfer.effectAllowed = 'copy';
                          event.dataTransfer.setData(AD_BLOCK_MIME, block.id);
                          setDraggingBlock(block.id);
                        }}
                        onDragEnd={() => setDraggingBlock(null)}
                        onClick={() => addBlock(block.id)}
                      >
                        <span className="design-panel__block-art">
                          <BlockArt kind={block.id} language={wording} settings={settings} />
                        </span>
                        <span className="design-panel__block-copy">
                          <strong>{block.name}</strong>
                          <small>{block.description}</small>
                        </span>
                        <span className="design-panel__block-end" aria-hidden="true">
                          {added ? (
                            <CheckIcon className="design-panel__block-added" size={15} />
                          ) : (
                            <>
                              <kbd className="design-panel__block-kbd">↵</kbd>
                              <GripVerticalIcon className="design-panel__grip" size={15} />
                            </>
                          )}
                        </span>
                      </button>
                    </li>
                  );
                })}
              </ul>
              {blockError ? (
                <Note tone="error" onDismiss={() => setBlockError(null)}>
                  {blockError}
                </Note>
              ) : null}
            </CreateSection>

            <CreateSection
              id="badges"
              title="Badges"
              subtitle={
                activeNode ? 'Claims and seasonal blocks · drag or click' : 'Select a design first'
              }
            >
              <BadgesSection
                activeNode={activeNode}
                disabledHint={NO_TARGET_HINT}
                language={wording}
                onAdd={addBadge}
              />
            </CreateSection>

            <section className="design-panel__section design-panel__section--templates">
              <button
                tabIndex={0}
                type="button"
                className="design-panel__template-link"
                onClick={onOpenTemplates}
              >
                <span className="design-panel__template-icon">
                  <LayoutTemplateIcon size={18} aria-hidden="true" />
                </span>
                <span className="design-panel__template-copy">
                  <strong>Browse ad templates</strong>
                  <small>Grocery, fashion, sale signs and price tags</small>
                </span>
                <ChevronRightIcon
                  className="design-panel__template-chevron"
                  size={16}
                  aria-hidden="true"
                />
              </button>
            </section>

            <CreateSection
              id="save-template"
              title="Save as template"
              subtitle={
                activeNode
                  ? `Reuse ${activeNode.data.name} on any future design`
                  : 'Select a design first'
              }
            >
              {templateForm.templateFormOpen && activeNode ? (
                <form
                  className="design-panel__template-form"
                  onSubmit={(event) => {
                    event.preventDefault();
                    templateForm.saveAsTemplate();
                  }}
                >
                  <label className="design-panel__field">
                    <span>Template name</span>
                    <input
                      ref={templateForm.templateNameInput}
                      autoFocus
                      value={templateForm.templateNameDraft}
                      maxLength={80}
                      aria-invalid={templateForm.templateNameEmpty}
                      aria-describedby={
                        templateForm.templateNameEmpty ? `${baseId}-tpl-error` : undefined
                      }
                      onChange={(event) => {
                        templateForm.setTemplateNameDraft(event.target.value);
                        templateForm.setTemplateTwin(null);
                      }}
                      onKeyDown={(event) => {
                        if (event.key !== 'Escape') return;
                        event.stopPropagation();
                        templateForm.closeTemplateForm();
                      }}
                    />
                    {templateForm.templateNameEmpty ? (
                      <small id={`${baseId}-tpl-error`} className="design-panel__field-error">
                        <AlertCircleIcon size={11} aria-hidden="true" />
                        Give the template a name.
                      </small>
                    ) : null}
                  </label>
                  {templateForm.templateTwin ? (
                    <Note
                      tone="warning"
                      onDismiss={templateForm.dismissTemplateTwin}
                      action={
                        <>
                          <button
                            tabIndex={0}
                            type="button"
                            className="lp-note__action"
                            onClick={() =>
                              templateForm.saveAsTemplate(templateForm.templateTwin!.id)
                            }
                          >
                            Replace
                          </button>
                          <button
                            tabIndex={0}
                            type="button"
                            className="lp-note__action"
                            onClick={() => templateForm.saveAsTemplate(null)}
                          >
                            Keep both
                          </button>
                        </>
                      }
                    >
                      A template called “{templateForm.templateTwin.name}” already exists.
                    </Note>
                  ) : null}
                  <div className="design-panel__field-row">
                    <button
                      tabIndex={0}
                      type="button"
                      className="button button--small"
                      onClick={templateForm.closeTemplateForm}
                    >
                      Cancel
                    </button>
                    <button
                      tabIndex={templateForm.templateNameEmpty ? -1 : 0}
                      type="submit"
                      className="button button--small button--primary"
                      disabled={templateForm.templateNameEmpty}
                    >
                      Save template
                    </button>
                  </div>
                </form>
              ) : (
                <button
                  tabIndex={!activeNode ? -1 : 0}
                  type="button"
                  className="button button--small design-panel__save-template"
                  disabled={!activeNode}
                  autoFocus={templateForm.focusSaveTemplate}
                  onClick={templateForm.openTemplateForm}
                >
                  <BookmarkPlusIcon size={14} aria-hidden="true" />
                  Save as template
                </button>
              )}
              {templateForm.templateFeedback ? (
                <Note
                  tone={templateForm.templateFeedback.tone}
                  onDismiss={() => templateForm.setTemplateFeedback(null)}
                  action={
                    templateForm.templateFeedback.tone === 'error' ? null : (
                      <button
                        tabIndex={0}
                        type="button"
                        className="lp-note__action"
                        onClick={() => navigateTo('templates', '?filter=custom')}
                      >
                        Open My templates
                        <ChevronRightIcon size={12} aria-hidden="true" className="pt-flip-rtl" />
                      </button>
                    )
                  }
                >
                  {templateForm.templateFeedback.text}
                </Note>
              ) : null}
            </CreateSection>
          </>
        )}
      </div>
      <p className="lp-sr-only" aria-live="polite">
        {announcement}
      </p>
    </div>
  );
}
