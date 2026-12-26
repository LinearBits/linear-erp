import type { Product } from '../lib/types';
import { planBulkPricing } from '../lib/bulkPricing';
import { makeId } from '../lib/elementFactory';
import {
  MAX_VARIABLES,
  clampVariableValue,
  nextVariableKey,
  renameVariableInNodes,
  variableKeyProblem,
} from '../lib/projectVariables';
import { mergeSheetPatch } from '../lib/sheetMath';
import { mmToPx } from '../lib/units';
import { emptyDoc, makeLabelNode, withSampleProducts } from './defaults';
import { GRID_GUTTER_MM, gridPositions, sameValue, touched } from './projectStoreHelpers';
import type { ProjectState, StoreGet, StoreHelpers, StoreSet } from './projectStoreTypes';

type CatalogActionKeys =
  | 'addProduct'
  | 'upsertProducts'
  | 'updateProduct'
  | 'setProductImages'
  | 'removeProducts'
  | 'adjustProductPrices'
  | 'setSheet'
  | 'setSettings'
  | 'setCurrency'
  | 'addVariable'
  | 'setVariableValue'
  | 'renameVariable'
  | 'removeVariable'
  | 'renameProject'
  | 'generateBatch'
  | 'applyDesignToSiblings'
  | 'loadDoc'
  | 'newProject';

export function createCatalogActions(
  set: StoreSet,
  get: StoreGet,
  helpers: StoreHelpers,
): Pick<ProjectState, CatalogActionKeys> {
  const { patchSettings } = helpers;

  return {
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
}
