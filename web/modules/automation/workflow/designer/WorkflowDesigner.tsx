import { useCallback, useMemo, useRef, useState } from 'react';
import { WorkflowIcon } from 'lucide-react';
import { useToast } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { WorkflowImportSheet } from '../components/WorkflowImportSheet';
import { backendGraphToCanvas, canvasGraphToBackend } from '../lib/graph';
import { APPROVAL_GATE_KEY, fetchApprovalGate } from '../lib/logicStudioApproval';
import { publicationWords } from '../lib/publication';
import { taggedEntities, withRecordType } from '../lib/recordTags';
import { subjectOf, testStart } from '../lib/runSubject';
import type { WorkflowGraph } from '../lib/types';
import type { WorkflowDocument } from '../lib/workflowApi';
import {
  downloadJson,
  portableGraph,
  slugFilename,
  type PortableWorkflow,
} from '../lib/workflowPortable';
import { stepTitle } from './canvasHelpers';
import { lintCanvasGraph } from './canvasLint';
import { displayEdgesOf, exitChoicesOf } from './canvasView';
import { DesignerActions } from './DesignerActions';
import { DesignerCanvas } from './DesignerCanvas';
import { AfterPublishNotice, ConflictNotice, NoPublishNotice } from './DesignerNotices';
import { DesignerOutlineSheet } from './DesignerOutlineSheet';
import { DesignerState } from './DesignerState';
import { InspectorAside, StepInspector, WorkflowPanel } from './Inspector';
import { Palette } from './Palette';
import { QuickAddSheet } from './QuickAddSheet';
import { RevisionsSheet } from './RevisionsSheet';
import { SaveTemplateButton } from './SaveTemplateButton';
import { ShortcutsSheet } from './ShortcutsSheet';
import { buildStepFlags } from './stepFlags';
import { TestRunSheet } from './TestRunSheet';
import { useDecidedElsewhere } from './useDecidedElsewhere';
import { useDesignerGraph } from './useDesignerGraph';
import { useDesignerKeys } from './useDesignerKeys';
import { useLeaveGuard } from './useLeaveGuard';
import { useTestRun } from './useTestRun';
import { useWorkflowWrites } from './useWorkflowWrites';

const SHOWN: readonly string[] = ['1'];
const openedAt = (graph: WorkflowGraph, stepId: string): WorkflowGraph =>
  stepId
    ? { ...graph, nodes: graph.nodes.map((n) => (n.id === stepId ? { ...n, selected: true } : n)) }
    : graph;

/** Compact workflow designer with search/filter palette, quick-add (`a`), outline/lint, duplicate (`⌘D`), zoom/snap/lock bar, layout direction, and JSON export/import. */
export function WorkflowDesigner({
  doc,
  onReload,
}: {
  readonly doc: WorkflowDocument;
  readonly onReload: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [openAt] = useQueryParam('step', '');
  const initial = useMemo(() => openedAt(backendGraphToCanvas(doc), openAt), [doc, openAt]);
  const canvas = useDesignerGraph(initial);
  const { nodes, edges, dirty, setDirty, history, addStep, focusStep, select } = canvas;
  const [name, setName] = useState(doc.name);
  const [tags, setTags] = useState<readonly string[]>(doc.tags);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [quickAddOpen, setQuickAddOpen] = useState(false);
  const [outlineModal, setOutlineModal] = useState<'outline' | 'lint' | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [testing, setTesting] = useState(false);
  const [versions, setVersions] = useQueryParam('versions', '', { allowed: SHOWN });
  const [paletteShown, setPaletteShown] = useScreenPref<boolean>('palette', true);
  const [minimapShown, setMinimapShown] = useScreenPref<boolean>('minimap', true);
  const [snapToGrid, setSnapToGrid] = useScreenPref<boolean>('snap-grid', true);
  const [compactCards, setCompactCards] = useScreenPref<boolean>('compact-cards', false);
  const [layoutDir, setLayoutDir] = useScreenPref<'LR' | 'TB'>('layout-dir', 'LR');
  const [locked, setLocked] = useState(false);
  const viewRef = useRef(initial.view);
  const testRun = useTestRun(doc.id);

  const showWorkflow = useCallback(() => {
    select(null);
    setDetailsOpen(true);
  }, [select]);
  const writes = useWorkflowWrites({ doc, canvas, name, tags, viewRef, onIssues: showWorkflow });
  const { enabled, saving, conflict, problem, setProblem, issues, save, toggle } = writes;

  const decided = (stored: WorkflowDocument) => {
    if (dirty || writes.knowsDraft(stored)) writes.decided(stored);
    else onReload();
  };
  useDecidedElsewhere({
    workflowId: doc.id,
    waiting: writes.pendingRevisionId,
    onDecided: decided,
    onSeeWhy: () => setVersions('1'),
  });

  const editable = doc.canChange && can('workflows:edit');
  const mayPublish = editable && (can('workflowlogic:publish') || can('config_revision:publish'));
  const gate = useErpResource(
    mayPublish && can('workflowlogic:view') ? APPROVAL_GATE_KEY : null,
    fetchApprovalGate,
  );
  const canSave = editable && dirty && !saving && !conflict;
  const pending = writes.pendingRevisionId !== '';
  const runs = publicationWords({
    enabled,
    version: writes.publishedNumber,
    changed: dirty || writes.hasUnpublishedChanges,
    pending,
  });

  const selectedNodes = nodes.filter((n) => n.selected);
  const selected = selectedNodes.length === 1 ? selectedNodes[0] : undefined;
  const start = nodes.find((n) => n.type === 'trigger')?.data;
  const manualRecordType = taggedEntities(tags)[0] ?? '';
  const subject = start ? subjectOf(start, manualRecordType) : '';

  const flags = useMemo(
    () => buildStepFlags(issues, testRun.run, problem),
    [issues, problem, testRun.run],
  );
  const lintIssues = useMemo(() => lintCanvasGraph(nodes, edges), [nodes, edges]);
  const displayEdges = useMemo(() => displayEdgesOf(nodes, edges), [nodes, edges]);
  const nextSteps = useMemo(() => exitChoicesOf(selected, nodes, edges), [selected, nodes, edges]);

  const steps = nodes.filter((n) => n.type !== 'note');
  const onlyTrigger = steps.length === 0 || (steps.length === 1 && steps[0]?.type === 'trigger');
  const readGraph = useCallback(
    () => canvasGraphToBackend({ ...canvas.graphRef.current, view: viewRef.current }),
    [canvas.graphRef],
  );
  const saved = async () => !dirty || save();
  const test = async (recordId?: string) => {
    const started = await testRun.start(
      saved,
      recordId && start
        ? async () => testStart(start, subject, await getEntity(subject, recordId))
        : undefined,
    );
    if (started) setTesting(false);
  };
  const closeInspector = useCallback(() => {
    select(null);
    setDetailsOpen(false);
  }, [select]);
  const exportJson = () => {
    const graph = readGraph();
    downloadJson(slugFilename(name || 'workflow'), { version: 1, name, tags, ...graph });
    toast.push('Workflow JSON downloaded.', 'success');
  };
  const importOntoCanvas = async (items: readonly PortableWorkflow[]) => {
    const first = items[0];
    if (!first) return;
    const next = backendGraphToCanvas(portableGraph(first));
    canvas.replaceGraph(next.nodes, next.edges);
    if (first.name) setName(first.name);
    if (first.tags.length > 0) setTags(first.tags);
    setImportOpen(false);
    toast.push(`Loaded “${first.name}” onto canvas (unsaved draft).`, 'success');
  };

  useDesignerKeys({
    editable: editable && !locked,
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
    ...(editable && !locked
      ? {
          a: { run: () => setQuickAddOpen(true), label: 'Quick add step' },
          d: {
            run: () => {
              if (selected && selected.type !== 'trigger') canvas.duplicateNode(selected.id);
            },
            label: 'Duplicate selected step',
          },
        }
      : {}),
  });

  const { leaveVia, prompt } = useLeaveGuard(dirty);
  const showPalette = editable && paletteShown;
  const palette = { hasTrigger: start !== undefined };

  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Workflows"
      title={name.trim() || 'Untitled workflow'}
      fill
      meta={
        <DesignerState
          runs={runs}
          pending={pending}
          editable={editable}
          conflict={conflict}
          dirty={dirty}
          unpublished={runs.waits && writes.publishedNumber > 0 && !pending}
          onVersions={() => setVersions('1')}
        />
      }
      actions={
        <DesignerActions
          workflowId={doc.id}
          editable={editable}
          conflict={conflict}
          dirty={dirty}
          saving={saving}
          publishing={writes.publishing}
          pending={pending}
          needsApproval={gate.data?.enabled === true}
          canSave={canSave}
          canUndo={history.canUndo}
          canRedo={history.canRedo}
          enabled={enabled}
          toggling={writes.toggling}
          mayRun={can('workflows:manage')}
          startingTest={testRun.starting}
          onVersions={() => setVersions('1')}
          onUndo={history.undo}
          onRedo={history.redo}
          onToggle={(next) => void toggle(next)}
          onTest={() => (subject ? setTesting(true) : void test())}
          onSave={() => void save()}
          onPublish={mayPublish ? () => void writes.publish() : undefined}
          onExportJson={exportJson}
          onImportJson={() => setImportOpen(true)}
          leaveVia={leaveVia}
          saveTemplate={
            can('workflows:create') && !onlyTrigger ? (
              <SaveTemplateButton name={name} readGraph={readGraph} />
            ) : undefined
          }
        />
      }
    >
      {conflict && <ConflictNotice unsaved={dirty} onReload={onReload} />}
      {!conflict && writes.afterPublish && (
        <AfterPublishNotice
          after={writes.afterPublish}
          publishedNumber={writes.publishedNumber}
          runs={runs.detail}
          toggling={writes.toggling}
          onTurnOn={() => void toggle(true)}
          onVersions={() => setVersions('1')}
          onDismiss={writes.dismissAfterPublish}
        />
      )}
      {editable && !mayPublish && !conflict && !pending && runs.waits && (
        <NoPublishNotice workflowId={doc.id} />
      )}
      <div className="relative flex min-h-0 flex-1">
        {showPalette && (
          <aside
            aria-label="Step palette"
            className="hidden w-52 shrink-0 overflow-y-auto border-e border-edge bg-panel md:block"
          >
            <Palette {...palette} onAdd={addStep} />
          </aside>
        )}
        <DesignerCanvas
          canvas={canvas}
          editable={editable}
          view={initial.view}
          openAt={openAt}
          flags={flags}
          displayEdges={displayEdges}
          testRun={testRun}
          leaveVia={leaveVia}
          panels={{
            showPalette,
            paletteShown,
            minimapShown,
            snapToGrid,
            locked,
            compactCards,
            layoutDir,
            lintCount: lintIssues.length,
            workflowSettingsOpen: detailsOpen && !selected,
            onAddStep: () => setPaletteOpen(true),
            onQuickAdd: () => setQuickAddOpen(true),
            onOutline: () => setOutlineModal('outline'),
            onLint: () => setOutlineModal('lint'),
            onWorkflowSettings: showWorkflow,
            onTogglePalette: () => setPaletteShown(!paletteShown),
            onToggleMinimap: () => setMinimapShown(!minimapShown),
            onToggleSnap: () => setSnapToGrid(!snapToGrid),
            onToggleLock: () => setLocked((v) => !v),
            onToggleCompact: () => setCompactCards(!compactCards),
            onToggleDirection: () => {
              const nextDir = layoutDir === 'LR' ? 'TB' : 'LR';
              setLayoutDir(nextDir);
              canvas.tidy(nextDir);
            },
            onShortcuts: () => setShortcutsOpen(true),
          }}
        />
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
                editable={editable && !locked}
                problem={problem?.nodeId === selected.id ? problem.message : undefined}
                exits={nextSteps}
                manualRecordType={manualRecordType}
                onManualRecordType={(entityType) => {
                  setTags(withRecordType(tags, entityType));
                  setDirty(true);
                }}
                onReplace={() => canvas.replaceStep(selected.id)}
                called={{ workflowId: doc.id, unsaved: dirty, saved }}
                onChange={(patch) => {
                  canvas.updateNode(selected.id, patch);
                  setProblem((p) => (p?.nodeId === selected.id ? null : p));
                }}
                onPointExit={(port, target) => canvas.pointNodeExit(selected.id, port, target)}
                onDuplicate={() => canvas.duplicateNode(selected.id)}
                onDelete={() => canvas.deleteNode(selected.id)}
                onClose={closeInspector}
              />
            ) : (
              <WorkflowPanel
                name={name}
                enabled={enabled}
                runs={runs}
                editable={editable && !conflict}
                toggling={writes.toggling}
                issues={issues}
                titleOf={(id) => {
                  const step = nodes.find((n) => n.id === id);
                  return step ? stepTitle(step) : '';
                }}
                onName={(next) => {
                  setName(next);
                  setDirty(true);
                }}
                onToggle={(next) => void toggle(next)}
                onSelectStep={focusStep}
                onWaitingVersion={pending ? () => setVersions('1') : undefined}
                onClose={() => setDetailsOpen(false)}
              />
            )}
          </PanelBoundary>
        </InspectorAside>
      </div>
      <Sheet open={paletteOpen} onClose={() => setPaletteOpen(false)} title="Add a step">
        <Palette
          {...palette}
          onAdd={(item) => {
            addStep(item);
            setPaletteOpen(false);
          }}
        />
      </Sheet>
      <QuickAddSheet
        open={quickAddOpen}
        hasTrigger={palette.hasTrigger}
        onPick={addStep}
        onClose={() => setQuickAddOpen(false)}
      />
      <DesignerOutlineSheet
        key={outlineModal ?? 'closed'}
        open={outlineModal !== null}
        nodes={nodes}
        issues={lintIssues}
        initialTab={outlineModal ?? 'outline'}
        onSelect={focusStep}
        onClose={() => setOutlineModal(null)}
      />
      <WorkflowImportSheet
        open={importOpen}
        busy={false}
        onImport={importOntoCanvas}
        onClose={() => setImportOpen(false)}
      />
      <ShortcutsSheet
        open={shortcutsOpen}
        editable={editable}
        onClose={() => setShortcutsOpen(false)}
      />
      <TestRunSheet
        key={`${subject}:${testing ? 1 : 0}`}
        open={testing}
        start={start}
        subject={subject}
        unsaved={dirty}
        busy={testRun.starting}
        onTest={(recordId) => void test(recordId)}
        onClose={() => setTesting(false)}
      />
      <RevisionsSheet
        open={versions === '1'}
        workflowId={doc.id}
        version={writes.version}
        editable={editable}
        mayPublish={mayPublish}
        runs={runs.detail}
        onClose={() => setVersions(null)}
        onReplaced={onReload}
        onApproved={decided}
        onSentBack={writes.sentBack}
      />
      {prompt}
    </ErpPage>
  );
}
