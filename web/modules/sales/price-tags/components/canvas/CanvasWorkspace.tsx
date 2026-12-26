import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  Background,
  BackgroundVariant,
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
  useReactFlow,
} from '@xyflow/react';
import {
  ClipboardPasteIcon,
  CopyPlusIcon,
  FlipHorizontal2Icon,
  Grid3X3Icon,
  LayoutTemplateIcon,
  LocateFixedIcon,
  MagnetIcon,
  MapIcon,
  MaximizeIcon,
  Maximize2Icon,
  Minimize2Icon,
  PenLineIcon,
  RotateCcwIcon,
  SquareDashedMousePointerIcon,
  SquarePlusIcon,
  Trash2Icon,
} from 'lucide-react';
import '@xyflow/react/dist/style.css';
import type { LabelData, LabelNodeShape } from '../../lib/types';
import { hasElementsOnClipboard, pasteElementsFromClipboard } from '../../lib/elementClipboard';
import { isTypingTarget } from '../../lib/typingTarget';
import { useProjectStore } from '../../store/projectStore';
import { navigateTo } from '../app/appNavigation';
import { tooltipProps } from '../app/useTooltip';
import {
  BLANK_DESIGN_PRESETS,
  ZOOM_SELECTION_LABEL,
  blankDesign,
  fitPadding,
  zoomSelectionIds,
} from './canvasChrome';
import { ContextMenuHost, openContextMenu } from './ContextMenu';
import { copyImageMenuItems } from '../export/copyDesignImage';
import { type CanvasCommand } from './canvasFocus';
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
import {
  EmptyCanvas,
  useCanvasCommands,
  useCanvasFocusRequests,
  useFocusModeRecenter,
  useMinimapHidden,
  useZoomCssVariable,
  ZoomControls,
} from './CanvasWorkspaceParts';
import { LabelNode } from './LabelNode';
import './canvas.css';

const PLATFORM = detectShortcutPlatform();
const nodeTypes: NodeTypes = { label: LabelNode as NodeTypes[string] };
const SNAP_GRID: [number, number] = [16, 16];
const MINIMAP_STYLE = { width: 176, height: 120 };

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
  const runtime = useAppRuntime();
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
      openContextMenu(
        {
          x: event.clientX,
          y: event.clientY,
          label: `${labelData.name} design`,
          items: [
            {
              id: 'edit',
              label: 'Edit elements',
              hint: formatShortcut('enter', PLATFORM),
              icon: PenLineIcon,
              disabled: editing,
              title: editing ? 'Already editing this design' : undefined,
              onSelect: () => store.setEditingLabel(node.id),
            },
            {
              id: 'zoom-to',
              label: ZOOM_SELECTION_LABEL,
              hint: formatShortcut('shift+2', PLATFORM),
              icon: LocateFixedIcon,
              // The right-click selected this design, or kept the selection it is in.
              onSelect: () =>
                focusNodes(zoomSelectionIds(useProjectStore.getState().nodes, node.id)),
            },
            {
              id: 'duplicate',
              label: 'Duplicate design',
              hint: formatShortcut('mod+d', PLATFORM),
              icon: CopyPlusIcon,
              onSelect: () => store.duplicateLabel(node.id),
            },
            ...copyImageMenuItems(node.id),
            {
              id: 'mirror',
              label: MIRROR_LABEL,
              icon: FlipHorizontal2Icon,
              title: MIRROR_DESCRIPTION,
              onSelect: () => store.mirrorLabel(node.id),
            },
            {
              id: 'delete',
              label: 'Delete design',
              hint: formatShortcut('del', PLATFORM),
              icon: Trash2Icon,
              dividerBefore: true,
              danger: true,
              onSelect: () => store.deleteNodes([node.id]),
            },
          ],
        },
        runtime,
      );
    },
    [focusNodes, runtime],
  );

  const handlePaneContextMenu = useCallback(
    (event: React.MouseEvent | MouseEvent) => {
      event.preventDefault();
      const store = useProjectStore.getState();
      const clipboardFilled = hasElementsOnClipboard(runtime);
      const selectedIds = store.nodes.filter((node) => node.selected).map((node) => node.id);
      const targetId = store.editingLabelId ?? (selectedIds.length === 1 ? selectedIds[0] : null);
      const noDesigns = store.nodes.length === 0;
      const dropAt = screenToFlowPosition({
        x: event.clientX,
        y: event.clientY,
      });

      openContextMenu(
        {
          x: event.clientX,
          y: event.clientY,
          label: 'Canvas',
          items: [
            {
              id: 'paste',
              label: 'Paste into design',
              hint: formatShortcut('mod+v', PLATFORM),
              icon: ClipboardPasteIcon,
              disabled: !clipboardFilled || targetId === null,
              title: pasteTargetTitle(clipboardFilled, targetId!),
              onSelect: () => {
                if (!targetId) return;
                const pasted = pasteElementsFromClipboard(runtime);
                if (pasted.length === 0) return;
                if (store.editingLabelId !== targetId) store.setEditingLabel(targetId);
                store.addElements(targetId, pasted);
              },
            },
            {
              id: 'blank',
              label: 'New blank shelf label here',
              icon: SquarePlusIcon,
              dividerBefore: true,
              onSelect: () => startBlank(BLANK_DESIGN_PRESETS[0].sizeId, dropAt),
            },
            {
              id: 'templates',
              label: 'Browse templates',
              icon: LayoutTemplateIcon,
              onSelect: openTemplates,
            },
            {
              id: 'fit',
              label: 'Fit all designs',
              hint: formatShortcut('shift+1', PLATFORM),
              icon: MaximizeIcon,
              dividerBefore: true,
              disabled: noDesigns,
              title: noDesigns ? 'No designs on the canvas yet' : undefined,
              onSelect: fitAll,
            },
            {
              id: 'zoom-100',
              label: 'Zoom to 100%',
              hint: formatShortcut('shift+0', PLATFORM),
              icon: RotateCcwIcon,
              onSelect: resetZoom,
            },
            {
              id: 'select-all',
              label: 'Select all designs',
              hint: formatShortcut('mod+a', PLATFORM),
              icon: SquareDashedMousePointerIcon,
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
        },
        runtime,
      );
    },
    [fitAll, openTemplates, resetZoom, runtime, screenToFlowPosition, startBlank],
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
          tabIndex={0}
          {...tooltipProps(`Canvas grid: ${gridLabel} — click to change style`)}
          aria-label={`Canvas grid: ${gridLabel}. Change grid style.`}
          className={preferences.gridStyle !== 'hidden' ? 'is-active' : ''}
        >
          <Grid3X3Icon size={15} strokeWidth={1.75} />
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
          tabIndex={0}
          {...tooltipProps('Snap designs to the canvas grid')}
          aria-label="Snap designs to the canvas grid"
          aria-pressed={preferences.snapToGrid}
          className={preferences.snapToGrid ? 'is-active' : ''}
        >
          <MagnetIcon size={15} strokeWidth={1.75} />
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
          tabIndex={0}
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
          tabIndex={0}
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
            <Maximize2Icon size={15} strokeWidth={1.75} />
          ) : (
            <Minimize2Icon size={15} strokeWidth={1.75} />
          )}
          <span>{preferences.compactMode ? 'Normal UI' : 'Compact'}</span>
        </button>
        <span className="canvas-control-strip__divider" aria-hidden="true" />
        <button
          type="button"
          onClick={focusSelection}
          disabled={zoomTargets.length === 0}
          tabIndex={0}
          {...(zoomTargets.length === 0
            ? tooltipProps('Select a design to zoom to it')
            : tooltipProps(ZOOM_SELECTION_LABEL, 'shift+2'))}
          aria-label={ZOOM_SELECTION_LABEL}
        >
          <LocateFixedIcon size={15} strokeWidth={1.75} />
          <span>{ZOOM_SELECTION_LABEL}</span>
        </button>
        <button
          type="button"
          onClick={resetZoom}
          tabIndex={0}
          {...tooltipProps('Reset canvas zoom to 100%', 'shift+0')}
          aria-label="Reset canvas zoom to 100%"
        >
          <RotateCcwIcon size={15} strokeWidth={1.75} />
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
