import { create } from 'zustand';
import { makeId } from '../lib/elementFactory';
import { mirrorLabelData } from '../lib/mirrorLayout';
import { duplicateName } from '../lib/names';
import { refitBackground, refitElements, stockExtras } from '../lib/refit';
import { emptyDoc, makeLabelNode } from './defaults';
import { createCatalogActions } from './catalogActions';
import { createElementActions } from './elementActions';
import {
  COALESCE_MS,
  HISTORY_LIMIT,
  createStoreHelpers,
  hasNode,
  nextLabelPosition,
  restore,
  sameProductContent,
  sameValue,
  sizeLabel,
  snapshot,
  touched,
} from './projectStoreHelpers';
import type { ProjectState } from './projectStoreTypes';

export type { HistorySnapshot, ProjectState } from './projectStoreTypes';
export { docFromState, orderedProducts, stackMoveTarget } from './projectStoreHelpers';

export const useProjectStore = create<ProjectState>()((set, get) => {
  const helpers = createStoreHelpers(set, get);
  const { mutateNode, cloneBeside } = helpers;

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

    ...createElementActions(set, get, helpers),
    ...createCatalogActions(set, get, helpers),
  };
});
