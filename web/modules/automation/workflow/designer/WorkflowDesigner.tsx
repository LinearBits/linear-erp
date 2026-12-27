import { useCallback, useMemo, useRef, useState } from 'react';
import { Controls, Panel, ReactFlow, useReactFlow, type Edge } from '@xyflow/react';
import { WorkflowIcon } from 'lucide-react';
import { useToast } from '@linearbits/sdk/ui';
import { CanvasDotBackground } from '@/lib/canvas/canvasDotGrid';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  broadcastAutomationChange,
  publishWorkflow,
  useAutomationChangeSync,
} from '../lib/automationCatalog';
import { WorkflowGraphError } from '../lib/errors';
import { backendGraphToCanvas, canvasGraphToBackend } from '../lib/graph';
import type { BackendGraph, WorkflowNode } from '../lib/types';
import {
  errorMessage,
  isVersionConflict,
  rejectedIssues,
  saveWorkflow,
  setWorkflowEnabled,
  WORKFLOWS_KEY,
  type WorkflowDocument,
  type WorkflowIssue,
} from '../lib/workflowApi';
import { issueCount, savedViewport } from './canvasHelpers';
import { CanvasHint } from './CanvasHint';
import { CanvasPanels } from './CanvasPanels';
import { displayEdgesOf, exitChoicesOf } from './canvasView';
import { ConflictNotice, DesignerActions } from './DesignerActions';
import { InspectorAside, StepInspector, WorkflowPanel } from './Inspector';
import { Palette } from './Palette';
import { RevisionsSheet } from './RevisionsSheet';
import { SaveTemplateButton } from './SaveTemplateButton';
import { ShortcutsSheet } from './ShortcutsSheet';
import { buildStepFlags, StepFlagsContext } from './stepFlags';
import { WORKFLOW_NODE_TYPES } from './StepNode';
import { TestRunPanel } from './TestRunPanel';
import { FIT_OPTIONS, useDesignerGraph } from './useDesignerGraph';
import { useDesignerKeys } from './useDesignerKeys';
import { useLeaveGuard } from './useLeaveGuard';
import { useTestRun } from './useTestRun';
import { WORKFLOW_EDGE_TYPES } from './WorkflowEdge';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const PRO_OPTIONS = { hideAttribution: true } as const;
const DEFAULT_EDGE_OPTIONS = { type: 'workflow' } as const;
const DELETE_KEYS = ['Delete', 'Backspace'];

/**
 * The workflow designer: Learn's React Flow canvas (`.algo-canvas` skin, dot
 * grid, edge styling) with a step palette, an inspector, dagre auto-layout, a
 * minimap, undo for deletions, test runs, and a versioned save that reports a
 * conflicting save instead of overwriting it.
 */
export function WorkflowDesigner({
  doc,
  onReload,
}: {
  readonly doc: WorkflowDocument;
  readonly onReload: () => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const flow = useReactFlow<WorkflowNode>();
  const initial = useMemo(() => backendGraphToCanvas(doc), [doc]);
  const canvas = useDesignerGraph(initial);
  const { nodes, edges, setNodes, setEdges, dirty, setDirty, graphRef, history } = canvas;
  const { addStep, focusStep, select } = canvas;
  const [name, setName] = useState(doc.name);
  const nameRef = useRef(name);
  nameRef.current = name;
  const [enabled, setEnabled] = useState(doc.enabled);
  const [version, setVersion] = useState(doc.updatedAt);
  // Saves and the on/off switch each name the version they replace: one waits
  // for the other, so neither is refused as a conflict with the other.
  const versionRef = useRef(doc.updatedAt);
  const lastWrite = useRef<Promise<void> | null>(null);
  const afterLastWrite = useCallback(<T,>(write: () => Promise<T>): Promise<T> => {
    const before = lastWrite.current;
    const next = before ? before.then(write) : write();
    const settled = next.then(
      () => undefined,
      () => undefined,
    );
    lastWrite.current = settled;
    void settled.then(() => {
      if (lastWrite.current === settled) lastWrite.current = null;
    });
    return next;
  }, []);
  const adoptVersion = useCallback((next: string) => {
    versionRef.current = next;
    setVersion(next);
  }, []);
  const [issues, setIssues] = useState<readonly WorkflowIssue[]>(doc.issues);
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [publishedRevisionNumber, setPublishedRevisionNumber] = useState(
    doc.publishedRevisionNumber,
  );
  const [hasUnpublishedChanges, setHasUnpublishedChanges] = useState(doc.hasUnpublishedChanges);
  const [pendingRevisionId, setPendingRevisionId] = useState(doc.pendingRevisionId);
  const [toggling, setToggling] = useState(false);
  useAutomationChangeSync();
  const [conflict, setConflict] = useState(false);
  const [problem, setProblem] = useState<{ nodeId: string | undefined; message: string } | null>(
    null,
  );
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [revisionsOpen, setRevisionsOpen] = useState(false);
  const [paletteShown, setPaletteShown] = useScreenPref<boolean>('palette', true);
  const [minimapShown, setMinimapShown] = useScreenPref<boolean>('minimap', true);
  const viewRef = useRef(initial.view);
  const testRun = useTestRun(doc.id);
  const editable = doc.canChange && can('workflows:edit');
  const mayRun = can('workflows:manage');

  const selectedNodes = nodes.filter((n) => n.selected);
  const selected = selectedNodes.length === 1 ? selectedNodes[0] : undefined;
  const hasTrigger = nodes.some((n) => n.type === 'trigger');
  const steps = nodes.filter((n) => n.type !== 'note');
  const onlyTrigger = steps.length === 0 || (steps.length === 1 && steps[0]?.type === 'trigger');
  const canSave = editable && dirty && !saving && !conflict;

  const flags = useMemo(
    () => buildStepFlags(issues, testRun.run, problem),
    [issues, problem, testRun.run],
  );
  const displayEdges = useMemo(() => displayEdgesOf(nodes, edges), [nodes, edges]);
  const nextSteps = useMemo(() => exitChoicesOf(selected, nodes, edges), [selected, nodes, edges]);

  const readGraph = useCallback(
    () => canvasGraphToBackend({ ...graphRef.current, view: viewRef.current }),
    [graphRef],
  );

  /** Saves the canvas; false when nothing was saved (a step to fix, a conflict, an error). */
  const save = useCallback(async (): Promise<boolean> => {
    const { nodes: current, edges: links } = graphRef.current;
    let stored: BackendGraph;
    try {
      stored = canvasGraphToBackend({
        nodes: current,
        edges: links,
        view: { ...viewRef.current, viewport: flow.getViewport() },
      });
    } catch (err) {
      if (!(err instanceof WorkflowGraphError)) throw err;
      setProblem({ nodeId: err.nodeId, message: err.message });
      if (err.nodeId) focusStep(err.nodeId);
      else toast.push(err.message, 'error');
      return false;
    }
    setSaving(true);
    try {
      const saved = await afterLastWrite(() =>
        saveWorkflow(doc.id, {
          name: name.trim() || 'Untitled workflow',
          version: versionRef.current,
          ...stored,
        }),
      );
      const next = backendGraphToCanvas(saved);
      const byId = new Map(next.nodes.map((n) => [n.id, n]));
      // What changed while the save was in flight stays as it is, and unsaved.
      const sent = new Map(current.map((n) => [n.id, n]));
      const latest = graphRef.current;
      const sameEdges =
        latest.edges.length === links.length && latest.edges.every((e, i) => e.id === links[i]?.id);
      const settled =
        sameEdges &&
        nameRef.current === name &&
        latest.nodes.length === current.length &&
        latest.nodes.every((n) => {
          const was = sent.get(n.id);
          return was !== undefined && was.data === n.data && was.position === n.position;
        });
      setNodes((shown) =>
        shown.map((n) => {
          const fresh = byId.get(n.id);
          return fresh && sent.get(n.id)?.data === n.data
            ? { ...n, type: fresh.type, data: fresh.data }
            : n;
        }),
      );
      if (sameEdges) setEdges(next.edges);
      viewRef.current = next.view;
      adoptVersion(saved.updatedAt);
      setIssues(saved.issues);
      setEnabled(saved.enabled);
      setPublishedRevisionNumber(saved.publishedRevisionNumber);
      setHasUnpublishedChanges(saved.hasUnpublishedChanges);
      setPendingRevisionId(saved.pendingRevisionId);
      if (settled) setDirty(false);
      setProblem(null);
      invalidateErpResources(WORKFLOWS_KEY);
      broadcastAutomationChange('workflow', doc.id);
      toast.push(
        saved.issues.length > 0
          ? `Draft saved. ${issueCount(saved.issues.length)} attention.`
          : 'Draft saved.',
        saved.issues.length > 0 ? 'warn' : 'success',
      );
      return true;
    } catch (err) {
      if (isVersionConflict(err)) {
        setConflict(true);
        return false;
      }
      // The server's own checks refused the graph: flag the steps it names.
      const refused = rejectedIssues(err, current.find((n) => n.type === 'trigger')?.id);
      const first = refused?.find((issue) => issue.severity === 'error' && issue.nodeId);
      if (refused) setIssues(refused);
      if (first?.nodeId) {
        setProblem({ nodeId: first.nodeId, message: first.message });
        focusStep(first.nodeId);
      }
      toast.push(errorMessage(err, 'Could not save the workflow.'), 'error');
      return false;
    } finally {
      setSaving(false);
    }
  }, [
    adoptVersion,
    afterLastWrite,
    doc.id,
    flow,
    focusStep,
    graphRef,
    name,
    setDirty,
    setEdges,
    setNodes,
    toast,
  ]);

  const toggle = useCallback(
    async (next: boolean) => {
      setToggling(true);
      try {
        const answer = await afterLastWrite(() =>
          setWorkflowEnabled(doc.id, next, versionRef.current),
        );
        setEnabled(answer.enabled);
        if (answer.updatedAt) adoptVersion(answer.updatedAt);
        if (answer.issues.length > 0) setIssues(answer.issues);
        invalidateErpResources(WORKFLOWS_KEY);
        broadcastAutomationChange('workflow', doc.id);
        const unsaved =
          next && dirty ? ' It runs the last published version until you publish.' : '';
        const attention =
          answer.issues.length > 0 ? ` ${issueCount(answer.issues.length)} attention.` : '';
        toast.push(
          `Workflow turned ${next ? 'on' : 'off'}.${unsaved}${attention}`,
          answer.issues.length > 0 ? 'warn' : 'success',
        );
      } catch (err) {
        if (isVersionConflict(err)) setConflict(true);
        else toast.push(errorMessage(err, 'Could not switch the workflow.'), 'error');
      } finally {
        setToggling(false);
      }
    },
    [adoptVersion, afterLastWrite, dirty, doc.id, toast],
  );

  const publish = useCallback(async () => {
    if (!editable || conflict || publishing) return;
    setPublishing(true);
    try {
      if (dirty) {
        const ok = await save();
        if (!ok) return;
      }
      const outcome = await publishWorkflow(doc.id);
      const updated = outcome.workflow;
      adoptVersion(updated.updatedAt);
      setPublishedRevisionNumber(updated.publishedRevisionNumber);
      setHasUnpublishedChanges(updated.hasUnpublishedChanges);
      setPendingRevisionId(updated.pendingRevisionId);
      setIssues(updated.issues);
      setProblem(null);
      invalidateErpResources(WORKFLOWS_KEY);
      broadcastAutomationChange('workflow', doc.id);
      if (outcome.revisionStatus === 'pending_approval') {
        toast.push(
          'Submitted for approval. Live runs keep using the previous version until approved.',
          'info',
        );
      } else {
        toast.push(
          `Published version ${outcome.revisionNumber ?? updated.publishedRevisionNumber}. Live runs now use it.`,
          'success',
        );
      }
    } catch (err) {
      if (isVersionConflict(err)) {
        setConflict(true);
        return;
      }
      const refused = rejectedIssues(
        err,
        graphRef.current.nodes.find((n) => n.type === 'trigger')?.id,
      );
      if (refused) {
        setIssues(refused);
        const first = refused.find((issue) => issue.severity === 'error' && issue.nodeId);
        if (first?.nodeId) {
          setProblem({ nodeId: first.nodeId, message: first.message });
          focusStep(first.nodeId);
        }
      }
      toast.push(errorMessage(err, 'Could not publish the workflow.'), 'error');
    } finally {
      setPublishing(false);
    }
  }, [
    adoptVersion,
    conflict,
    dirty,
    doc.id,
    editable,
    focusStep,
    graphRef,
    publishing,
    save,
    toast,
  ]);

  const closeInspector = useCallback(() => {
    select(null);
    setDetailsOpen(false);
  }, [select]);

  useDesignerKeys({
    editable,
    save: () => {
      if (canSave) void save();
    },
    undo: history.undo,
    redo: history.redo,
    close: closeInspector,
    fit: canvas.fit,
  });
  usePageKeys({
    '?': { run: () => setShortcutsOpen(true), label: 'Show the designer shortcuts' },
  });

  const { leaveVia, prompt } = useLeaveGuard(dirty);

  const viewport = savedViewport(initial.view);
  const showPalette = editable && paletteShown;

  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Workflows"
      title={name.trim() || 'Untitled workflow'}
      fill
      actions={
        <DesignerActions
          workflowId={doc.id}
          editable={editable}
          conflict={conflict}
          dirty={dirty}
          saving={saving}
          publishing={publishing}
          publishedRevisionNumber={publishedRevisionNumber}
          hasUnpublishedChanges={hasUnpublishedChanges}
          pendingRevisionId={pendingRevisionId}
          canSave={canSave}
          canUndo={history.canUndo}
          canRedo={history.canRedo}
          enabled={enabled}
          toggling={toggling}
          mayRun={mayRun}
          startingTest={testRun.starting}
          onRevisions={() => setRevisionsOpen(true)}
          onUndo={history.undo}
          onRedo={history.redo}
          onToggle={(next) => void toggle(next)}
          onTest={() => void testRun.start(async () => !dirty || save())}
          onSave={() => void save()}
          onPublish={() => void publish()}
          leaveVia={leaveVia}
          saveTemplate={
            can('workflows:create') && !onlyTrigger ? (
              <SaveTemplateButton name={name} readGraph={readGraph} />
            ) : undefined
          }
        />
      }
    >
      {conflict && <ConflictNotice onReload={onReload} />}
      <div className="relative flex min-h-0 flex-1">
        {showPalette && (
          <aside
            aria-label="Step palette"
            className="hidden w-60 shrink-0 overflow-y-auto border-e border-edge bg-panel md:block"
          >
            <Palette hasTrigger={hasTrigger} onAdd={addStep} />
          </aside>
        )}
        <div
          ref={canvas.wrapperRef}
          tabIndex={-1}
          className="relative min-h-0 min-w-0 flex-1 outline-none"
          onDragOver={canvas.onDragOver}
          onDrop={canvas.onDrop}
        >
          <PanelBoundary what="the workflow canvas">
            <StepFlagsContext.Provider value={flags}>
              <ReactFlow<WorkflowNode, Edge>
                style={FLOW_STYLE}
                className="algo-canvas h-full w-full"
                nodes={nodes}
                edges={displayEdges}
                nodeTypes={WORKFLOW_NODE_TYPES}
                edgeTypes={WORKFLOW_EDGE_TYPES}
                defaultEdgeOptions={DEFAULT_EDGE_OPTIONS}
                onNodesChange={canvas.onNodesChange}
                onEdgesChange={canvas.onEdgesChange}
                onConnect={canvas.onConnect}
                onConnectEnd={canvas.onConnectEnd}
                isValidConnection={canvas.isValidConnection}
                {...(viewport
                  ? { defaultViewport: viewport }
                  : { fitView: true, fitViewOptions: FIT_OPTIONS })}
                minZoom={0.2}
                maxZoom={1.75}
                nodesDraggable={editable}
                nodesConnectable={editable}
                edgesReconnectable={false}
                deleteKeyCode={editable ? DELETE_KEYS : null}
                connectionRadius={36}
                nodeDragThreshold={2}
                zoomOnDoubleClick={false}
                elevateEdgesOnSelect
                proOptions={PRO_OPTIONS}
                aria-label="Workflow canvas"
              >
                <CanvasDotBackground />
                <Controls showInteractive={false} position="bottom-left" />
                <CanvasPanels
                  editable={editable}
                  showPalette={showPalette}
                  paletteShown={paletteShown}
                  minimapShown={minimapShown}
                  workflowSettingsOpen={detailsOpen && !selected}
                  onAddStep={() => setPaletteOpen(true)}
                  onWorkflowSettings={() => {
                    select(null);
                    setDetailsOpen(true);
                  }}
                  onTogglePalette={() => setPaletteShown(!paletteShown)}
                  onToggleMinimap={() => setMinimapShown(!minimapShown)}
                  onTidy={canvas.tidy}
                  onShortcuts={() => setShortcutsOpen(true)}
                />
                {onlyTrigger && (
                  <Panel position="bottom-center" className="pointer-events-none !mb-16">
                    <CanvasHint
                      editable={editable}
                      hasTrigger={hasTrigger}
                      paletteShown={showPalette}
                      onAddStep={() => setPaletteOpen(true)}
                    />
                  </Panel>
                )}
                {testRun.runId && (
                  <Panel position="top-center" className="pointer-events-none">
                    <TestRunPanel
                      run={testRun.run}
                      error={testRun.error}
                      now={testRun.now}
                      onShowStep={focusStep}
                      onClose={testRun.close}
                      leaveVia={leaveVia}
                    />
                  </Panel>
                )}
              </ReactFlow>
            </StepFlagsContext.Provider>
          </PanelBoundary>
        </div>
        <InspectorAside
          shown={Boolean(selected) || detailsOpen}
          label={selected ? 'Step settings' : 'Workflow settings'}
        >
          <PanelBoundary
            what={selected ? 'the step settings' : 'the workflow settings'}
            resetKeys={[selected?.id]}
            bare
          >
            {selected ? (
              <StepInspector
                key={selected.id}
                node={selected}
                nodes={nodes}
                edges={edges}
                editable={editable}
                problem={problem?.nodeId === selected.id ? problem.message : undefined}
                exits={nextSteps}
                onChange={(patch) => {
                  canvas.updateNode(selected.id, patch);
                  setProblem((p) => (p?.nodeId === selected.id ? null : p));
                }}
                onPointExit={(port, target) => canvas.pointNodeExit(selected.id, port, target)}
                onDelete={() => canvas.deleteNode(selected.id)}
                onClose={closeInspector}
              />
            ) : (
              <WorkflowPanel
                name={name}
                enabled={enabled}
                editable={editable && !conflict}
                toggling={toggling}
                issues={issues}
                onName={(next) => {
                  setName(next);
                  setDirty(true);
                }}
                onToggle={(next) => void toggle(next)}
                onSelectStep={focusStep}
                onClose={() => setDetailsOpen(false)}
              />
            )}
          </PanelBoundary>
        </InspectorAside>
      </div>
      <Sheet open={paletteOpen} onClose={() => setPaletteOpen(false)} title="Add a step">
        <Palette
          hasTrigger={hasTrigger}
          onAdd={(item) => {
            addStep(item);
            setPaletteOpen(false);
          }}
        />
      </Sheet>
      <ShortcutsSheet
        open={shortcutsOpen}
        editable={editable}
        onClose={() => setShortcutsOpen(false)}
      />
      <RevisionsSheet
        open={revisionsOpen}
        workflowId={doc.id}
        version={version}
        editable={editable}
        onClose={() => setRevisionsOpen(false)}
        onRestored={onReload}
      />
      {prompt}
    </ErpPage>
  );
}
