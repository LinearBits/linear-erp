import { create } from 'zustand';
import type {
  CurrencyCode,
  Frame,
  LabelData,
  LabelElement,
  LabelNodeShape,
  LabelSize,
  Mm,
  Product,
  ProjectDoc,
  ProjectSettings,
  SheetConfig,
  ShowWhen,
  TextStyle,
} from '../types';
import { planBulkPricing, type BulkPricingPlan, type PriceAdjustment } from '../lib/bulkPricing';
import { applyBulkStyle, bulkStyleCommitKey } from '../lib/bulkStyle';
import type { BulkStylePatch } from '../lib/bulkStyle';
import { duplicateElement, makeId } from '../lib/elementFactory';
import { mirrorLabelData } from '../lib/mirrorLayout';
import { replaceInNodes } from '../lib/findReplace';
import type { FindOptions, FindTarget } from '../lib/findReplace';
import { moveToIndex, sameOrder, stepInStack } from '../lib/layerOrder';
import { duplicateName } from '../lib/names';
import { shiftMinorUnits } from '../lib/pricing';
import {
  MAX_VARIABLES,
  clampVariableValue,
  nextVariableKey,
  renameVariableInNodes,
  variableKeyProblem,
} from '../lib/projectVariables';
import { refitBackground, refitElements, stockExtras } from '../lib/refit';
import { mergeSheetPatch } from '../lib/sheetMath';
import { applyStyleClip, type StyleClip } from '../lib/styleClipboard';
import { clampGroupTranslation } from '../lib/snapping';
import { mmToPx } from '../lib/units';
import { normalizeShowWhen, sameShowWhen } from '../lib/visibility';
import { emptyDoc, makeLabelNode, withSampleProducts } from './defaults';

const HISTORY_LIMIT = 100;
const COALESCE_MS = 1200;

export interface HistorySnapshot {
  nodes: LabelNodeShape[];
  products: Record<string, Product>;
  productOrder: string[];
  sheet: SheetConfig;
  settings: ProjectSettings;
  name: string;
}

export interface ProjectState extends ProjectDoc {
  editingLabelId: string | null;
  selectedElementIds: string[];
  past: HistorySnapshot[];
  future: HistorySnapshot[];
  lastCommitKey: string | null;
  lastCommitAt: number;
  dirty: number;
  /** True while the last persistence attempt failed (e.g. storage quota). */
  saveFailed: boolean;
  /** True while another tab's change to this project pauses saving here. */
  savePaused: boolean;

  setSaveFailed(failed: boolean): void;
  setSavePaused(paused: boolean): void;
  commit(key?: string): void;
  undo(): void;
  redo(): void;
  /**
   * Rolls back to the newest undo step and drops it without a redo entry,
   * handing back the redo stack that step cleared: for a gesture that ended up
   * changing nothing.
   */
  discardLastCommit(future?: HistorySnapshot[]): void;

  applyNodes(next: LabelNodeShape[], structural: boolean): void;
  addLabel(data: LabelData, position?: { x: number; y: number }): string;
  /**
   * Adds a design bound to the product as one undo step, reusing a product
   * with identical content instead of adding a duplicate.
   */
  addLabelWithProduct(data: LabelData, product: Omit<Product, 'id'>): string;
  /** Copies sharing a `commitKey` are undone together. */
  duplicateLabel(nodeId: string, commitKey?: string): string | null;
  /** Changes the stock size, rescaling the design unless refit is false. */
  resizeLabel(nodeId: string, size: LabelSize, options?: { refit?: boolean | undefined }): void;
  resizeCopy(nodeId: string, size: LabelSize): string | null;
  /**
   * Flips the design left to right for right-to-left copy as one undo step.
   * Does nothing when the design is missing or already mirror-symmetric.
   */
  mirrorLabel(nodeId: string): void;
  deleteNodes(nodeIds: string[]): void;
  updateLabel(nodeId: string, patch: Partial<LabelData>, commitKey?: string): void;
  bindProduct(nodeId: string, productId: string | null): void;

  addElement(nodeId: string, element: LabelElement): void;
  addElements(nodeId: string, elements: LabelElement[]): void;
  /** Live gesture updates: no history entry — the gesture calls commit() once at start. */
  applyFrames(nodeId: string, entries: Array<{ id: string; frame: Frame }>): void;
  updateElement(
    nodeId: string,
    elementId: string,
    patch: Partial<LabelElement>,
    commitKey?: string,
  ): void;
  updateElementStyle(
    nodeId: string,
    elementId: string,
    patch: Partial<TextStyle>,
    commitKey?: string,
  ): void;
  /**
   * Applies a shared style to every element it fits, skipping locked ones, as
   * one undo step. Continuous fields coalesce by default; no-ops skip history.
   */
  updateElementsStyle(
    nodeId: string,
    elementIds: string[],
    patch: BulkStylePatch,
    commitKey?: string,
  ): void;
  moveElements(nodeId: string, elementIds: string[], dxMm: Mm, dyMm: Mm, commitKey?: string): void;
  /** Deletes the elements it is given, leaving locked ones in place. */
  removeElements(nodeId: string, elementIds: string[]): void;
  /** Copies in document order, offset down-right; Alt-drag passes 0 to clone in place. */
  duplicateElements(nodeId: string, elementIds: string[], offsetMm?: number): string[];
  reorderElement(
    nodeId: string,
    elementId: string,
    direction: 'up' | 'down' | 'front' | 'back',
  ): void;
  reorderElements(nodeId: string, elementIds: string[], direction: 'front' | 'back'): void;
  /**
   * Moves the elements, in their current relative order, to `index` among the
   * elements that stay (0 = back of the stack). One undo step; no-ops skip history.
   */
  moveElementsToIndex(nodeId: string, elementIds: string[], index: number): void;
  /**
   * Steps each element one place past its nearest visible unselected
   * neighbour, as stepInStack does for every Bring forward entry point.
   */
  stepElements(nodeId: string, elementIds: string[], direction: 'up' | 'down'): void;
  toggleElementsLocked(nodeId: string, elementIds: string[]): void;
  toggleElementsHidden(nodeId: string, elementIds: string[]): void;
  /** Sets or, with null, clears the showWhen rule as one undo step, skipping locked elements. */
  setElementsShowWhen(nodeId: string, elementIds: string[], rule: ShowWhen | null): void;
  swapElementColors(nodeId: string, elementIds: string[]): void;
  /** Pastes a copied style onto every listed element as one undo step. */
  pasteStyle(nodeId: string, elementIds: string[], clip: StyleClip): void;

  setEditingLabel(nodeId: string | null): void;
  setSelectedElements(elementIds: string[]): void;
  /**
   * Selects one design alone, opens it for editing and selects the given
   * elements that still exist. Selection only: no history entry, no save.
   */
  revealDesign(nodeId: string, elementIds?: string[]): void;
  /**
   * Selects the design alone, edits it and selects the element. False when
   * the design or element no longer exists.
   */
  selectElementInDesign(nodeId: string, elementId: string): boolean;
  /**
   * Replaces literal text in text content and barcode/QR literals across the
   * target as one undo step. Returns the matches replaced; none adds no history.
   */
  replaceText(options: FindOptions, replacement: string, target?: FindTarget): number;

  addProduct(product: Omit<Product, 'id'>): string;
  upsertProducts(products: Product[]): void;
  updateProduct(productId: string, patch: Partial<Product>): void;
  /** Sets several product photos as one undo step; unknown products are skipped. */
  setProductImages(entries: ReadonlyArray<{ productId: string; imageSrc: string }>): void;
  removeProducts(productIds: string[]): void;
  /**
   * Applies one price adjustment to the listed products as a single undo step
   * (none when nothing changes) and returns what happened to each product.
   */
  adjustProductPrices(
    productIds: readonly string[],
    adjustment: PriceAdjustment,
    options?: { charm?: boolean | undefined },
  ): BulkPricingPlan;

  setSheet(patch: Partial<SheetConfig>): void;
  setSettings(patch: Partial<ProjectSettings>): void;
  /** Switches the currency, re-expressing every price in its minor units. */
  setCurrency(currency: CurrencyCode): void;
  /** Appends a project variable; returns its key, or null when refused. */
  addVariable(key?: string, value?: string): string | null;
  /** Typing into one value coalesces into a single undo step. */
  setVariableValue(key: string, value: string): void;
  /** Renames a variable and every {key} in text as one undo step. */
  renameVariable(key: string, nextKey: string): boolean;
  removeVariable(key: string): void;
  renameProject(name: string): void;

  /**
   * Adds one tag per product made from the base design. `replace` first removes
   * the tags generated from that same design earlier, and nothing else.
   */
  generateBatch(
    baseNodeId: string,
    productIds: string[],
    options?: { replace?: boolean | undefined },
  ): void;
  applyDesignToSiblings(nodeId: string): void;

  loadDoc(doc: ProjectDoc): void;
  newProject(options?: { sample?: boolean | undefined; name?: string | undefined }): void;
}

function stripNode(node: LabelNodeShape): LabelNodeShape {
  return {
    id: node.id,
    type: 'label',
    position: node.position,
    data: node.data,
  };
}

export function docFromState(state: ProjectState): ProjectDoc {
  return {
    meta: state.meta,
    nodes: state.nodes.map(stripNode),
    products: state.products,
    productOrder: state.productOrder,
    sheet: state.sheet,
    settings: state.settings,
  };
}

function snapshot(state: ProjectState): HistorySnapshot {
  return {
    nodes: state.nodes.map(stripNode),
    products: state.products,
    productOrder: state.productOrder,
    sheet: state.sheet,
    settings: state.settings,
    name: state.meta.name,
  };
}

function restore(state: ProjectState, entry: HistorySnapshot): Partial<ProjectState> {
  const editing = entry.nodes.find((node) => node.id === state.editingLabelId);
  const selectedNodeIds = new Set(
    state.nodes.filter((node) => node.selected).map((node) => node.id),
  );
  return {
    nodes: entry.nodes.map((node) =>
      selectedNodeIds.has(node.id) ? { ...node, selected: true } : node,
    ),
    products: entry.products,
    productOrder: entry.productOrder,
    sheet: entry.sheet,
    settings: entry.settings,
    meta: {
      ...state.meta,
      name: entry.name,
      updatedAt: new Date().toISOString(),
    },
    editingLabelId: editing?.id ?? null,
    selectedElementIds: state.selectedElementIds.filter((id) =>
      editing?.data.elements.some((element) => element.id === id),
    ),
    dirty: state.dirty + 1,
  };
}

function touched(state: ProjectState): Pick<ProjectState, 'meta' | 'dirty'> {
  return {
    meta: { ...state.meta, updatedAt: new Date().toISOString() },
    dirty: state.dirty + 1,
  };
}

function updateNode(
  nodes: LabelNodeShape[],
  nodeId: string,
  mapper: (data: LabelData) => LabelData,
): LabelNodeShape[] {
  return nodes.map((node) => (node.id === nodeId ? { ...node, data: mapper(node.data) } : node));
}

function hasNode(nodes: LabelNodeShape[], nodeId: string | null): boolean {
  return nodes.some((node) => node.id === nodeId);
}

/**
 * The index a z-order move lands the element on, or null when the stack would
 * not change. Steps pass hidden neighbours, since trading places with an
 * invisible element changes nothing on the label.
 */
export function stackMoveTarget(
  elements: readonly LabelElement[],
  elementId: string,
  direction: 'up' | 'down' | 'front' | 'back',
): number | null {
  const index = elements.findIndex((element) => element.id === elementId);
  if (index < 0) return null;
  let target: number;
  if (direction === 'front') target = elements.length - 1;
  else if (direction === 'back') target = 0;
  else {
    const step = direction === 'up' ? 1 : -1;
    target = index + step;
    while (elements[target]?.hidden) target += step;
  }
  return target === index || !elements[target] ? null : target;
}

/** Deep equality that treats an undefined key like a missing one. */
function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== 'object' || typeof b !== 'object') return false;
  if (a === null || b === null || Array.isArray(a) !== Array.isArray(b)) {
    return false;
  }
  const left = a as Record<string, unknown>;
  const right = b as Record<string, unknown>;
  const keys = new Set([...Object.keys(left), ...Object.keys(right)]);
  return [...keys].every((key) => sameValue(left[key], right[key]));
}

function sameProductContent(product: Product, seed: Omit<Product, 'id'>): boolean {
  return sameValue({ ...product, id: undefined }, { ...seed, id: undefined });
}

const GRID_GUTTER_MM = 14;

function sizeLabel(size: LabelSize): string {
  const round = (value: Mm) => String(Math.round(value * 10) / 10);
  return `${round(size.widthMm)}×${round(size.heightMm)}`;
}

/**
 * The first spot at or right of `start`, on its row, where a design of `size`
 * keeps a gutter clear of every existing design's real box.
 */
function freeSpotFrom(
  nodes: readonly LabelNodeShape[],
  start: { x: number; y: number },
  size: LabelSize,
): { x: number; y: number } {
  const gutter = mmToPx(GRID_GUTTER_MM);
  // A hair under the gutter, so float noise never counts as a clash.
  const clear = gutter - 1e-6;
  const width = mmToPx(size.widthMm);
  const height = mmToPx(size.heightMm);
  const boxes = nodes.map((node) => ({
    left: node.position.x,
    top: node.position.y,
    right: node.position.x + mmToPx(node.data.size.widthMm),
    bottom: node.position.y + mmToPx(node.data.size.heightMm),
  }));
  let x = start.x;
  // Each design can push the spot past itself only once.
  for (let pass = 0; pass <= boxes.length; pass += 1) {
    const blockers = boxes.filter(
      (box) =>
        x < box.right + clear &&
        box.left < x + width + clear &&
        start.y < box.bottom + clear &&
        box.top < start.y + height + clear,
    );
    if (blockers.length === 0) break;
    x = Math.max(...blockers.map((box) => box.right)) + gutter;
  }
  return { x, y: start.y };
}

/**
 * Where a newly added design lands when the caller gives no position: the
 * first free spot along the top edge of the designs already on the canvas.
 */
function nextLabelPosition(
  nodes: readonly LabelNodeShape[],
  data: LabelData,
): { x: number; y: number } {
  const start =
    nodes.length === 0
      ? { x: 0, y: 0 }
      : {
          x: Math.min(...nodes.map((node) => node.position.x)),
          y: Math.min(...nodes.map((node) => node.position.y)),
        };
  return freeSpotFrom(nodes, start, data.size);
}

function gridPositions(
  count: number,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
  origin = { x: 0, y: 0 },
): Array<{ x: number; y: number }> {
  const columns = Math.max(
    1,
    Math.ceil(Math.sqrt(count * (labelHeightMm / Math.max(labelWidthMm, 1)))),
  );
  const stepX = mmToPx(labelWidthMm + GRID_GUTTER_MM);
  const stepY = mmToPx(labelHeightMm + GRID_GUTTER_MM);
  return Array.from({ length: count }, (_, index) => ({
    x: origin.x + (index % columns) * stepX,
    y: origin.y + Math.floor(index / columns) * stepY,
  }));
}

interface MutateOptions {
  commitKey?: string | undefined;
  elementIds?: string[] | undefined;
  extra?: ((state: ProjectState) => Partial<ProjectState>) | undefined;
}

export const useProjectStore = create<ProjectState>()((set, get) => {
  /**
   * Commits and rewrites a design, unless it or all elementIds are missing or
   * fn returns the data unchanged, even as an equal copy. Commit keys are
   * scoped to the design, since copied designs share element ids.
   */
  const mutateNode = (
    nodeId: string,
    fn: (data: LabelData) => LabelData,
    { commitKey, elementIds, extra }: MutateOptions = {},
  ): void => {
    const node = get().nodes.find((entry) => entry.id === nodeId);
    if (
      !node ||
      (elementIds && !node.data.elements.some((element) => elementIds.includes(element.id)))
    )
      return;
    const data = fn(node.data);
    if (data === node.data || sameValue(data, node.data)) return;
    get().commit(commitKey && `${nodeId}|${commitKey}`);
    const state = get();
    set({
      nodes: updateNode(state.nodes, nodeId, () => data),
      ...extra?.(state),
      ...touched(state),
    });
  };

  const mutateElements = (
    nodeId: string,
    elementIds: string[],
    fn: (element: LabelElement) => LabelElement,
    commitKey?: string,
  ): void =>
    mutateNode(
      nodeId,
      (data) => {
        const elements = data.elements.map((element) =>
          elementIds.includes(element.id) ? fn(element) : element,
        );
        return elements.some((element, index) => element !== data.elements[index])
          ? { ...data, elements }
          : data;
      },
      { commitKey, elementIds },
    );

  const toggleElementsFlag = (
    nodeId: string,
    elementIds: string[],
    flag: 'locked' | 'hidden',
  ): void => {
    const node = get().nodes.find((entry) => entry.id === nodeId);
    const selected = (node?.data.elements ?? []).filter((element) =>
      elementIds.includes(element.id),
    );
    if (selected.length === 0) return;
    const value = !selected.every((element) => element[flag] === true) || undefined;
    mutateElements(
      nodeId,
      elementIds,
      (element) => ({ ...element, [flag]: value }) as LabelElement,
    );
  };

  const restack = (nodeId: string, reorder: (elements: LabelElement[]) => LabelElement[]): void => {
    const node = get().nodes.find((entry) => entry.id === nodeId);
    if (!node || sameOrder(reorder(node.data.elements), node.data.elements)) return;
    mutateNode(nodeId, (data) => ({ ...data, elements: reorder(data.elements) }));
  };

  const cloneBeside = (source: LabelNodeShape, patch: Partial<LabelData>, key?: string): string => {
    get().commit(key);
    const data = { ...source.data, generatedFrom: undefined, ...patch };
    const clone = makeLabelNode(
      data,
      freeSpotFrom(
        get().nodes,
        {
          x: source.position.x + mmToPx(source.data.size.widthMm + GRID_GUTTER_MM),
          y: source.position.y,
        },
        data.size,
      ),
    );
    const state = get();
    set({ nodes: [...state.nodes, clone], ...touched(state) });
    return clone.id;
  };

  /** Shortcuts act on the selected designs, so the one being edited has to be among them. */
  const editDesign = (nodeId: string | null, elementIds: string[] = []): void => {
    if (nodeId === null || get().nodes.some((node) => node.id === nodeId && node.selected))
      set({ editingLabelId: nodeId, selectedElementIds: elementIds });
    else get().revealDesign(nodeId, elementIds);
  };

  /** A currency change re-expresses every price in the same history entry. */
  const patchSettings = (patch: Partial<ProjectSettings>, commitKey?: string): void => {
    get().commit(commitKey);
    const state = get();
    const from = state.settings.currency;
    const { currency = from, ...rest } = patch;
    set({
      settings: { ...state.settings, ...rest, currency },
      products:
        currency === from
          ? state.products
          : Object.fromEntries(
              Object.entries(state.products).map(([id, product]) => [
                id,
                shiftMinorUnits(product, from, currency),
              ]),
            ),
      ...touched(state),
    });
  };

  return {
    ...emptyDoc(),
    editingLabelId: null,
    selectedElementIds: [],
    past: [],
    future: [],
    lastCommitKey: null,
    lastCommitAt: 0,
    dirty: 0,
    saveFailed: false,
    savePaused: false,

    setSaveFailed(failed) {
      if (get().saveFailed === failed) return;
      set({ saveFailed: failed });
    },

    setSavePaused(paused) {
      if (get().savePaused === paused) return;
      set({ savePaused: paused });
    },

    commit(key) {
      const state = get();
      const now = Date.now();
      if (key && state.lastCommitKey === key && now - state.lastCommitAt < COALESCE_MS) {
        set({ lastCommitAt: now });
        return;
      }
      set({
        past: [...state.past.slice(-(HISTORY_LIMIT - 1)), snapshot(state)],
        future: [],
        lastCommitKey: key ?? null,
        lastCommitAt: now,
      });
    },

    undo() {
      const state = get();
      const previous = state.past[state.past.length - 1];
      if (!previous) return;
      set({
        ...restore(state, previous),
        past: state.past.slice(0, -1),
        future: [snapshot(state), ...state.future].slice(0, HISTORY_LIMIT),
        lastCommitKey: null,
      });
    },

    discardLastCommit(future = []) {
      const state = get();
      const previous = state.past[state.past.length - 1];
      if (!previous) return;
      set({
        ...restore(state, previous),
        past: state.past.slice(0, -1),
        future,
        lastCommitKey: null,
      });
    },

    redo() {
      const state = get();
      const next = state.future[0];
      if (!next) return;
      set({
        ...restore(state, next),
        past: [...state.past.slice(-(HISTORY_LIMIT - 1)), snapshot(state)],
        future: state.future.slice(1),
        lastCommitKey: null,
      });
    },

    applyNodes(next, structural) {
      const state = get();
      set(structural ? { nodes: next, ...touched(state) } : { nodes: next });
    },

    addLabel(data, position) {
      get().commit();
      const state = get();
      const node = makeLabelNode(data, position ?? nextLabelPosition(state.nodes, data));
      set({ nodes: [...state.nodes, node], ...touched(state) });
      return node.id;
    },

    addLabelWithProduct(data, product) {
      get().commit();
      const state = get();
      const existingId = state.productOrder.find((id) => {
        const candidate = state.products[id];
        return candidate !== undefined && sameProductContent(candidate, product);
      });
      const productId = existingId ?? makeId('prod');
      const node = makeLabelNode({ ...data, productId }, nextLabelPosition(state.nodes, data));
      set({
        nodes: [...state.nodes, node],
        ...(existingId === undefined
          ? {
              products: {
                ...state.products,
                [productId]: { ...product, id: productId },
              },
              productOrder: [...state.productOrder, productId],
            }
          : {}),
        ...touched(state),
      });
      return node.id;
    },

    duplicateLabel(nodeId, commitKey) {
      const nodes = get().nodes;
      const source = nodes.find((node) => node.id === nodeId);
      if (!source) return null;
      const elements = source.data.elements.map((element) => ({ ...element }));
      const taken = nodes.map((node) => node.data.name);
      return cloneBeside(
        source,
        { elements, name: duplicateName(source.data.name, taken) },
        commitKey,
      );
    },

    resizeLabel(nodeId, size, options) {
      const source = get().nodes.find((node) => node.id === nodeId);
      if (!source) return;
      const from = source.data.size;
      if (
        from.widthMm === size.widthMm &&
        from.heightMm === size.heightMm &&
        from.sizeId === size.sizeId
      )
        return;
      const refit = options?.refit !== false;
      mutateNode(nodeId, (data) => ({
        ...data,
        size,
        ...stockExtras(size.sizeId, data),
        background: refit ? refitBackground(data.background, from, size) : data.background,
        elements: refit ? refitElements(data.elements, from, size) : data.elements,
      }));
    },

    resizeCopy(nodeId, size) {
      const source = get().nodes.find((node) => node.id === nodeId);
      if (!source) return null;
      return cloneBeside(source, {
        size,
        elements: refitElements(source.data.elements, source.data.size, size),
        name: `${source.data.name} ${sizeLabel(size)}`,
      });
    },

    mirrorLabel(nodeId) {
      const source = get().nodes.find((node) => node.id === nodeId);
      if (!source) return;
      const { products, settings } = get();
      const product = source.data.productId ? (products[source.data.productId] ?? null) : null;
      const mirrored = mirrorLabelData(source.data, { product, settings });
      if (sameValue(mirrored, source.data)) return;
      mutateNode(nodeId, () => mirrored);
    },

    deleteNodes(nodeIds) {
      if (!nodeIds.some((nodeId) => hasNode(get().nodes, nodeId))) return;
      get().commit();
      const state = get();
      const remaining = state.nodes.filter((node) => !nodeIds.includes(node.id));
      set({
        nodes: remaining,
        editingLabelId: nodeIds.includes(state.editingLabelId ?? '') ? null : state.editingLabelId,
        selectedElementIds: [],
        ...touched(state),
      });
    },

    updateLabel(nodeId, patch, commitKey) {
      mutateNode(nodeId, (data) => ({ ...data, ...patch }), { commitKey });
    },

    bindProduct(nodeId, productId) {
      mutateNode(nodeId, (data) => ({ ...data, productId }));
    },

    addElement(nodeId, element) {
      get().addElements(nodeId, [element]);
    },

    addElements(nodeId, elements) {
      if (elements.length === 0 || !hasNode(get().nodes, nodeId)) return;
      mutateNode(nodeId, (data) => ({ ...data, elements: [...data.elements, ...elements] }));
      const ids = elements.map((element) => element.id);
      editDesign(nodeId, ids);
    },

    applyFrames(nodeId, entries) {
      if (entries.length === 0 || !hasNode(get().nodes, nodeId)) return;
      const byId = new Map(entries.map((entry) => [entry.id, entry.frame]));
      const state = get();
      set({
        nodes: updateNode(state.nodes, nodeId, (data) => ({
          ...data,
          elements: data.elements.map((element) => {
            const frame = byId.get(element.id);
            return frame ? ({ ...element, frame } as LabelElement) : element;
          }),
        })),
        ...touched(state),
      });
    },

    updateElement(nodeId, elementId, patch, commitKey) {
      mutateElements(
        nodeId,
        [elementId],
        (element) => ({ ...element, ...patch }) as LabelElement,
        commitKey ?? `el:${elementId}`,
      );
    },

    updateElementStyle(nodeId, elementId, patch, commitKey) {
      mutateElements(
        nodeId,
        [elementId],
        (element) =>
          element.type === 'text' || element.type === 'price'
            ? ({
                ...element,
                style: { ...element.style, ...patch },
              } as LabelElement)
            : element,
        commitKey ?? `style:${elementId}`,
      );
    },

    updateElementsStyle(nodeId, elementIds, patch, commitKey) {
      const node = get().nodes.find((entry) => entry.id === nodeId);
      const changes = node?.data.elements.some(
        (element) => elementIds.includes(element.id) && applyBulkStyle(element, patch) !== element,
      );
      if (!changes) return;
      mutateElements(
        nodeId,
        elementIds,
        (element) => applyBulkStyle(element, patch),
        commitKey ?? bulkStyleCommitKey(elementIds, patch),
      );
    },

    moveElements(nodeId, elementIds, dxMm, dyMm, commitKey) {
      const node = get().nodes.find((entry) => entry.id === nodeId);
      if (!node) return;
      const moving = node.data.elements.filter(
        (element) => elementIds.includes(element.id) && !element.locked,
      );
      const delta = clampGroupTranslation(
        moving.map((element) => element.frame),
        dxMm,
        dyMm,
        node.data.size.widthMm,
        node.data.size.heightMm,
      );
      if (moving.length === 0 || (delta.dxMm === 0 && delta.dyMm === 0)) return;
      mutateElements(
        nodeId,
        moving.map((element) => element.id),
        (element) =>
          ({
            ...element,
            frame: {
              ...element.frame,
              xMm: element.frame.xMm + delta.dxMm,
              yMm: element.frame.yMm + delta.dyMm,
            },
          }) as LabelElement,
        commitKey ?? `move:${elementIds.join(',')}`,
      );
    },

    removeElements(nodeId, elementIds) {
      const node = get().nodes.find((entry) => entry.id === nodeId);
      if (!node) return;
      // A lock protects an element from every other write path (moves, nudges,
      // bulk styling, Replace all), so it protects it from deletion too.
      const removing = node.data.elements
        .filter((element) => elementIds.includes(element.id) && !element.locked)
        .map((element) => element.id);
      if (removing.length === 0) return;
      mutateNode(
        nodeId,
        (data) => ({
          ...data,
          elements: data.elements.filter((element) => !removing.includes(element.id)),
        }),
        {
          elementIds: removing,
          extra: (state) => ({
            selectedElementIds: state.selectedElementIds.filter((id) => !removing.includes(id)),
          }),
        },
      );
    },

    duplicateElements(nodeId, elementIds, offsetMm = 3) {
      const created: string[] = [];
      mutateNode(
        nodeId,
        (data) => {
          const copies = data.elements
            .filter((element) => elementIds.includes(element.id))
            .map((element) => {
              const copy = duplicateElement(element, offsetMm);
              created.push(copy.id);
              return copy;
            });
          return { ...data, elements: [...data.elements, ...copies] };
        },
        { elementIds, extra: () => ({ selectedElementIds: created }) },
      );
      return created;
    },

    reorderElement(nodeId, elementId, direction) {
      mutateNode(nodeId, (data) => {
        const target = stackMoveTarget(data.elements, elementId, direction);
        if (target === null) return data;
        const elements = [...data.elements];
        const index = elements.findIndex((element) => element.id === elementId);
        elements.splice(target, 0, ...elements.splice(index, 1));
        return { ...data, elements };
      });
    },

    reorderElements(nodeId, elementIds, direction) {
      const node = get().nodes.find((entry) => entry.id === nodeId);
      const elements = node?.data.elements ?? [];
      const selected = elements.filter((element) => elementIds.includes(element.id));
      const remaining = elements.filter((element) => !elementIds.includes(element.id));
      const reordered =
        direction === 'back' ? [...selected, ...remaining] : [...remaining, ...selected];
      if (selected.length === 0 || reordered.every((element, index) => element === elements[index]))
        return;
      mutateNode(nodeId, (data) => ({ ...data, elements: reordered }));
    },

    moveElementsToIndex(nodeId, elementIds, index) {
      restack(nodeId, (elements) => moveToIndex(elements, elementIds, index));
    },

    stepElements(nodeId, elementIds, direction) {
      restack(nodeId, (elements) => stepInStack(elements, elementIds, direction));
    },

    toggleElementsLocked(nodeId, elementIds) {
      toggleElementsFlag(nodeId, elementIds, 'locked');
    },

    toggleElementsHidden(nodeId, elementIds) {
      toggleElementsFlag(nodeId, elementIds, 'hidden');
    },

    setElementsShowWhen(nodeId, elementIds, rule) {
      const next = rule ? normalizeShowWhen(rule) : null;
      if (rule && !next) return;
      const node = get().nodes.find((entry) => entry.id === nodeId);
      // Locked elements keep their rule, as they keep their style.
      const changed = (node?.data.elements ?? [])
        .filter(
          (element) =>
            elementIds.includes(element.id) &&
            !element.locked &&
            !sameShowWhen(element.showWhen, next),
        )
        .map((element) => element.id);
      if (changed.length === 0) return;
      mutateElements(nodeId, changed, (element) => {
        const updated = { ...element };
        if (next) updated.showWhen = { ...next };
        else delete updated.showWhen;
        return updated;
      });
    },

    swapElementColors(nodeId, elementIds) {
      mutateElements(nodeId, elementIds, (element) => {
        if (element.type === 'shape' && element.stroke) {
          const fill = element.fill;
          const stroke = element.stroke.color;
          return {
            ...element,
            fill: stroke,
            stroke: { ...element.stroke, color: fill },
          };
        }
        if (element.type === 'text' && element.style.stroke) {
          const fill = element.style.color;
          const stroke = element.style.stroke.color;
          return {
            ...element,
            style: {
              ...element.style,
              color: stroke,
              stroke: { ...element.style.stroke, color: fill },
            },
          };
        }
        return element;
      });
    },

    pasteStyle(nodeId, elementIds, clip) {
      mutateElements(nodeId, elementIds, (element) => applyStyleClip(clip, element));
    },

    setEditingLabel(nodeId) {
      if (get().editingLabelId !== nodeId) editDesign(nodeId);
    },

    setSelectedElements(elementIds) {
      set({ selectedElementIds: elementIds });
    },

    revealDesign(nodeId, elementIds = []) {
      const state = get();
      const target = state.nodes.find((node) => node.id === nodeId);
      if (!target) return;
      const existing = new Set(target.data.elements.map((element) => element.id));
      set({
        nodes: state.nodes.map((node) =>
          Boolean(node.selected) === (node.id === nodeId)
            ? node
            : { ...node, selected: node.id === nodeId },
        ),
        editingLabelId: nodeId,
        selectedElementIds: elementIds.filter((id) => existing.has(id)),
      });
    },

    selectElementInDesign(nodeId, elementId) {
      const node = get().nodes.find((entry) => entry.id === nodeId);
      if (!node?.data.elements.some((element) => element.id === elementId)) return false;
      get().revealDesign(nodeId, [elementId]);
      return true;
    },

    replaceText(options, replacement, target) {
      const result = replaceInNodes(get().nodes, options, replacement, target);
      if (result.replaced === 0) return 0;
      get().commit();
      set({ nodes: result.nodes, ...touched(get()) });
      return result.replaced;
    },

    addProduct(product) {
      get().commit();
      const state = get();
      const id = makeId('prod');
      set({
        products: { ...state.products, [id]: { ...product, id } },
        productOrder: [...state.productOrder, id],
        ...touched(state),
      });
      return id;
    },

    upsertProducts(products) {
      if (products.length === 0) return;
      get().commit();
      const state = get();
      const merged = { ...state.products };
      const order = [...state.productOrder];
      for (const product of products) {
        if (!merged[product.id]) order.push(product.id);
        merged[product.id] = product;
      }
      set({ products: merged, productOrder: order, ...touched(state) });
    },

    updateProduct(productId, patch) {
      const existing = get().products[productId];
      if (!existing) return;
      get().commit(`prod:${productId}`);
      const state = get();
      set({
        products: {
          ...state.products,
          [productId]: { ...existing, ...patch },
        },
        ...touched(state),
      });
    },

    setProductImages(entries) {
      const known = entries.filter((entry) => get().products[entry.productId] !== undefined);
      if (known.length === 0) return;
      get().commit();
      const state = get();
      const products = { ...state.products };
      for (const { productId, imageSrc } of known) {
        products[productId] = { ...products[productId]!, imageSrc };
      }
      set({ products, ...touched(state) });
    },

    removeProducts(productIds) {
      if (productIds.length === 0) return;
      get().commit();
      const state = get();
      const products = { ...state.products };
      for (const id of productIds) delete products[id];
      set({
        products,
        productOrder: state.productOrder.filter((id) => !productIds.includes(id)),
        nodes: state.nodes.map((node) =>
          productIds.includes(node.data.productId ?? '')
            ? { ...node, data: { ...node.data, productId: null } }
            : node,
        ),
        ...touched(state),
      });
    },

    adjustProductPrices(productIds, adjustment, options = {}) {
      const before = get();
      const targets = [...new Set(productIds)]
        .map((id) => before.products[id])
        .filter((product): product is Product => product !== undefined);
      const plan = planBulkPricing(targets, adjustment, {
        settings: before.settings,
        charm: options.charm,
      });
      if (plan.updates.length === 0) return plan;
      get().commit();
      const state = get();
      const products = { ...state.products };
      for (const product of plan.updates) products[product.id] = product;
      set({ products, ...touched(state) });
      return plan;
    },

    setSheet(patch) {
      const sheet = mergeSheetPatch(get().sheet, patch);
      if (sameValue(sheet, get().sheet)) return;
      get().commit('sheet');
      set({ sheet, ...touched(get()) });
    },

    setSettings(patch) {
      patchSettings(patch, 'settings');
    },

    setCurrency(currency) {
      if (get().settings.currency !== currency) patchSettings({ currency });
    },

    addVariable(key, value = '') {
      const variables = get().settings.variables ?? [];
      if (variables.length >= MAX_VARIABLES) return null;
      const nextKey = key ?? nextVariableKey(variables);
      if (variableKeyProblem(nextKey, variables) !== null) return null;
      patchSettings({
        variables: [...variables, { key: nextKey, value: clampVariableValue(value) }],
      });
      return nextKey;
    },

    setVariableValue(key, value) {
      const variables = get().settings.variables ?? [];
      const next = clampVariableValue(value);
      const current = variables.find((variable) => variable.key === key);
      if (!current || current.value === next) return;
      patchSettings(
        {
          variables: variables.map((variable) =>
            variable === current ? { key, value: next } : variable,
          ),
        },
        `variable:${key}`,
      );
    },

    renameVariable(key, nextKey) {
      const variables = get().settings.variables ?? [];
      if (!variables.some((variable) => variable.key === key)) return false;
      if (key === nextKey) return true;
      if (variableKeyProblem(nextKey, variables, key) !== null) return false;
      get().commit();
      const state = get();
      set({
        settings: {
          ...state.settings,
          variables: variables.map((variable) =>
            variable.key === key ? { ...variable, key: nextKey } : variable,
          ),
        },
        nodes: renameVariableInNodes(state.nodes, key, nextKey),
        ...touched(state),
      });
      return true;
    },

    removeVariable(key) {
      const variables = get().settings.variables ?? [];
      if (!variables.some((variable) => variable.key === key)) return;
      const rest = variables.filter((variable) => variable.key !== key);
      patchSettings({ variables: rest.length > 0 ? rest : undefined });
    },

    renameProject(name) {
      if (name === get().meta.name) return;
      get().commit('rename');
      const state = get();
      set({
        meta: { ...state.meta, name, updatedAt: new Date().toISOString() },
        dirty: state.dirty + 1,
      });
    },

    generateBatch(baseNodeId, productIds, options) {
      const base = get().nodes.find((node) => node.id === baseNodeId);
      if (!base || productIds.length === 0) return;
      get().commit();
      const state = get();
      const template = base.data;
      const kept = options?.replace
        ? state.nodes.filter((node) => node.data.generatedFrom !== baseNodeId)
        : state.nodes;
      const startY =
        kept.length === 0
          ? 0
          : Math.max(...kept.map((node) => node.position.y + mmToPx(node.data.size.heightMm))) +
            mmToPx(GRID_GUTTER_MM);
      const positions = gridPositions(
        productIds.length,
        template.size.widthMm,
        template.size.heightMm,
        { x: 0, y: startY },
      );
      const generated = productIds.map((productId, index) =>
        makeLabelNode(
          {
            ...template,
            name: state.products[productId]?.name ?? template.name,
            productId,
            generatedFrom: baseNodeId,
            elements: template.elements.map((element) => ({ ...element })),
          },
          positions[index]!,
        ),
      );
      // Replacing can remove the tag being edited; leave it as deleteNodes does.
      const editedRemoved =
        state.editingLabelId !== null && !kept.some((node) => node.id === state.editingLabelId);
      set({
        nodes: [...kept, ...generated],
        ...(editedRemoved ? { editingLabelId: null, selectedElementIds: [] } : {}),
        ...touched(state),
      });
    },

    applyDesignToSiblings(nodeId) {
      const state = get();
      const source = state.nodes.find((node) => node.id === nodeId);
      if (!source || !source.data.templateId) return;
      get().commit();
      set({
        nodes: get().nodes.map((node) => {
          if (node.id === nodeId || node.data.templateId !== source.data.templateId) return node;
          return {
            ...node,
            data: {
              ...node.data,
              size: source.data.size,
              background: source.data.background,
              punchHole: source.data.punchHole,
              foldLine: source.data.foldLine,
              elements: source.data.elements.map((element) => ({
                ...element,
              })),
            },
          };
        }),
        ...touched(get()),
      });
    },

    loadDoc(doc) {
      set({
        ...doc,
        editingLabelId: null,
        selectedElementIds: [],
        past: [],
        future: [],
        lastCommitKey: null,
        lastCommitAt: 0,
        dirty: 0,
      });
    },

    newProject(options) {
      const doc = emptyDoc(options?.name);
      get().loadDoc(options?.sample === false ? doc : withSampleProducts(doc));
    },
  };
});

export function orderedProducts(state: Pick<ProjectState, 'products' | 'productOrder'>): Product[] {
  return state.productOrder
    .map((id) => state.products[id])
    .filter((product): product is Product => Boolean(product));
}
