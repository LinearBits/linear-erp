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
} from '../lib/types';
import type { BulkPricingPlan, PriceAdjustment } from '../lib/bulkPricing';
import type { BulkStylePatch } from '../lib/bulkStyle';
import type { FindOptions, FindTarget } from '../lib/findReplace';
import type { StyleClip } from '../lib/styleClipboard';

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

export interface MutateOptions {
  commitKey?: string | undefined;
  elementIds?: string[] | undefined;
  extra?: ((state: ProjectState) => Partial<ProjectState>) | undefined;
}

export type StoreSet = (
  partial:
    | ProjectState
    | Partial<ProjectState>
    | ((state: ProjectState) => ProjectState | Partial<ProjectState>),
) => void;

export type StoreGet = () => ProjectState;

export interface StoreHelpers {
  mutateNode(nodeId: string, fn: (data: LabelData) => LabelData, options?: MutateOptions): void;
  mutateElements(
    nodeId: string,
    elementIds: string[],
    fn: (element: LabelElement) => LabelElement,
    commitKey?: string,
  ): void;
  toggleElementsFlag(nodeId: string, elementIds: string[], flag: 'locked' | 'hidden'): void;
  restack(nodeId: string, reorder: (elements: LabelElement[]) => LabelElement[]): void;
  cloneBeside(source: LabelNodeShape, patch: Partial<LabelData>, key?: string): string;
  editDesign(nodeId: string | null, elementIds?: string[]): void;
  patchSettings(patch: Partial<ProjectSettings>, commitKey?: string): void;
}
