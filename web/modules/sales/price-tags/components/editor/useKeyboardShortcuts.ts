import { useEffect } from 'react';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  copyElementsToClipboard,
  hasElementsOnClipboard,
  pasteElementsFromClipboard,
} from '../../lib/elementClipboard';
import { isTypingTarget } from '../../lib/typingTarget';
import { duplicateLabels } from '../../store/duplicateLabels';
import { useProjectStore } from '../../store/projectStore';
import { copySelectionStyle, editingSelection, pasteSelectionStyle } from './selectionCommands';
import { focusElementHit } from '../canvas/canvasFocus';
import { cycleSelection } from '../inspector/layersModel';
import { commandLetter, shortcutLetter } from './editorChrome';

// Delete, arrows and Escape belong to the focused control inside side panels
// and dialogs, so they only drive the canvas selection from elsewhere.
const NON_CANVAS_SCOPE = '.editor__panel, [role="dialog"], [aria-modal="true"]';

function isNonCanvasTarget(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest(NON_CANVAS_SCOPE) !== null;
}

type ShortcutKeyEvent = Pick<
  KeyboardEvent,
  'key' | 'code' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey'
>;

/** Cmd/Ctrl+K opens Quick actions, whatever script the layout types. */
export function isPaletteShortcut(event: ShortcutKeyEvent): boolean {
  return (event.metaKey || event.ctrlKey) && commandLetter(event) === 'k';
}

/** A bare F toggles focus mode; with Shift, Alt or Cmd/Ctrl it does not. */
export function isFocusModeShortcut(event: ShortcutKeyEvent): boolean {
  return (
    !event.metaKey &&
    !event.ctrlKey &&
    !event.altKey &&
    !event.shiftKey &&
    commandLetter(event) === 'f'
  );
}

// Tab only cycles elements from the canvas itself, so the toolbar, the zoom
// controls and the print sheet keep native focus navigation.
const CANVAS_FOCUS_SCOPE = '.label-node, .react-flow__node, .react-flow__renderer';

const LAST_IN_CANVAS_ATTR = 'data-pt-last-in-canvas';

// Clicking a canvas element leaves focus on the body, and so does clicking
// plain text in a panel; where the last press or focus landed tells them apart.
export function noteInteractionTarget(target: EventTarget | null): void {
  if (typeof document === 'undefined') return;
  if (target instanceof Element) {
    document.documentElement.setAttribute(
      LAST_IN_CANVAS_ATTR,
      target.closest(CANVAS_FOCUS_SCOPE) !== null ? '1' : '0',
    );
  } else {
    document.documentElement.removeAttribute(LAST_IN_CANVAS_ATTR);
  }
}

const trackInteraction = (event: Event) => noteInteractionTarget(event.target);

function isCanvasFocusTarget(target: EventTarget | null): boolean {
  if (target instanceof Element && target.tagName !== 'BODY' && target.tagName !== 'HTML')
    return target.closest(CANVAS_FOCUS_SCOPE) !== null;
  if (typeof document !== 'undefined') {
    const last = document.documentElement.getAttribute(LAST_IN_CANVAS_ATTR);
    if (last === '1') return true;
    if (last === '0') return false;
  }
  return typeof document === 'undefined' || document.querySelector('.element-layer') !== null;
}

function isDesignCanvasShown(): boolean {
  return typeof document === 'undefined' || document.querySelector('.canvas-workspace') !== null;
}

/**
 * Moves the element selection one step through the design being edited and
 * focuses its canvas hit box. Returns false when there is nothing to cycle.
 */
export function cycleCanvasSelection(direction: 1 | -1): boolean {
  const store = useProjectStore.getState();
  const label = store.nodes.find((node) => node.id === store.editingLabelId);
  if (!label) return false;
  const next = cycleSelection(label.data.elements, store.selectedElementIds, direction);
  if (next.length === 0) return false;
  store.setSelectedElements(next);
  focusElementHit(next[0]!);
  return true;
}

/** Escape backs out one level: the element selection first, then editing. */
export function stepOutOfEditing(): void {
  const store = useProjectStore.getState();
  if (store.selectedElementIds.length > 0) store.setSelectedElements([]);
  else if (store.editingLabelId !== null) store.setEditingLabel(null);
}

export function handleShortcutKeyDown(event: KeyboardEvent, runtime: AppRuntime): void {
  if (isTypingTarget(event.target)) return;
  const store = useProjectStore.getState();
  const meta = event.metaKey || event.ctrlKey;
  const pressed = commandLetter(event);

  if (meta && pressed === 'z') {
    event.preventDefault();
    if (event.shiftKey) store.redo();
    else store.undo();
    return;
  }
  if (meta && pressed === 'y') {
    event.preventDefault();
    store.redo();
    return;
  }

  let editingId = store.editingLabelId;
  let selectedElements = store.selectedElementIds;
  const selectedNodes = store.nodes.filter((node) => node.selected).map((node) => node.id);

  // Selecting a different node ends the stale editing session so shortcuts
  // act on the visibly selected node, not the previously edited label.
  if (editingId !== null && selectedNodes.length > 0 && !selectedNodes.includes(editingId)) {
    store.setEditingLabel(null);
    editingId = null;
    selectedElements = [];
  }

  const selectedLabelElements = () => {
    if (!editingId || selectedElements.length === 0) return [];
    const ids = new Set(selectedElements);
    return (
      store.nodes
        .find((node) => node.id === editingId)
        ?.data.elements.filter((element) => ids.has(element.id)) ?? []
    );
  };

  if (meta && event.altKey && !event.shiftKey) {
    const letter = shortcutLetter(event);
    if (letter === 'c' || letter === 'v') {
      const target = editingSelection();
      const done = letter === 'c' ? copySelectionStyle(target) : pasteSelectionStyle(target);
      if (done) event.preventDefault();
      return;
    }
  }

  if (meta && pressed === 'c') {
    const elements = selectedLabelElements();
    if (elements.length > 0) {
      event.preventDefault();
      copyElementsToClipboard(elements, runtime);
    }
    return;
  }

  if (meta && pressed === 'x') {
    const elements = selectedLabelElements();
    if (editingId && elements.length > 0) {
      event.preventDefault();
      copyElementsToClipboard(elements, runtime);
      store.removeElements(
        editingId,
        elements.map((element) => element.id),
      );
    }
    return;
  }

  if (meta && pressed === 'v') {
    const targetId = editingId ?? (selectedNodes.length === 1 ? selectedNodes[0] : null);
    if (targetId && hasElementsOnClipboard(runtime)) {
      const pasted = pasteElementsFromClipboard(runtime);
      if (pasted.length > 0) {
        event.preventDefault();
        if (store.editingLabelId !== targetId) store.setEditingLabel(targetId);
        store.addElements(targetId, pasted);
      }
    }
    return;
  }

  if (meta && !event.shiftKey && pressed === 'l' && editingId && selectedElements.length > 0) {
    event.preventDefault();
    store.toggleElementsLocked(editingId, selectedElements);
    return;
  }

  if (meta && event.shiftKey && pressed === 'h' && editingId && selectedElements.length > 0) {
    event.preventDefault();
    store.toggleElementsHidden(editingId, selectedElements);
    return;
  }

  const isBracketLeft = event.key === '[' || event.code === 'BracketLeft';
  const isBracketRight = event.key === ']' || event.code === 'BracketRight';

  if (
    !event.altKey &&
    (isBracketLeft || isBracketRight) &&
    editingId &&
    selectedElements.length > 0
  ) {
    event.preventDefault();
    if (meta || event.shiftKey) {
      const direction = isBracketLeft ? 'back' : 'front';
      store.reorderElements(editingId, selectedElements, direction);
    } else {
      const direction = isBracketLeft ? 'down' : 'up';
      store.stepElements(editingId, selectedElements, direction);
    }
    return;
  }

  if (
    !meta &&
    event.shiftKey &&
    !event.altKey &&
    pressed === 'x' &&
    editingId &&
    selectedElements.length > 0
  ) {
    event.preventDefault();
    store.swapElementColors(editingId, selectedElements);
    return;
  }

  if (meta && pressed === 'd') {
    event.preventDefault();
    if (editingId && selectedElements.length > 0) {
      store.duplicateElements(editingId, selectedElements);
    } else if (selectedNodes.length > 0) {
      duplicateLabels(selectedNodes);
    }
    return;
  }

  if (meta && pressed === 'a' && editingId) {
    event.preventDefault();
    const label = store.nodes.find((node) => node.id === editingId);
    if (label)
      store.setSelectedElements(
        label.data.elements.filter((element) => !element.hidden).map((element) => element.id),
      );
    return;
  }

  // Outside a design ⌘A selects every design rather than the page's text.
  // ⇧⌘A stays with the browser, and the print sheet has no designs to show.
  if (
    meta &&
    !event.shiftKey &&
    pressed === 'a' &&
    store.nodes.length > 0 &&
    isDesignCanvasShown()
  ) {
    event.preventDefault();
    store.applyNodes(
      store.nodes.map((node) => (node.selected ? node : { ...node, selected: true })),
      false,
    );
    return;
  }

  if (isNonCanvasTarget(event.target)) return;

  if (event.key === 'Delete' || event.key === 'Backspace') {
    if (editingId && selectedElements.length > 0) {
      event.preventDefault();
      store.removeElements(editingId, selectedElements);
    } else if (!editingId && selectedNodes.length > 0) {
      event.preventDefault();
      store.deleteNodes(selectedNodes);
    }
    return;
  }

  if (event.key === 'Escape') {
    stepOutOfEditing();
    return;
  }

  if (
    event.key === 'Tab' &&
    !meta &&
    !event.altKey &&
    editingId &&
    isCanvasFocusTarget(event.target)
  ) {
    if (cycleCanvasSelection(event.shiftKey ? -1 : 1)) event.preventDefault();
    return;
  }

  if (
    event.altKey &&
    !meta &&
    (event.key === 'ArrowUp' || event.key === 'ArrowDown') &&
    editingId &&
    selectedElements.length > 0
  ) {
    event.preventDefault();
    store.stepElements(editingId, selectedElements, event.key === 'ArrowUp' ? 'up' : 'down');
    return;
  }

  if (event.key.startsWith('Arrow') && editingId && selectedElements.length > 0) {
    event.preventDefault();
    const step = event.shiftKey ? 5 : 0.5;
    const dx = event.key === 'ArrowLeft' ? -step : event.key === 'ArrowRight' ? step : 0;
    const dy = event.key === 'ArrowUp' ? -step : event.key === 'ArrowDown' ? step : 0;
    // Repeats on one selection share an undo step; a new selection starts one.
    store.moveElements(
      editingId,
      selectedElements,
      dx,
      dy,
      `nudge:${editingId}:${selectedElements.join(',')}`,
    );
  }
}

export function useKeyboardShortcuts(enabled: boolean) {
  const runtime = useAppRuntime();
  useEffect(() => {
    if (!enabled) return;
    const onKeyDown = (event: KeyboardEvent) => handleShortcutKeyDown(event, runtime);
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [enabled, runtime]);

  // Tracked while dialogs and drawers disable the shortcuts, too, so closing
  // one does not forget where the user was.
  useEffect(() => {
    document.addEventListener('pointerdown', trackInteraction, true);
    document.addEventListener('focusin', trackInteraction, true);
    return () => {
      document.removeEventListener('pointerdown', trackInteraction, true);
      document.removeEventListener('focusin', trackInteraction, true);
      noteInteractionTarget(null);
    };
  }, []);
}
