import {
  lazy,
  memo,
  Suspense,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type KeyboardEvent,
  type ReactNode,
} from 'react';
import {
  AlertCircle,
  BookmarkPlus,
  Check,
  ChevronDown,
  ChevronRight,
  GripVertical,
  ImagePlus,
  LayoutTemplate,
  Loader2,
  Package,
  Plus,
  Sparkles,
  Tag,
} from 'lucide-react';
import type { ImportedImage } from '../../lib/imageImport';
import type { CurrencyCode, LabelNodeShape, Minor, Product, ProjectSettings } from '../../types';
import { importImageFile } from '../../lib/imageImport';
import { AD_BLOCK_MIME, AD_BLOCKS, adBlockPreviewData, type AdBlockKind } from '../../lib/adBlocks';
import { BADGE_LANGUAGES, type BadgeId, type BadgeLanguage } from '../../lib/badges';
import { createElement } from '../../lib/elementFactory';
import { CURRENCIES, chargedPrice, discountPercent, parsePriceInput } from '../../lib/pricing';
import { useProjectStore } from '../../store/projectStore';
import { findCustomTemplateByName, saveCustomTemplate } from '../../templates/customTemplates';
import { navigateTo } from '../app/appNavigation';
import { Segmented } from '../inspector/controls';
import { OfferDateField } from '../products/OfferDateField';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { regionFallback } from '../app/RegionBoundary';
import { BadgesSection, PreviewArt } from './BadgesSection';
import { insertAdBlock, insertBadge, subscribeCreateInserts } from './badgeInsert';
import { priceDraft } from '../products/productList';
import { BrandKitPanel } from './BrandKitPanel';
import {
  adChecklist,
  dragHasFiles,
  PHOTO_ACCEPT,
  photoFileProblem,
  readBadgeLanguage,
  readCreateSectionOpen,
  writeBadgeLanguage,
  writeCreateSectionOpen,
  type ChecklistStep,
} from './designPanelModel';
import { Note, type NoteTone } from './Note';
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

type PanelTab = 'create' | 'products';

const TAB_STORAGE_KEY = 'lb.erp.price-tags.left-panel-tab:v1';

const NO_TARGET_HINT = 'Select a design on the canvas first — nothing is active to add to.';

function loadTab(): PanelTab {
  try {
    if (typeof window === 'undefined') return 'create';
    return window.localStorage.getItem(TAB_STORAGE_KEY) === 'products' ? 'products' : 'create';
  } catch {
    return 'create';
  }
}

function saveTab(tab: PanelTab): void {
  try {
    window.localStorage.setItem(TAB_STORAGE_KEY, tab);
  } catch {
    // Storage can be blocked; the tab simply is not remembered.
  }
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

function imageFrame(widthMm: number, heightMm: number, imported: ImportedImage) {
  const maxW = widthMm * 0.72;
  const maxH = heightMm * 0.5;
  const ratio = imported.widthPx / imported.heightPx;
  const wMm = Math.min(maxW, maxH * ratio);
  const hMm = Math.min(maxH, maxW / ratio);
  return {
    xMm: (widthMm - wMm) / 2,
    yMm: (heightMm - hMm) / 2,
    wMm,
    hMm,
  };
}

const BLOCK_ART_WIDTH_PX = 44;
const BLOCK_ART_HEIGHT_PX = 32;

/** The block as it inserts, in the panel's wording and brand colours. */
const BlockArt = memo(function BlockArt({
  kind,
  language,
  settings,
}: {
  kind: AdBlockKind;
  language: BadgeLanguage;
  settings: ProjectSettings;
}): JSX.Element {
  const data = useMemo(
    () => adBlockPreviewData(kind, language, settings.brandColors),
    [kind, language, settings.brandColors],
  );
  return (
    <PreviewArt
      data={data}
      settings={settings}
      widthPx={BLOCK_ART_WIDTH_PX}
      heightPx={BLOCK_ART_HEIGHT_PX}
    />
  );
});

/**
 * A Create section that folds away like the brand kit and remembers whether
 * it was left open.
 */
function CreateSection({
  id,
  title,
  subtitle,
  children,
}: {
  id: string;
  title: string;
  subtitle: string;
  children: ReactNode;
}): JSX.Element {
  const [open, setOpen] = useState(() => readCreateSectionOpen(id));
  return (
    <details
      className="design-panel__section design-panel__disclosure"
      open={open}
      onToggle={(event) => {
        const next = event.currentTarget.open;
        setOpen(next);
        writeCreateSectionOpen(id, next);
      }}
    >
      <summary className="design-panel__section-heading design-panel__disclosure-summary">
        <span className="design-panel__disclosure-title">
          <strong>{title}</strong>
          <span>{subtitle}</span>
        </span>
        <ChevronDown className="design-panel__disclosure-chevron" size={15} aria-hidden="true" />
      </summary>
      <div className="design-panel__disclosure-body">{children}</div>
    </details>
  );
}

function QuickPriceField({
  label,
  value,
  currency,
  locale,
  required,
  onCommit,
}: {
  label: string;
  value: Minor | undefined;
  currency: CurrencyCode;
  locale: string;
  required?: boolean | undefined;
  onCommit(value: Minor | undefined): void;
}) {
  const [draft, setDraft] = useState(() => priceDraft(value, currency, locale));
  const [error, setError] = useState<string | null>(null);
  const errorId = useId();

  useEffect(() => {
    setDraft(priceDraft(value, currency, locale));
    setError(null);
  }, [value, currency, locale]);

  const commit = () => {
    const trimmed = draft.trim();
    if (trimmed !== '' && trimmed === priceDraft(value, currency, locale)) {
      return;
    }
    if (trimmed === '' && !required) {
      if (value !== undefined) onCommit(undefined);
      return;
    }
    const parsed = parsePriceInput(trimmed, currency, locale);
    if (parsed === null) {
      setError(
        trimmed === ''
          ? 'A price is required.'
          : `Enter a valid ${CURRENCIES[currency].code} amount.`,
      );
      return;
    }
    onCommit(parsed);
    setDraft(priceDraft(parsed, currency, locale));
    setError(null);
  };

  return (
    <label className="design-panel__field">
      <span>{label}</span>
      <input
        value={draft}
        inputMode="decimal"
        required={required}
        aria-invalid={error !== null}
        aria-describedby={error ? errorId : undefined}
        onChange={(event) => {
          setDraft(event.target.value);
          setError(null);
        }}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === 'Enter') event.currentTarget.blur();
          if (event.key === 'Escape') {
            setDraft(priceDraft(value, currency, locale));
            setError(null);
          }
        }}
      />
      {error ? (
        <small id={errorId} className="design-panel__field-error" role="alert">
          <AlertCircle size={11} aria-hidden="true" />
          {error}
        </small>
      ) : null}
    </label>
  );
}

function OfferDetails({
  product,
  currency,
  locale,
  onUpdate,
}: {
  product: Product;
  currency: CurrencyCode;
  locale: string;
  onUpdate(patch: Partial<Product>): void;
}) {
  const charmEnding = useProjectStore((state) => state.settings.charmEnding);
  const discount =
    product.oldPrice === undefined
      ? null
      : discountPercent(product.oldPrice, chargedPrice(product, { charmEnding, currency }));

  return (
    <section className="design-panel__section design-panel__offer">
      <div className="design-panel__section-heading">
        <div>
          <strong>Offer details</strong>
          <span>Updates every price block in this design</span>
        </div>
        {discount !== null ? (
          <span className="lp-chip lp-chip--red design-panel__discount">
            -{discount}%<span className="lp-sr-only"> off</span>
          </span>
        ) : null}
      </div>
      <label className="design-panel__field">
        <span>Product name</span>
        <input value={product.name} onChange={(event) => onUpdate({ name: event.target.value })} />
      </label>
      <div className="design-panel__field-row">
        <QuickPriceField
          label={`Price (${CURRENCIES[currency].code})`}
          value={product.price}
          currency={currency}
          locale={locale}
          required
          onCommit={(price) => {
            if (price !== undefined) onUpdate({ price });
          }}
        />
        <QuickPriceField
          label="Was price"
          value={product.oldPrice}
          currency={currency}
          locale={locale}
          onCommit={(oldPrice) => onUpdate({ oldPrice })}
        />
      </div>
      <div className="design-panel__field-row offer-dates">
        <OfferDateField
          className="design-panel__field"
          label="Offer starts"
          value={product.validFrom}
          locale={locale}
          onChange={(validFrom) => onUpdate({ validFrom })}
        />
        <OfferDateField
          className="design-panel__field"
          label="Offer ends"
          value={product.validUntil}
          locale={locale}
          onChange={(validUntil) => onUpdate({ validUntil })}
        />
      </div>
      <label className="design-panel__field">
        <span>Brand</span>
        <input
          value={product.brand ?? ''}
          onChange={(event) => onUpdate({ brand: event.target.value || undefined })}
        />
      </label>
    </section>
  );
}

type PhotoState =
  | { kind: 'idle' }
  | { kind: 'working'; fileName: string }
  | { kind: 'done'; target: string }
  | { kind: 'error'; message: string };

type Feedback = { tone: NoteTone; text: string };

function Checklist({
  steps,
  onAction,
}: {
  steps: ChecklistStep[];
  onAction(id: ChecklistStep['id']): void;
}): JSX.Element {
  const actionLabels: Record<ChecklistStep['id'], string> = {
    photo: 'Upload a product photo',
    product: 'Bind a product',
    price: 'Add a price lockup',
  };
  return (
    <ul className="design-panel__checklist" aria-label="Ad checklist">
      {steps.map((step) => (
        <li key={step.id}>
          {step.done ? (
            <span className="design-panel__step is-done">
              <span className="design-panel__step-icon">
                <Check size={10} strokeWidth={3} aria-hidden="true" />
              </span>
              {step.label}
              <span className="lp-sr-only"> — done</span>
            </span>
          ) : (
            <button
              type="button"
              className="design-panel__step"
              title={actionLabels[step.id]}
              aria-label={`${step.label} — to do. ${actionLabels[step.id]}`}
              onClick={() => onAction(step.id)}
            >
              <span className="design-panel__step-icon">
                <Plus size={10} strokeWidth={3} aria-hidden="true" />
              </span>
              {step.label}
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

export function DesignPanel({
  onOpenImport,
  onMatchPhotos,
  onOpenTemplates,
  brandKitRequest,
  productRequest,
}: DesignPanelProps): JSX.Element {
  const baseId = useId();
  const [tab, setTab] = useState<PanelTab>(loadTab);
  const [productToOpen, setProductToOpen] = useState<DesignPanelProps['productRequest']>(null);
  const [photo, setPhoto] = useState<PhotoState>({ kind: 'idle' });
  const [photoDrag, setPhotoDrag] = useState(false);
  const photoDragDepth = useRef(0);
  const [blockError, setBlockError] = useState<string | null>(null);
  const [addedBlock, setAddedBlock] = useState<AdBlockKind | null>(null);
  const [draggingBlock, setDraggingBlock] = useState<AdBlockKind | null>(null);
  const [announcement, setAnnouncement] = useState('');
  const [wording, setWording] = useState<BadgeLanguage>(readBadgeLanguage);
  const [templateNameDraft, setTemplateNameDraft] = useState('');
  const [templateFormOpen, setTemplateFormOpen] = useState(false);
  const [templateFeedback, setTemplateFeedback] = useState<Feedback | null>(null);
  const [templateTwin, setTemplateTwin] = useState<{
    id: string;
    name: string;
  } | null>(null);
  // Set as the form closes, so the button that comes back in its place takes
  // focus as it mounts; cleared once it has.
  const [focusSaveTemplate, setFocusSaveTemplate] = useState(false);
  const templateNameInput = useRef<HTMLInputElement>(null);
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
  const working = photo.kind === 'working';

  useEffect(() => {
    if (photo.kind !== 'done') return;
    const timer = window.setTimeout(() => setPhoto({ kind: 'idle' }), 2400);
    return () => window.clearTimeout(timer);
  }, [photo]);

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
    if (focusSaveTemplate) setFocusSaveTemplate(false);
  }, [focusSaveTemplate]);

  useEffect(() => {
    if (!brandKitRequest) return;
    setTab('create');
    saveTab('create');
  }, [brandKitRequest]);

  useEffect(() => {
    if (!productRequest) return;
    setTab('products');
    saveTab('products');
    setProductToOpen(productRequest);
  }, [productRequest]);

  const selectTab = (next: PanelTab, focus = false) => {
    setTab(next);
    saveTab(next);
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

  const openTemplateForm = () => {
    if (!activeNode) return;
    setTemplateNameDraft(activeNode.data.name);
    setTemplateFeedback(null);
    setTemplateTwin(null);
    setTemplateFormOpen(true);
  };

  /** Closes the form and hands focus back to the button that opened it. */
  const closeTemplateForm = () => {
    setTemplateFormOpen(false);
    setTemplateTwin(null);
    setFocusSaveTemplate(true);
  };

  /** Dismisses the "already exists" note, keeping focus in the form. */
  const dismissTemplateTwin = () => {
    templateNameInput.current?.focus();
    setTemplateTwin(null);
  };

  /**
   * Saves under the drafted name. A name already in My templates asks first;
   * `replaceId` is the answer: the template to replace, or null to keep both.
   */
  const saveAsTemplate = (replaceId?: string | null) => {
    if (!activeNode) return;
    const name = templateNameDraft.trim();
    if (name === '') return;
    if (replaceId === undefined) {
      const twin = findCustomTemplateByName(name);
      if (twin) {
        setTemplateFeedback(null);
        setTemplateTwin({ id: twin.id, name: twin.name });
        return;
      }
    }
    setTemplateTwin(null);
    try {
      const product = activeNode.data.productId ? products[activeNode.data.productId] : undefined;
      const saved = saveCustomTemplate(
        name,
        activeNode.data,
        undefined,
        product ? { product, currency } : null,
        replaceId ?? null,
      );
      const warning = saved.warnings?.[0];
      const done = replaceId
        ? `Replaced “${saved.name}” in My templates.`
        : `Saved “${saved.name}” to My templates.`;
      setTemplateFeedback({
        tone: warning ? 'warning' : 'success',
        text: warning ? `${done} ${warning}` : done,
      });
      closeTemplateForm();
    } catch (saveError) {
      // The form stays open to try again; the note that asked may be gone.
      templateNameInput.current?.focus();
      setTemplateFeedback({
        tone: 'error',
        text: saveError instanceof Error ? saveError.message : 'Could not save that template.',
      });
    }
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

  const addImage = async (file: File | undefined) => {
    if (!file) return;
    const problem = photoFileProblem(file);
    if (problem) {
      setPhoto({ kind: 'error', message: problem });
      return;
    }
    const nodeId = targetNodeId();
    const initial = useProjectStore.getState();
    if (!nodeId || !initial.nodes.some((node) => node.id === nodeId)) {
      setPhoto({
        kind: 'error',
        message: 'Choose a template or select a design before uploading a photo.',
      });
      return;
    }
    setPhoto({ kind: 'working', fileName: file.name });
    try {
      const imported = await importImageFile(file);
      const state = useProjectStore.getState();
      const node = state.nodes.find((candidate) => candidate.id === nodeId);
      if (!node) {
        setPhoto({ kind: 'idle' });
        return;
      }
      const placeholder = node.data.elements.find(
        (element) => element.type === 'image' && element.src === '',
      );
      state.setEditingLabel(node.id);
      if (placeholder?.type === 'image') {
        if (node.data.productId && state.products[node.data.productId]) {
          state.updateProduct(node.data.productId, { imageSrc: imported.src });
        } else {
          state.updateElement(node.id, placeholder.id, { src: imported.src });
        }
        state.setSelectedElements([placeholder.id]);
      } else {
        const element = createElement('image', {
          labelWidthMm: node.data.size.widthMm,
          labelHeightMm: node.data.size.heightMm,
        });
        if (element.type === 'image') {
          element.src = imported.src;
          element.fit = 'cover';
          element.frame = imageFrame(node.data.size.widthMm, node.data.size.heightMm, imported);
        }
        state.addElement(node.id, element);
      }
      setPhoto({ kind: 'done', target: node.data.name });
      setAnnouncement(`Photo added to ${node.data.name}.`);
    } catch (uploadError) {
      setPhoto({
        kind: 'error',
        message:
          uploadError instanceof Error ? uploadError.message : 'Could not import that image.',
      });
    }
  };

  const photoDragEvents = {
    onDragEnter: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      photoDragDepth.current += 1;
      setPhotoDrag(true);
    },
    onDragOver: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = activeNode && !working ? 'copy' : 'none';
    },
    onDragLeave: () => {
      photoDragDepth.current = Math.max(0, photoDragDepth.current - 1);
      if (photoDragDepth.current === 0) setPhotoDrag(false);
    },
    onDrop: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.stopPropagation();
      photoDragDepth.current = 0;
      setPhotoDrag(false);
      if (working) return;
      void addImage(event.dataTransfer.files[0]);
    },
  };

  const photoTitle = photoDrag
    ? activeNode
      ? `Drop to add to ${activeNode.data.name}`
      : 'Select a design first'
    : photo.kind === 'working'
      ? 'Preparing photo…'
      : photo.kind === 'done'
        ? 'Photo added'
        : activeNode
          ? 'Upload product photo'
          : 'Select a design first';
  const photoSubtitle =
    photo.kind === 'working'
      ? `Optimising ${photo.fileName}`
      : photo.kind === 'done'
        ? `Placed on ${photo.target}`
        : 'Drop or browse · PNG, JPG or WebP';

  const templateNameEmpty = templateNameDraft.trim() === '';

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
            const Icon = id === 'create' ? Sparkles : Package;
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
              <Tag
                className="design-panel__hero-mark"
                size={96}
                strokeWidth={1.25}
                aria-hidden="true"
              />
              <span className="design-panel__eyebrow">
                <Sparkles size={12} aria-hidden="true" />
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

            <section className="design-panel__section">
              <div className="design-panel__section-heading">
                <div>
                  <strong>Product photo</strong>
                  <span>
                    {activeNode ? `Adding to ${activeNode.data.name}` : 'Select a design first'}
                  </span>
                </div>
              </div>
              <div
                className={`design-panel__dropzone${photoDrag ? ' is-over' : ''}${photo.kind === 'error' ? ' has-error' : ''}${photo.kind === 'done' ? ' is-done' : ''}`}
                aria-busy={working}
                {...photoDragEvents}
              >
                <button
                  className="design-panel__upload"
                  disabled={working || !activeNode}
                  title={activeNode ? undefined : NO_TARGET_HINT}
                  onClick={() => fileInput.current?.click()}
                  aria-label={
                    activeNode
                      ? `Upload product photo to ${activeNode.data.name}`
                      : 'Upload product photo (select a design first)'
                  }
                >
                  <span className="design-panel__upload-icon">
                    {working ? (
                      <Loader2 className="lp-spin" size={18} />
                    ) : photo.kind === 'done' ? (
                      <Check size={18} />
                    ) : (
                      <ImagePlus size={18} />
                    )}
                  </span>
                  <span className="design-panel__upload-copy">
                    <strong title={photoTitle}>{photoTitle}</strong>
                    <small>{photoSubtitle}</small>
                  </span>
                </button>
                {working ? (
                  <span
                    className="design-panel__progress"
                    role="progressbar"
                    aria-label="Optimising photo"
                  />
                ) : null}
              </div>
              <input
                ref={fileInput}
                type="file"
                accept={PHOTO_ACCEPT}
                hidden
                onChange={(event) => {
                  void addImage(event.target.files?.[0]);
                  event.target.value = '';
                }}
              />
              {photo.kind === 'error' ? (
                <Note
                  tone="error"
                  onDismiss={() => setPhoto({ kind: 'idle' })}
                  action={
                    activeNode ? (
                      <button
                        type="button"
                        className="lp-note__action"
                        onClick={() => fileInput.current?.click()}
                      >
                        Choose another file
                      </button>
                    ) : null
                  }
                >
                  {photo.message}
                </Note>
              ) : null}
            </section>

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
                    <Package size={16} />
                  </span>
                  <div>
                    <strong>Add editable offer details</strong>
                    <span>Bind a product to this design to control its name and prices.</span>
                    <button
                      type="button"
                      className="button button--small"
                      onClick={() => selectTab('products')}
                    >
                      Choose a product
                      <ChevronRight size={13} aria-hidden="true" className="pt-flip-rtl" />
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
                            <Check className="design-panel__block-added" size={15} />
                          ) : (
                            <>
                              <kbd className="design-panel__block-kbd">↵</kbd>
                              <GripVertical className="design-panel__grip" size={15} />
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
                type="button"
                className="design-panel__template-link"
                onClick={onOpenTemplates}
              >
                <span className="design-panel__template-icon">
                  <LayoutTemplate size={18} aria-hidden="true" />
                </span>
                <span className="design-panel__template-copy">
                  <strong>Browse ad templates</strong>
                  <small>Grocery, fashion, sale signs and price tags</small>
                </span>
                <ChevronRight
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
              {templateFormOpen && activeNode ? (
                <form
                  className="design-panel__template-form"
                  onSubmit={(event) => {
                    event.preventDefault();
                    saveAsTemplate();
                  }}
                >
                  <label className="design-panel__field">
                    <span>Template name</span>
                    <input
                      ref={templateNameInput}
                      autoFocus
                      value={templateNameDraft}
                      maxLength={80}
                      aria-invalid={templateNameEmpty}
                      aria-describedby={templateNameEmpty ? `${baseId}-tpl-error` : undefined}
                      onChange={(event) => {
                        setTemplateNameDraft(event.target.value);
                        setTemplateTwin(null);
                      }}
                      onKeyDown={(event) => {
                        if (event.key !== 'Escape') return;
                        // One Escape closes the form, not the phone drawer too.
                        event.stopPropagation();
                        closeTemplateForm();
                      }}
                    />
                    {templateNameEmpty ? (
                      <small id={`${baseId}-tpl-error`} className="design-panel__field-error">
                        <AlertCircle size={11} aria-hidden="true" />
                        Give the template a name.
                      </small>
                    ) : null}
                  </label>
                  {templateTwin ? (
                    <Note
                      tone="warning"
                      onDismiss={dismissTemplateTwin}
                      action={
                        <>
                          <button
                            type="button"
                            className="lp-note__action"
                            onClick={() => saveAsTemplate(templateTwin.id)}
                          >
                            Replace
                          </button>
                          <button
                            type="button"
                            className="lp-note__action"
                            onClick={() => saveAsTemplate(null)}
                          >
                            Keep both
                          </button>
                        </>
                      }
                    >
                      A template called “{templateTwin.name}” already exists.
                    </Note>
                  ) : null}
                  <div className="design-panel__field-row">
                    <button
                      type="button"
                      className="button button--small"
                      onClick={closeTemplateForm}
                    >
                      Cancel
                    </button>
                    <button
                      type="submit"
                      className="button button--small button--primary"
                      disabled={templateNameEmpty}
                    >
                      Save template
                    </button>
                  </div>
                </form>
              ) : (
                <button
                  type="button"
                  className="button button--small design-panel__save-template"
                  disabled={!activeNode}
                  autoFocus={focusSaveTemplate}
                  onClick={openTemplateForm}
                >
                  <BookmarkPlus size={14} aria-hidden="true" />
                  Save as template
                </button>
              )}
              {templateFeedback ? (
                <Note
                  tone={templateFeedback.tone}
                  onDismiss={() => setTemplateFeedback(null)}
                  action={
                    templateFeedback.tone === 'error' ? null : (
                      <button
                        type="button"
                        className="lp-note__action"
                        onClick={() => navigateTo('templates', '?filter=custom')}
                      >
                        Open My templates
                        <ChevronRight size={12} aria-hidden="true" className="pt-flip-rtl" />
                      </button>
                    )
                  }
                >
                  {templateFeedback.text}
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
