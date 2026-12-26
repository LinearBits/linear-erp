import type { LabelElement } from '../lib/types';
import { applyBulkStyle, bulkStyleCommitKey } from '../lib/bulkStyle';
import { duplicateElement } from '../lib/elementFactory';
import { replaceInNodes } from '../lib/findReplace';
import { moveToIndex, stepInStack } from '../lib/layerOrder';
import { clampGroupTranslation } from '../lib/snapping';
import { applyStyleClip } from '../lib/styleClipboard';
import { normalizeShowWhen, sameShowWhen } from '../lib/visibility';
import { hasNode, stackMoveTarget, touched, updateNode } from './projectStoreHelpers';
import type { ProjectState, StoreGet, StoreHelpers, StoreSet } from './projectStoreTypes';

type ElementActionKeys =
  | 'addElement'
  | 'addElements'
  | 'applyFrames'
  | 'updateElement'
  | 'updateElementStyle'
  | 'updateElementsStyle'
  | 'moveElements'
  | 'removeElements'
  | 'duplicateElements'
  | 'reorderElement'
  | 'reorderElements'
  | 'moveElementsToIndex'
  | 'stepElements'
  | 'toggleElementsLocked'
  | 'toggleElementsHidden'
  | 'setElementsShowWhen'
  | 'swapElementColors'
  | 'pasteStyle'
  | 'setEditingLabel'
  | 'setSelectedElements'
  | 'revealDesign'
  | 'selectElementInDesign'
  | 'replaceText';

export function createElementActions(
  set: StoreSet,
  get: StoreGet,
  helpers: StoreHelpers,
): Pick<ProjectState, ElementActionKeys> {
  const { mutateNode, mutateElements, toggleElementsFlag, restack, editDesign } = helpers;

  return {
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
  };
}
