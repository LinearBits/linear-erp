import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useSyncExternalStore,
} from 'react';
import {
  Background,
  BackgroundVariant,
  ControlButton,
  Controls,
  MiniMap,
  Panel,
  ReactFlow,
  ReactFlowProvider,
  type Node,
  type NodeChange,
  type NodeMouseHandler,
  type NodeTypes,
  type OnNodeDrag,
  type XYPosition,
  applyNodeChanges,
  getViewportForBounds,
  useReactFlow,
  useStore,
  useStoreApi,
} from '@xyflow/react';
import {
  ClipboardPaste,
  CopyPlus,
  FlipHorizontal2,
  Grid3X3,
  LayoutTemplate,
  LocateFixed,
  Magnet,
  MapIcon,
  Maximize,
  Maximize2,
  Minimize2,
  Minus,
  PenLine,
  Plus,
  RotateCcw,
  SquareDashedMousePointer,
  SquarePlus,
  Trash2,
} from 'lucide-react';
import '@xyflow/react/dist/style.css';
import type { LabelData, LabelNodeShape } from '../../types';
import { hasElementsOnClipboard, pasteElementsFromClipboard } from '../../lib/elementClipboard';
import { isTypingTarget } from '../../lib/typingTarget';
import { mmToPx } from '../../lib/units';
import { useProjectStore } from '../../store/projectStore';
import { navigateTo } from '../app/appNavigation';
import { tooltipProps } from '../app/useTooltip';
import {
  BLANK_DESIGN_PRESETS,
  MINIMAP_HIDDEN_QUERY,
  ZOOM_SELECTION_LABEL,
  blankDesign,
  blankPresetSize,
  fitPadding,
  formatMm,
  formatZoomPercent,
  zoomBand,
  zoomSelectionIds,
} from './canvasChrome';
import { ContextMenuHost, openContextMenu } from './ContextMenu';
import { copyImageMenuItems } from '../export/copyDesignImage';
import {
  focusElementHit,
  requestCanvasCommand,
  requestCanvasFocus,
  subscribeCanvasCommand,
  subscribeCanvasFocus,
  type CanvasCommand,
  type CanvasFocusRequest,
} from './canvasFocus';
import {
  GRID_STYLE_LABELS,
  nextGridStyle,
  updateCanvasPreferences,
  useCanvasPreferences,
} from './canvasPreferences';
import {
  detectShortcutPlatform,
  formatShortcut,
  MIRROR_DESCRIPTION,
  MIRROR_LABEL,
} from '../editor/editorChrome';
import { LabelNode } from './LabelNode';
import './canvas.css';

const PLATFORM = detectShortcutPlatform();
const nodeTypes: NodeTypes = { label: LabelNode as NodeTypes[string] };
const SNAP_GRID: [number, number] = [16, 16];
const MINIMAP_STYLE = { width: 176, height: 120 };

/**
 * Publishes the viewport zoom as a CSS variable (and a density band) on the
 * flow root without re-rendering React, so node-space chrome can divide by it
 * and stay one screen pixel wide at any zoom.
 */
function useZoomCssVariable() {
  const storeApi = useStoreApi();
  useEffect(() => {
    let lastZoom = Number.NaN;
    let lastNode: HTMLElement | null = null;
    const apply = () => {
      const { transform, domNode } = storeApi.getState();
      const zoom = transform[2];
      if (!domNode || (zoom === lastZoom && domNode === lastNode)) return;
      lastZoom = zoom;
      lastNode = domNode;
      domNode.style.setProperty('--pt-canvas-zoom', String(zoom));
      domNode.dataset.zoomBand = zoomBand(zoom);
    };
    apply();
    return storeApi.subscribe(apply);
  }, [storeApi]);
}

function subscribeMinimapHidden(onChange: () => void): () => void {
  if (typeof window.matchMedia !== 'function') return () => undefined;
  const query = window.matchMedia(MINIMAP_HIDDEN_QUERY);
  query.addEventListener('change', onChange);
  return () => query.removeEventListener('change', onChange);
}

function minimapHiddenNow(): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia(MINIMAP_HIDDEN_QUERY).matches;
}

/** Whether the viewport is narrow enough for canvas.css to hide the minimap. */
function useMinimapHidden(): boolean {
  return useSyncExternalStore(subscribeMinimapHidden, minimapHiddenNow, () => false);
}

const FOCUS_WAIT_FRAMES = 90;
type Padding = Parameters<typeof getViewportForBounds>[5];

/**
 * Brings a requested design into view at a readable zoom and focuses the
 * element's hit box. Bounds come from the design size, so a design that
 * onlyRenderVisibleElements never measured still frames correctly; a freshly
 * mounted canvas first finishes sizing and its own initial fit.
 */
function useCanvasFocusRequests(padding: Padding) {
  const storeApi = useStoreApi();
  const { setViewport } = useReactFlow();
  useEffect(() => {
    let frame = 0;
    let waiting: CanvasFocusRequest | null = null;
    const unsubscribe = subscribeCanvasFocus((request) => {
      const { nodeId, elementId } = request;
      window.cancelAnimationFrame(frame);
      waiting = request;
      let waited = 0;
      const attempt = () => {
        const { width, height, minZoom, panZoom, fitViewQueued } = storeApi.getState();
        const ready = width > 0 && height > 0 && panZoom && !fitViewQueued;
        if (!ready && waited < FOCUS_WAIT_FRAMES) {
          waited += 1;
          frame = window.requestAnimationFrame(attempt);
          return;
        }
        waiting = null;
        const node = useProjectStore.getState().nodes.find((entry) => entry.id === nodeId);
        if (!node || width === 0 || height === 0) return;
        const viewport = getViewportForBounds(
          {
            x: node.position.x,
            y: node.position.y,
            width: mmToPx(node.data.size.widthMm),
            height: mmToPx(node.data.size.heightMm),
          },
          width,
          height,
          minZoom,
          2,
          padding,
        );
        void setViewport(viewport, { duration: 300 }).then(() => {
          if (elementId) frame = window.requestAnimationFrame(() => focusElementHit(elementId));
        });
      };
      frame = window.requestAnimationFrame(attempt);
    });
    return () => {
      window.cancelAnimationFrame(frame);
      unsubscribe();
      // Like a waiting command, a waiting request survives a remount.
      if (waiting) requestCanvasFocus(waiting);
    };
  }, [padding, setViewport, storeApi]);
}

/**
 * Runs the view commands Quick actions sends. A canvas that is still mounting
 * first finishes sizing and its own initial fit, which would undo the command.
 */
function useCanvasCommands(run: (command: CanvasCommand) => void) {
  const storeApi = useStoreApi();
  useEffect(() => {
    let frame = 0;
    let waiting: CanvasCommand | null = null;
    const unsubscribe = subscribeCanvasCommand((command) => {
      window.cancelAnimationFrame(frame);
      waiting = command;
      let waited = 0;
      const attempt = () => {
        const { width, height, panZoom, fitViewQueued } = storeApi.getState();
        const ready = width > 0 && height > 0 && panZoom && !fitViewQueued;
        if (!ready && waited < FOCUS_WAIT_FRAMES) {
          waited += 1;
          frame = window.requestAnimationFrame(attempt);
          return;
        }
        waiting = null;
        run(command);
      };
      attempt();
    });
    return () => {
      window.cancelAnimationFrame(frame);
      unsubscribe();
      // A command still waiting goes back in line for the next subscriber,
      // such as the remount strict mode performs.
      if (waiting) requestCanvasCommand(waiting);
    };
  }, [run, storeApi]);
}

/**
 * Focus mode shows or hides the side panels, which resizes the pane; shifting
 * the viewport by half the width change keeps the view centred where it was.
 */
function useFocusModeRecenter(focusMode: boolean) {
  const storeApi = useStoreApi();
  const { setViewport } = useReactFlow();
  const previous = useRef(focusMode);
  const settling = useRef<{ widthBefore: number; frame: number } | null>(null);

  useLayoutEffect(() => {
    if (previous.current === focusMode) return;
    previous.current = focusMode;
    // React Flow's resize observer has not seen this commit yet, so its width
    // is the pre-toggle one; a toggle back before the shift lands keeps the
    // width the pending shift started from.
    const pending = settling.current;
    if (pending) window.cancelAnimationFrame(pending.frame);
    const settle = {
      widthBefore: pending?.widthBefore ?? storeApi.getState().width,
      frame: 0,
    };
    settling.current = settle;
    settle.frame = window.requestAnimationFrame(() => {
      settle.frame = window.requestAnimationFrame(() => {
        settling.current = null;
        const { domNode, transform } = storeApi.getState();
        const [x, y, zoom] = transform;
        const delta = (domNode?.offsetWidth ?? settle.widthBefore) - settle.widthBefore;
        if (settle.widthBefore > 0 && delta !== 0) void setViewport({ x: x + delta / 2, y, zoom });
      });
    });
  }, [focusMode, setViewport, storeApi]);

  useEffect(
    () => () => {
      if (settling.current) window.cancelAnimationFrame(settling.current.frame);
    },
    [],
  );
}

function ZoomControls({ empty, onFitAll }: { empty: boolean; onFitAll(): void }) {
  const { zoomIn, zoomOut, zoomTo } = useReactFlow();
  const zoom = useStore((state) => state.transform[2]);
  const minZoom = useStore((state) => state.minZoom);
  const maxZoom = useStore((state) => state.maxZoom);
  const percent = formatZoomPercent(zoom);

  return (
    <Controls
      className="canvas-zoom"
      orientation="horizontal"
      showZoom={false}
      showFitView={false}
      showInteractive={false}
      aria-label="Canvas zoom"
    >
      <ControlButton
        onClick={() => void zoomOut({ duration: 160 })}
        disabled={zoom <= minZoom + 1e-6}
        {...tooltipProps('Zoom out', 'minus')}
        aria-label="Zoom out"
      >
        <Minus size={15} strokeWidth={1.75} />
      </ControlButton>
      <ControlButton
        className="canvas-zoom__level"
        onClick={() => void zoomTo(1, { duration: 250 })}
        {...tooltipProps('Zoom to 100%', 'shift+0')}
        aria-label={`Zoom level ${percent}. Reset to 100%`}
      >
        {percent}
      </ControlButton>
      <ControlButton
        onClick={() => void zoomIn({ duration: 160 })}
        disabled={zoom >= maxZoom - 1e-6}
        {...tooltipProps('Zoom in', 'plus')}
        aria-label="Zoom in"
      >
        <Plus size={15} strokeWidth={1.75} />
      </ControlButton>
      <span className="canvas-zoom__divider" aria-hidden="true" />
      <ControlButton
        onClick={onFitAll}
        disabled={empty}
        {...(empty
          ? tooltipProps('No designs on the canvas yet')
          : tooltipProps('Fit all designs', 'shift+1'))}
        aria-label="Fit all designs"
      >
        <Maximize size={15} strokeWidth={1.75} />
      </ControlButton>
    </Controls>
  );
}

function EmptyCanvasArt() {
  return (
    <svg
      className="canvas-empty__art"
      width="152"
      height="96"
      viewBox="0 0 152 96"
      aria-hidden="true"
    >
      <g transform="rotate(-9 40 52)">
        <rect className="canvas-empty__sheet" x="10" y="26" width="58" height="46" rx="4" />
        <rect className="canvas-empty__ink-soft" x="18" y="36" width="30" height="4" rx="2" />
        <rect className="canvas-empty__ink-soft" x="18" y="46" width="20" height="10" rx="2" />
      </g>
      <g transform="rotate(8 116 46)">
        <rect className="canvas-empty__sheet" x="92" y="14" width="44" height="64" rx="4" />
        <circle className="canvas-empty__hole" cx="114" cy="24" r="3" />
        <rect className="canvas-empty__ink-soft" x="100" y="36" width="28" height="4" rx="2" />
        <rect className="canvas-empty__accent-soft" x="100" y="48" width="22" height="12" rx="2" />
      </g>
      <rect
        className="canvas-empty__sheet canvas-empty__sheet--front"
        x="42"
        y="12"
        width="68"
        height="72"
        rx="5"
      />
      <path className="canvas-empty__accent" d="M42 17a5 5 0 0 1 5-5h58a5 5 0 0 1 5 5v11H42z" />
      <rect className="canvas-empty__ink-soft" x="50" y="38" width="40" height="4" rx="2" />
      <rect className="canvas-empty__ink" x="50" y="50" width="30" height="14" rx="2" />
      <rect className="canvas-empty__ink-soft" x="84" y="54" width="16" height="6" rx="2" />
      <rect className="canvas-empty__ink-soft" x="50" y="72" width="52" height="3" rx="1.5" />
    </svg>
  );
}

function EmptyCanvas({
  onPickTemplate,
  onStartBlank,
}: {
  onPickTemplate(): void;
  onStartBlank(sizeId: string): void;
}) {
  return (
    <div className="canvas-empty">
      <section
        className="canvas-empty__card nodrag nopan nowheel"
        aria-labelledby="canvas-empty-title"
      >
        <EmptyCanvasArt />
        <h2 id="canvas-empty-title" className="canvas-empty__title">
          Start your first design
        </h2>
        <p className="canvas-empty__body">
          Pick a ready-made price tag, shelf label or poster, then bind it to your products. Or
          begin blank and build it element by element.
        </p>
        <button
          type="button"
          className="button button--primary canvas-empty__primary"
          onClick={onPickTemplate}
        >
          <LayoutTemplate size={16} strokeWidth={1.75} aria-hidden="true" />
          Pick a template
        </button>
        <div className="canvas-empty__divider" role="presentation">
          <span>or start blank</span>
        </div>
        <div className="canvas-empty__presets" role="group" aria-label="Start blank">
          {BLANK_DESIGN_PRESETS.map((preset) => {
            const size = blankPresetSize(preset.sizeId);
            const landscape = size.widthMm >= size.heightMm;
            const glyph = landscape
              ? { width: 30, height: (30 * size.heightMm) / size.widthMm }
              : { width: (30 * size.widthMm) / size.heightMm, height: 30 };
            return (
              <button
                key={preset.sizeId}
                type="button"
                className="canvas-empty__preset"
                onClick={() => onStartBlank(preset.sizeId)}
                aria-label={`Start blank ${preset.label}, ${formatMm(size.widthMm)} by ${formatMm(size.heightMm)} millimetres`}
              >
                <span className="canvas-empty__glyph-frame" aria-hidden="true">
                  <span className="canvas-empty__glyph" style={glyph} />
                </span>
                <span className="canvas-empty__preset-name">{preset.label}</span>
                <span className="canvas-empty__preset-size">
                  {formatMm(size.widthMm)}×{formatMm(size.heightMm)} mm
                </span>
              </button>
            );
          })}
        </div>
        <p className="canvas-empty__tip">
          <kbd>{formatShortcut('mod+k', PLATFORM)}</kbd> to search every command
          <span aria-hidden="true"> · </span>
          <kbd>?</kbd> for shortcuts
        </p>
      </section>
    </div>
  );
}

/**
 * Changes that make a right-clicked design the selection, as a right-click on
 * an element does, so the shortcuts its menu hints at act on that design. A
 * design that is already selected keeps the whole selection.
 */
export function contextMenuSelection(
  nodes: ReadonlyArray<{ id: string; selected?: boolean | undefined }>,
  nodeId: string,
): NodeChange[] {
  const target = nodes.find((node) => node.id === nodeId);
  if (!target || target.selected) return [];
  return nodes
    .filter((node) => Boolean(node.selected) !== (node.id === nodeId))
    .map((node) => ({
      id: node.id,
      type: 'select',
      selected: node.id === nodeId,
    }));
}

function handleNodesChange(changes: NodeChange[]): void {
  const s = useProjectStore.getState();
  const structural = changes.some(
    (change) => change.type === 'position' || change.type === 'remove',
  );
  s.applyNodes(
    applyNodeChanges(changes, s.nodes as unknown as Node[]) as unknown as LabelNodeShape[],
    structural,
  );
}

interface WorkspaceProps {
  focusMode: boolean;
  /** Zooms to and focuses this design, then reports it through onFocusedNode. */
  focusNodeId?: string | null | undefined;
  onFocusedNode?: (() => void) | undefined;
}

function Workspace({ focusMode, focusNodeId, onFocusedNode }: WorkspaceProps) {
  const { fitView, zoomIn, zoomOut, zoomTo, screenToFlowPosition } = useReactFlow();
  const nodes = useProjectStore((state) => state.nodes);
  const commit = useProjectStore((state) => state.commit);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const setEditingLabel = useProjectStore((state) => state.setEditingLabel);
  const preferences = useCanvasPreferences();
  const setPreferences = updateCanvasPreferences;
  useZoomCssVariable();
  useFocusModeRecenter(focusMode);

  const minimapHidden = useMinimapHidden();
  const FIT_PADDING = useMemo(
    () => fitPadding({ showMinimap: preferences.showMinimap, minimapHidden }),
    [preferences.showMinimap, minimapHidden],
  );
  useCanvasFocusRequests(FIT_PADDING);
  const fitViewOptions = useMemo(() => ({ padding: FIT_PADDING, maxZoom: 1.6 }), [FIT_PADDING]);

  const rfNodes = useMemo(() => nodes as unknown as Node[], [nodes]);
  const zoomTargets = useMemo(
    () => zoomSelectionIds(nodes, editingLabelId),
    [nodes, editingLabelId],
  );
  const empty = rfNodes.length === 0;

  const handleNodeDragStart: OnNodeDrag = useCallback(() => {
    commit();
  }, [commit]);

  const handlePaneClick = useCallback(() => {
    setEditingLabel(null);
  }, [setEditingLabel]);

  const fitAll = useCallback(() => {
    void fitView({ padding: FIT_PADDING, duration: 300 });
  }, [FIT_PADDING, fitView]);

  const focusNodes = useCallback(
    (ids: string[]) => {
      if (ids.length === 0) return;
      void fitView({
        nodes: ids.map((id) => ({ id })),
        padding: FIT_PADDING,
        duration: 300,
        maxZoom: 2,
      });
    },
    [FIT_PADDING, fitView],
  );

  const focusedNodeRef = useRef(onFocusedNode);
  focusedNodeRef.current = onFocusedNode;
  useEffect(() => {
    if (!focusNodeId) return;
    let frame = window.requestAnimationFrame(() => {
      frame = window.requestAnimationFrame(() => {
        focusNodes([focusNodeId]);
        document
          .querySelector<HTMLElement>(
            `.react-flow__node[data-id="${CSS.escape(focusNodeId)}"] .label-node`,
          )
          ?.focus({ preventScroll: true });
        focusedNodeRef.current?.();
      });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [focusNodeId, focusNodes]);

  /** Zoom to selection, from the strip, ⇧2 or the palette. */
  const focusSelection = useCallback(() => {
    const { nodes: current, editingLabelId: editing } = useProjectStore.getState();
    focusNodes(zoomSelectionIds(current, editing));
  }, [focusNodes]);

  const resetZoom = useCallback(() => {
    void zoomTo(1, { duration: 250 });
  }, [zoomTo]);

  const runCommand = useCallback(
    (command: CanvasCommand) => {
      if (command === 'fit-all') fitAll();
      else if (command === 'zoom-100') resetZoom();
      else focusSelection();
    },
    [fitAll, focusSelection, resetZoom],
  );
  useCanvasCommands(runCommand);

  const openTemplates = useCallback(() => navigateTo('templates'), []);

  const startBlank = useCallback(
    (sizeId: string, position?: XYPosition) => {
      const store = useProjectStore.getState();
      const nodeId = store.addLabel(blankDesign(sizeId), position);
      store.setEditingLabel(nodeId);
      window.requestAnimationFrame(() =>
        window.requestAnimationFrame(
          () =>
            void fitView({
              nodes: [{ id: nodeId }],
              padding: 0.4,
              duration: 300,
              maxZoom: 2.5,
            }),
        ),
      );
    },
    [fitView],
  );

  useEffect(() => {
    const handleZoomKeys = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.metaKey || event.ctrlKey) return;
      if (event.altKey || isTypingTarget(event.target)) return;
      if (
        document.querySelector(
          '[aria-modal="true"], [role="dialog"], .dialog-backdrop, .context-menu',
        )
      )
        return;
      if (event.shiftKey && event.code === 'Digit1') {
        event.preventDefault();
        fitAll();
      } else if (event.shiftKey && event.code === 'Digit2') {
        event.preventDefault();
        focusSelection();
      } else if (event.shiftKey && event.code === 'Digit0') {
        event.preventDefault();
        void zoomTo(1, { duration: 250 });
      } else if (event.key === '+' || event.key === '=') {
        event.preventDefault();
        void zoomIn({ duration: 160 });
      } else if (event.key === '-' || event.key === '_') {
        event.preventDefault();
        void zoomOut({ duration: 160 });
      }
    };
    document.addEventListener('keydown', handleZoomKeys);
    return () => document.removeEventListener('keydown', handleZoomKeys);
  }, [fitAll, focusSelection, zoomIn, zoomOut, zoomTo]);

  const pasteTargetTitle = (
    clipboardFilled: boolean,
    targetId: string | null,
  ): string | undefined => {
    if (!clipboardFilled) return 'Nothing has been copied yet';
    if (!targetId) return 'Select one design to paste into';
    return undefined;
  };

  const handleNodeContextMenu: NodeMouseHandler = useCallback(
    (event, node) => {
      event.preventDefault();
      const store = useProjectStore.getState();
      const select = contextMenuSelection(store.nodes, node.id);
      if (select.length > 0) handleNodesChange(select);
      const editing = store.editingLabelId === node.id;
      const labelData = node.data as unknown as LabelData;
      openContextMenu({
        x: event.clientX,
        y: event.clientY,
        label: `${labelData.name} design`,
        items: [
          {
            id: 'edit',
            label: 'Edit elements',
            hint: formatShortcut('enter', PLATFORM),
            icon: PenLine,
            disabled: editing,
            title: editing ? 'Already editing this design' : undefined,
            onSelect: () => store.setEditingLabel(node.id),
          },
          {
            id: 'zoom-to',
            label: ZOOM_SELECTION_LABEL,
            hint: formatShortcut('shift+2', PLATFORM),
            icon: LocateFixed,
            // The right-click selected this design, or kept the selection it is in.
            onSelect: () => focusNodes(zoomSelectionIds(useProjectStore.getState().nodes, node.id)),
          },
          {
            id: 'duplicate',
            label: 'Duplicate design',
            hint: formatShortcut('mod+d', PLATFORM),
            icon: CopyPlus,
            onSelect: () => store.duplicateLabel(node.id),
          },
          ...copyImageMenuItems(node.id),
          {
            id: 'mirror',
            label: MIRROR_LABEL,
            icon: FlipHorizontal2,
            title: MIRROR_DESCRIPTION,
            onSelect: () => store.mirrorLabel(node.id),
          },
          {
            id: 'delete',
            label: 'Delete design',
            hint: formatShortcut('del', PLATFORM),
            icon: Trash2,
            dividerBefore: true,
            danger: true,
            onSelect: () => store.deleteNodes([node.id]),
          },
        ],
      });
    },
    [focusNodes],
  );

  const handlePaneContextMenu = useCallback(
    (event: React.MouseEvent | MouseEvent) => {
      event.preventDefault();
      const store = useProjectStore.getState();
      const clipboardFilled = hasElementsOnClipboard();
      const selectedIds = store.nodes.filter((node) => node.selected).map((node) => node.id);
      const targetId = store.editingLabelId ?? (selectedIds.length === 1 ? selectedIds[0] : null);
      const noDesigns = store.nodes.length === 0;
      const dropAt = screenToFlowPosition({
        x: event.clientX,
        y: event.clientY,
      });

      openContextMenu({
        x: event.clientX,
        y: event.clientY,
        label: 'Canvas',
        items: [
          {
            id: 'paste',
            label: 'Paste into design',
            hint: formatShortcut('mod+v', PLATFORM),
            icon: ClipboardPaste,
            disabled: !clipboardFilled || targetId === null,
            title: pasteTargetTitle(clipboardFilled, targetId!),
            onSelect: () => {
              if (!targetId) return;
              const pasted = pasteElementsFromClipboard();
              if (pasted.length === 0) return;
              if (store.editingLabelId !== targetId) store.setEditingLabel(targetId);
              store.addElements(targetId, pasted);
            },
          },
          {
            id: 'blank',
            label: 'New blank shelf label here',
            icon: SquarePlus,
            dividerBefore: true,
            onSelect: () => startBlank(BLANK_DESIGN_PRESETS[0].sizeId, dropAt),
          },
          {
            id: 'templates',
            label: 'Browse templates',
            icon: LayoutTemplate,
            onSelect: openTemplates,
          },
          {
            id: 'fit',
            label: 'Fit all designs',
            hint: formatShortcut('shift+1', PLATFORM),
            icon: Maximize,
            dividerBefore: true,
            disabled: noDesigns,
            title: noDesigns ? 'No designs on the canvas yet' : undefined,
            onSelect: fitAll,
          },
          {
            id: 'zoom-100',
            label: 'Zoom to 100%',
            hint: formatShortcut('shift+0', PLATFORM),
            icon: RotateCcw,
            onSelect: resetZoom,
          },
          {
            id: 'select-all',
            label: 'Select all designs',
            hint: formatShortcut('mod+a', PLATFORM),
            icon: SquareDashedMousePointer,
            disabled: noDesigns,
            title: noDesigns ? 'No designs on the canvas yet' : undefined,
            onSelect: () =>
              handleNodesChange(
                store.nodes.map((node) => ({
                  id: node.id,
                  type: 'select',
                  selected: true,
                })),
              ),
          },
        ],
      });
    },
    [fitAll, openTemplates, resetZoom, screenToFlowPosition, startBlank],
  );

  const gridLabel = GRID_STYLE_LABELS[preferences.gridStyle];

  return (
    <ReactFlow
      className="canvas-workspace"
      nodes={rfNodes}
      edges={[]}
      nodeTypes={nodeTypes}
      onNodesChange={handleNodesChange}
      onNodeDragStart={handleNodeDragStart}
      onNodeContextMenu={handleNodeContextMenu}
      onPaneContextMenu={handlePaneContextMenu}
      onPaneClick={handlePaneClick}
      fitView
      fitViewOptions={fitViewOptions}
      minZoom={0.08}
      maxZoom={8}
      zoomOnDoubleClick={false}
      selectionOnDrag={editingLabelId === null}
      // React Flow's default selection key ("Shift") makes its pane capture
      // pointerdown while Shift is held, which swallowed ⇧-click multi-select
      // and the ⇧Drag axis lock inside a design. A plain drag already opens the
      // box selection, so the modifier buys nothing here.
      selectionKeyCode={null}
      panOnDrag={[1, 2]}
      panOnScroll
      onlyRenderVisibleElements
      proOptions={{ hideAttribution: true }}
      deleteKeyCode={null}
      // React Flow's arrow-key node moves skip undo; arrows nudge elements.
      disableKeyboardA11y
      nodesFocusable={false}
      noDragClassName="nodrag"
      noPanClassName="nopan"
      snapToGrid={preferences.snapToGrid}
      snapGrid={SNAP_GRID}
    >
      {preferences.gridStyle !== 'hidden' ? (
        <Background
          variant={
            preferences.gridStyle === 'dots' ? BackgroundVariant.Dots : BackgroundVariant.Lines
          }
          gap={SNAP_GRID[0]}
          size={preferences.gridStyle === 'dots' ? 1.2 : 0.7}
        />
      ) : null}
      <ZoomControls empty={empty} onFitAll={fitAll} />
      {preferences.showMinimap && !empty ? (
        <MiniMap
          pannable
          zoomable
          className="canvas-minimap"
          ariaLabel="Canvas overview"
          nodeBorderRadius={2}
          style={MINIMAP_STYLE}
        />
      ) : null}
      <Panel position="top-right" className="canvas-control-strip nodrag nopan">
        <button
          type="button"
          onClick={() =>
            setPreferences((current) => ({
              ...current,
              gridStyle: nextGridStyle(current.gridStyle),
            }))
          }
          {...tooltipProps(`Canvas grid: ${gridLabel} — click to change style`)}
          aria-label={`Canvas grid: ${gridLabel}. Change grid style.`}
          className={preferences.gridStyle !== 'hidden' ? 'is-active' : ''}
        >
          <Grid3X3 size={15} strokeWidth={1.75} />
          <span>{gridLabel}</span>
        </button>
        <button
          type="button"
          onClick={() =>
            setPreferences((current) => ({
              ...current,
              snapToGrid: !current.snapToGrid,
            }))
          }
          {...tooltipProps('Snap designs to the canvas grid')}
          aria-label="Snap designs to the canvas grid"
          aria-pressed={preferences.snapToGrid}
          className={preferences.snapToGrid ? 'is-active' : ''}
        >
          <Magnet size={15} strokeWidth={1.75} />
          <span>Snap</span>
        </button>
        <button
          type="button"
          onClick={() =>
            setPreferences((current) => ({
              ...current,
              showMinimap: !current.showMinimap,
            }))
          }
          {...tooltipProps('Show or hide the minimap')}
          aria-label="Show or hide the minimap"
          aria-pressed={preferences.showMinimap}
          className={`canvas-control-strip__map${preferences.showMinimap ? ' is-active' : ''}`}
        >
          <MapIcon size={15} strokeWidth={1.75} />
          <span>Map</span>
        </button>
        <button
          type="button"
          onClick={() =>
            setPreferences((current) => ({
              ...current,
              compactMode: !current.compactMode,
            }))
          }
          {...tooltipProps(
            preferences.compactMode
              ? 'Exit compact UI mode'
              : 'Compact UI mode — fit more tools on screen',
          )}
          aria-label={preferences.compactMode ? 'Exit compact UI mode' : 'Compact UI mode'}
          aria-pressed={preferences.compactMode}
          className={`canvas-control-strip__compact${preferences.compactMode ? ' is-active' : ''}`}
        >
          {preferences.compactMode ? (
            <Maximize2 size={15} strokeWidth={1.75} />
          ) : (
            <Minimize2 size={15} strokeWidth={1.75} />
          )}
          <span>{preferences.compactMode ? 'Normal UI' : 'Compact'}</span>
        </button>
        <span className="canvas-control-strip__divider" aria-hidden="true" />
        <button
          type="button"
          onClick={focusSelection}
          disabled={zoomTargets.length === 0}
          {...(zoomTargets.length === 0
            ? tooltipProps('Select a design to zoom to it')
            : tooltipProps(ZOOM_SELECTION_LABEL, 'shift+2'))}
          aria-label={ZOOM_SELECTION_LABEL}
        >
          <LocateFixed size={15} strokeWidth={1.75} />
          <span>{ZOOM_SELECTION_LABEL}</span>
        </button>
        <button
          type="button"
          onClick={resetZoom}
          {...tooltipProps('Reset canvas zoom to 100%', 'shift+0')}
          aria-label="Reset canvas zoom to 100%"
        >
          <RotateCcw size={15} strokeWidth={1.75} />
          <span>100%</span>
        </button>
      </Panel>
      {empty ? (
        <EmptyCanvas onPickTemplate={openTemplates} onStartBlank={(sizeId) => startBlank(sizeId)} />
      ) : null}
    </ReactFlow>
  );
}

export function CanvasWorkspace(props: WorkspaceProps) {
  return (
    <ReactFlowProvider>
      <Workspace {...props} />
      <ContextMenuHost />
    </ReactFlowProvider>
  );
}
