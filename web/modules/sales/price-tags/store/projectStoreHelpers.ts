import type {
  LabelData,
  LabelElement,
  LabelNodeShape,
  LabelSize,
  Mm,
  Product,
  ProjectDoc,
  ProjectSettings,
} from '../lib/types';
import { sameOrder } from '../lib/layerOrder';
import { shiftMinorUnits } from '../lib/pricing';
import { mmToPx } from '../lib/units';
import { makeLabelNode } from './defaults';
import type {
  HistorySnapshot,
  MutateOptions,
  ProjectState,
  StoreGet,
  StoreHelpers,
  StoreSet,
} from './projectStoreTypes';

export const HISTORY_LIMIT = 100;
export const COALESCE_MS = 1200;
export const GRID_GUTTER_MM = 14;

export function stripNode(node: LabelNodeShape): LabelNodeShape {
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

export function snapshot(state: ProjectState): HistorySnapshot {
  return {
    nodes: state.nodes.map(stripNode),
    products: state.products,
    productOrder: state.productOrder,
    sheet: state.sheet,
    settings: state.settings,
    name: state.meta.name,
  };
}

export function restore(state: ProjectState, entry: HistorySnapshot): Partial<ProjectState> {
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

export function touched(state: ProjectState): Pick<ProjectState, 'meta' | 'dirty'> {
  return {
    meta: { ...state.meta, updatedAt: new Date().toISOString() },
    dirty: state.dirty + 1,
  };
}

export function updateNode(
  nodes: LabelNodeShape[],
  nodeId: string,
  mapper: (data: LabelData) => LabelData,
): LabelNodeShape[] {
  return nodes.map((node) => (node.id === nodeId ? { ...node, data: mapper(node.data) } : node));
}

export function hasNode(nodes: LabelNodeShape[], nodeId: string | null): boolean {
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
export function sameValue(a: unknown, b: unknown): boolean {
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

export function sameProductContent(product: Product, seed: Omit<Product, 'id'>): boolean {
  return sameValue({ ...product, id: undefined }, { ...seed, id: undefined });
}

export function sizeLabel(size: LabelSize): string {
  const round = (value: Mm) => String(Math.round(value * 10) / 10);
  return `${round(size.widthMm)}×${round(size.heightMm)}`;
}

/**
 * The first spot at or right of `start`, on its row, where a design of `size`
 * keeps a gutter clear of every existing design's real box.
 */
export function freeSpotFrom(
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
export function nextLabelPosition(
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

export function gridPositions(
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

export function createStoreHelpers(set: StoreSet, get: StoreGet): StoreHelpers {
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
    mutateNode,
    mutateElements,
    toggleElementsFlag,
    restack,
    cloneBeside,
    editDesign,
    patchSettings,
  };
}

export function orderedProducts(state: Pick<ProjectState, 'products' | 'productOrder'>): Product[] {
  return state.productOrder
    .map((id) => state.products[id])
    .filter((product): product is Product => Boolean(product));
}
