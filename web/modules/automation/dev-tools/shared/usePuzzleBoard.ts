import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { getNodesBounds, useNodesState, type Edge, type ReactFlowInstance } from '@xyflow/react';
import { SIDEBAR_PANEL_SPACE, SIDEBAR_RAIL_SPACE, type Board, type BoardNode } from './board';
import {
  assembledLayout,
  cardViewport,
  compactStripHeight,
  dockedJoints,
  nearestJoint,
  reseatDocked,
  topAnchoredViewport,
} from './board-geometry';

/**
 * The puzzle board both tools share: layout mode, dragging and snapping,
 * docking, the staggered assemble/scatter, focus mode, and keeping the board
 * anchored to the top of the canvas. An open sidebar panel reserves its flyout.
 */
export function usePuzzleBoard(board: Board, activePanel: string | null) {
  const { order, createFlowNodes } = board;
  const [compactFlow, setCompactFlow] = useState(false);
  const [flowNodes, setFlowNodes, onFlowNodesChange] = useNodesState<BoardNode>(
    createFlowNodes(false),
  );
  const [draggingPiece, setDraggingPiece] = useState(false);
  const [nodesMode, setNodesMode] = useState(false);
  const [dockResetTick, setDockResetTick] = useState(0);
  const appliedDockReset = useRef(0);
  const prevDocked = useRef<Record<string, boolean>>({});
  const [focusedId, setFocusedId] = useState<string | null>(null);
  const focusedIdRef = useRef<string | null>(null);
  const [nearId, setNearId] = useState<string | null>(null);
  const [pulseIds, setPulseIds] = useState<ReadonlySet<string>>(new Set());
  const flowInstance = useRef<ReactFlowInstance<BoardNode, Edge> | null>(null);
  const canvasRef = useRef<HTMLDivElement>(null);
  const puzzleTimers = useRef<number[]>([]);
  const assembledFor = useRef<boolean | null>(null);

  useEffect(() => {
    // Five cards each run their own content ResizeObserver alongside React
    // Flow's internal per-node observer; several firing within one frame on
    // mount/resize trips this well-known benign browser warning, which some
    // dev tooling (and error trackers) otherwise surface as a hard error.
    const ignoreBenignResizeObserverError = (event: ErrorEvent) => {
      if (event.message?.includes('ResizeObserver loop')) {
        event.stopImmediatePropagation();
      }
    };
    window.addEventListener('error', ignoreBenignResizeObserverError);
    return () => window.removeEventListener('error', ignoreBenignResizeObserverError);
  }, []);

  useEffect(() => {
    const media = window.matchMedia('(max-width: 620px)');
    const updateLayout = () => setCompactFlow(media.matches);
    updateLayout();
    media.addEventListener('change', updateLayout);
    return () => media.removeEventListener('change', updateLayout);
  }, []);

  useEffect(() => {
    const resetForLayoutMode = () => {
      setDockResetTick((value) => value + 1);
      setFlowNodes(createFlowNodes(compactFlow));
      setNodesMode(compactFlow);
    };
    resetForLayoutMode();
  }, [compactFlow, setFlowNodes, createFlowNodes]);

  const connections = board.connections(compactFlow);
  const nodeById = useMemo(() => new Map(flowNodes.map((node) => [node.id, node])), [flowNodes]);

  const clearPuzzleTimers = useCallback(() => {
    puzzleTimers.current.forEach((timer) => window.clearTimeout(timer));
    puzzleTimers.current = [];
  }, []);

  useEffect(() => clearPuzzleTimers, [clearPuzzleTimers]);

  const dockedMap = useMemo(
    () => dockedJoints(board, connections, nodeById, compactFlow),
    [board, connections, nodeById, compactFlow],
  );

  const allDocked = connections.every((connection) => dockedMap[connection.id]);

  // Compact mode scrolls the strip natively instead of panning the canvas, so
  // the flow container must be as tall as the assembled strip.
  const compactCanvasHeight = useMemo(
    () => (compactFlow ? compactStripHeight(board, nodeById) : undefined),
    [board, compactFlow, nodeById],
  );

  const flowEdges = useMemo<Edge[]>(
    () =>
      connections.map((connection) => ({
        id: connection.id,
        source: connection.source,
        target: connection.target,
        sourceHandle: connection.id,
        targetHandle: connection.id,
        type: 'puzzle',
        hidden: dockedMap[connection.id] ?? false,
        data: { accent: connection.accent, near: nearId === connection.id },
      })),
    [connections, dockedMap, nearId],
  );

  const snapCandidate = useCallback(
    (node: BoardNode) => nearestJoint(board, connections, nodeById, compactFlow, node),
    [board, connections, nodeById, compactFlow],
  );

  const handleNodeDrag = useCallback(
    (_: unknown, node: BoardNode) => {
      const best = snapCandidate(node);
      const next = best && best.dist < 70 ? best.connection.id : null;
      setNearId((previous) => (previous === next ? previous : next));
    },
    [snapCandidate],
  );

  const pulse = useCallback((ids: string[]) => {
    setPulseIds(new Set(ids));
    navigator.vibrate?.(10);
    puzzleTimers.current.push(window.setTimeout(() => setPulseIds(new Set()), 520));
  }, []);

  const handleNodeDragStart = useCallback(() => {
    clearPuzzleTimers();
    setDraggingPiece(true);
  }, [clearPuzzleTimers]);

  const handleNodeDragStop = useCallback(
    (_: unknown, node: BoardNode) => {
      setDraggingPiece(false);
      setNearId(null);
      const best = snapCandidate(node);
      if (best && best.dist < 36) {
        const { target } = best;
        setFlowNodes((nodes) =>
          nodes.map((entry) => (entry.id === node.id ? { ...entry, position: target } : entry)),
        );
        pulse([best.connection.source, best.connection.target]);
      }
    },
    [snapCandidate, setFlowNodes, pulse],
  );

  // Cards change height as content changes (added zones, longer lists). Keep
  // already-docked joints flush by re-seating children when an anchor
  // resizes — but never while the user is actively dragging a piece away.
  useEffect(() => {
    if (appliedDockReset.current !== dockResetTick) {
      appliedDockReset.current = dockResetTick;
      prevDocked.current = {};
    }
    if (draggingPiece) {
      prevDocked.current = dockedMap;
      return;
    }
    const broken = connections.filter(
      (connection) => prevDocked.current[connection.id] && !dockedMap[connection.id],
    );
    if (!broken.length) {
      prevDocked.current = dockedMap;
      return;
    }
    setFlowNodes((nodes) =>
      reseatDocked(board, connections, nodes, prevDocked.current, compactFlow),
    );
  }, [board, dockedMap, connections, compactFlow, setFlowNodes, draggingPiece, dockResetTick]);

  const computeDockedLayout = useCallback(
    () => assembledLayout(board, connections, nodeById, compactFlow),
    [board, connections, compactFlow, nodeById],
  );

  // fitView() centers the board in both axes, leaving a tall empty band above
  // it. Anchor near the top of the canvas instead, with a small gap, and only
  // center horizontally.
  const anchorBoardTop = useCallback(
    (durationMs = 500) => {
      // Never yank the user out of focus mode (e.g. from a window resize, or
      // assemble()'s own trailing re-anchor racing a just-issued focusCard) —
      // exitFocus is the only path that should return to the full board.
      if (focusedIdRef.current) return;
      const instance = flowInstance.current;
      const container = canvasRef.current;
      if (!instance || !container) return;
      const nodes = instance.getNodes();
      if (!nodes.length) return;
      const bounds = getNodesBounds(nodes);
      if (!bounds.width || !bounds.height) return;
      // Desktop reserves a strip on the left for the sidebar — just the rail
      // when collapsed, or the rail plus its flyout panel once one is open —
      // and centers the board in what's left; the mobile strip has no
      // sidebar, so it just centers its single column, filling a touch more
      // of the width. Either way the fit is width-only — the board is free to
      // run taller than the fold since panning/scrolling stays available.
      const railSpace = compactFlow ? 0 : activePanel ? SIDEBAR_PANEL_SPACE : SIDEBAR_RAIL_SPACE;
      void instance.setViewport(
        topAnchoredViewport(bounds, container.clientWidth, railSpace, compactFlow),
        { duration: durationMs },
      );
    },
    [compactFlow, activePanel],
  );

  // Zooms the canvas to a single card ("focus mode"), reusing the same
  // width/height-fit math as anchorBoardTop but scoped to one node's bounds.
  const focusCard = useCallback(
    (id: string) => {
      if (compactFlow) return;
      const instance = flowInstance.current;
      const container = canvasRef.current;
      const node = instance?.getNodes().find((entry) => entry.id === id);
      if (!instance || !container || !node?.measured?.width || !node.measured?.height) return;
      const railSpace = activePanel ? SIDEBAR_PANEL_SPACE : SIDEBAR_RAIL_SPACE;
      void instance.setViewport(
        cardViewport(
          { ...node.position, width: node.measured.width, height: node.measured.height },
          { width: container.clientWidth, height: container.clientHeight },
          railSpace,
        ),
        { duration: 450 },
      );
      focusedIdRef.current = id;
      setFocusedId(id);
    },
    [compactFlow, activePanel],
  );

  const exitFocus = useCallback(() => {
    focusedIdRef.current = null;
    setFocusedId(null);
    anchorBoardTop(450);
  }, [anchorBoardTop]);

  const assemble = useCallback(() => {
    clearPuzzleTimers();
    setDockResetTick((value) => value + 1);
    const layout = computeDockedLayout();
    order.forEach((id, index) => {
      puzzleTimers.current.push(
        window.setTimeout(() => {
          setFlowNodes((nodes) =>
            nodes.map((entry) =>
              entry.id === id && layout[id] ? { ...entry, position: layout[id] } : entry,
            ),
          );
          if (index > 0) {
            setPulseIds((previous) => new Set(previous).add(id));
            puzzleTimers.current.push(
              window.setTimeout(
                () =>
                  setPulseIds((previous) => {
                    const next = new Set(previous);
                    next.delete(id);
                    return next;
                  }),
                520,
              ),
            );
          }
        }, index * 150),
      );
    });
    puzzleTimers.current.push(
      window.setTimeout(() => anchorBoardTop(500), order.length * 150 + 480),
    );
  }, [clearPuzzleTimers, computeDockedLayout, setFlowNodes, anchorBoardTop, order]);

  useEffect(() => {
    // nodesMode lags one render behind a breakpoint flip; waiting for it (and
    // for fresh measurements) keeps assemble from docking with the previous
    // mode's card heights.
    if (assembledFor.current === compactFlow || nodesMode !== compactFlow) return;
    const ready = order.every((id) => (nodeById.get(id)?.measured?.height ?? 0) > 0);
    if (!ready) return;
    assembledFor.current = compactFlow;
    puzzleTimers.current.push(window.setTimeout(assemble, 0));
  }, [nodeById, compactFlow, nodesMode, assemble, order]);

  const toggleAssembly = useCallback(() => {
    if (!allDocked) {
      assemble();
      return;
    }
    clearPuzzleTimers();
    setDockResetTick((value) => value + 1);
    const layout = computeDockedLayout();
    const offsets = board.scatter(compactFlow);
    setFlowNodes((nodes) =>
      nodes.map((entry) => {
        const docked = layout[entry.id];
        const offset = offsets[entry.id];
        return docked && offset
          ? { ...entry, position: { x: docked.x + offset.x, y: docked.y + offset.y } }
          : entry;
      }),
    );
    puzzleTimers.current.push(window.setTimeout(() => anchorBoardTop(500), 550));
  }, [
    allDocked,
    assemble,
    clearPuzzleTimers,
    computeDockedLayout,
    compactFlow,
    setFlowNodes,
    anchorBoardTop,
    board,
  ]);

  useEffect(() => {
    let frame = 0;
    const onResize = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => anchorBoardTop(0));
    };
    window.addEventListener('resize', onResize);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('resize', onResize);
    };
  }, [anchorBoardTop]);

  // Opening or closing a sidebar tool panel changes how much width it
  // reserves; re-flow the board so its expanded flyout never overlaps cards.
  // Skipped on the very first render — assemble()'s own initial anchor call
  // (scheduled once nodes are measured) already handles first paint.
  const panelSpaceMounted = useRef(false);
  useEffect(() => {
    if (!panelSpaceMounted.current) {
      panelSpaceMounted.current = true;
      return;
    }
    anchorBoardTop(350);
  }, [activePanel, anchorBoardTop]);

  return {
    board,
    compactFlow,
    flowNodes,
    onFlowNodesChange,
    flowInstance,
    canvasRef,
    draggingPiece,
    nearId,
    pulseIds,
    connections,
    dockedMap,
    allDocked,
    compactCanvasHeight,
    flowEdges,
    handleNodeDragStart,
    handleNodeDrag,
    handleNodeDragStop,
    focusedId,
    focusCard,
    exitFocus,
    toggleAssembly,
  };
}

export type PuzzleBoard = ReturnType<typeof usePuzzleBoard>;
