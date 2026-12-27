import { useCallback, useRef, useState, type RefObject } from 'react';
import { useReactFlow } from '@xyflow/react';
import { useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { broadcastAutomationChange, publishWorkflow } from '../lib/automationCatalog';
import { WorkflowGraphError } from '../lib/errors';
import { backendGraphToCanvas, canvasGraphToBackend } from '../lib/graph';
import { turnedOnWords } from '../lib/publication';
import type { BackendGraph, WorkflowNode } from '../lib/types';
import {
  errorMessage,
  isVersionConflict,
  PENDING_STATUS,
  rejectedIssues,
  sameVersion,
  saveWorkflow,
  setWorkflowEnabled,
  WORKFLOWS_KEY,
  type WorkflowDocument,
} from '../lib/workflowApi';
import { issueCount } from './canvasHelpers';
import type { useDesignerGraph } from './useDesignerGraph';
import { useReportedIssues } from './useReportedIssues';

const draftOf = ({ name, tags, nodes, edges }: WorkflowDocument): string =>
  JSON.stringify([name, tags, nodes, edges]);

/** Why a publish did not make the workflow run. */
export type AfterPublish = 'turned-off' | 'pending';

const withIssues = (words: string, count: number): string =>
  count > 0 ? `${words} ${issueCount(count)} attention.` : words;

/**
 * What the server knows of the open workflow and the writes that change it:
 * saving the draft, publishing it, and the switch. Each names the version it
 * replaces and waits for the one before it, so none is refused as a conflict
 * with another.
 */
export function useWorkflowWrites({
  doc,
  canvas,
  name,
  tags,
  viewRef,
  onIssues,
}: {
  readonly doc: WorkflowDocument;
  readonly canvas: ReturnType<typeof useDesignerGraph>;
  readonly name: string;
  readonly tags: readonly string[];
  /** The stored view of the canvas; a save replaces it with the one it stored. */
  readonly viewRef: RefObject<Record<string, unknown> | undefined>;
  /** The server refused the workflow without naming a step: show what it says. */
  readonly onIssues: () => void;
}) {
  const toast = useToast();
  const flow = useReactFlow<WorkflowNode>();
  const { graphRef, setNodes, setEdges, setDirty, dirty, focusStep } = canvas;
  const typedRef = useRef({ name, tags });
  typedRef.current = { name, tags };
  const [enabled, setEnabled] = useState(doc.enabled);
  const [version, setVersion] = useState(doc.updatedAt);
  const versionRef = useRef(doc.updatedAt);
  const storedRef = useRef(doc);
  const lastWrite = useRef<Promise<void> | null>(null);
  const { issues, report, tell } = useReportedIssues(doc.issues, graphRef);
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [toggling, setToggling] = useState(false);
  const [publishedNumber, setPublishedNumber] = useState(doc.publishedRevisionNumber);
  const [hasUnpublishedChanges, setHasUnpublishedChanges] = useState(doc.hasUnpublishedChanges);
  const [pendingRevisionId, setPendingRevisionId] = useState(doc.pendingRevisionId);
  const [afterPublish, setAfterPublish] = useState<AfterPublish | null>(null);
  const [conflict, setConflict] = useState(false);
  const [problem, setProblem] = useState<{ nodeId: string | undefined; message: string } | null>(
    null,
  );

  const afterLastWrite = useCallback(<T>(write: () => Promise<T>): Promise<T> => {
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

  const adopt = useCallback((next: string) => {
    versionRef.current = next;
    setVersion(next);
  }, []);

  /**
   * Takes over what a write answered about the workflow, and tells the open
   * screens; answers how many problems it has.
   */
  const adoptPublication = useCallback(
    (stored: WorkflowDocument): number => {
      storedRef.current = stored;
      adopt(stored.updatedAt);
      setPublishedNumber(stored.publishedRevisionNumber);
      setHasUnpublishedChanges(stored.hasUnpublishedChanges);
      setPendingRevisionId(stored.pendingRevisionId);
      setProblem(null);
      invalidateErpResources(WORKFLOWS_KEY);
      broadcastAutomationChange('workflow', doc.id);
      return report(stored.issues);
    },
    [adopt, doc.id, report],
  );

  /** A refused write: a conflict, or the steps the server's checks name. */
  const refused = useCallback(
    (err: unknown, fallback: string) => {
      if (isVersionConflict(err)) {
        setConflict(true);
        return;
      }
      const named = rejectedIssues(
        err,
        graphRef.current.nodes.find((n) => n.type === 'trigger')?.id,
      );
      if (!named) {
        toast.push(errorMessage(err, fallback), 'error');
        return;
      }
      report(named);
      const errors = named.filter((issue) => issue.severity === 'error');
      const first = errors.find((issue) => issue.nodeId);
      if (first?.nodeId) {
        const { message } = tell(first, graphRef.current.nodes);
        setProblem({ nodeId: first.nodeId, message });
        focusStep(first.nodeId);
      } else onIssues();
      toast.push(withIssues(fallback, errors.length || named.length), 'error');
    },
    [focusStep, graphRef, onIssues, report, tell, toast],
  );

  /** Saves the canvas; false when nothing was saved (a step to fix, a conflict, an error). */
  const save = useCallback(async (): Promise<boolean> => {
    const { nodes: current, edges: links } = graphRef.current;
    const typed = typedRef.current;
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
          name: typed.name.trim() || 'Untitled workflow',
          version: versionRef.current,
          ...(typed.tags === doc.tags ? {} : { tags: typed.tags }),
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
        typedRef.current.name === typed.name &&
        typedRef.current.tags === typed.tags &&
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
      const left = adoptPublication(saved);
      setEnabled(saved.enabled);
      if (settled) setDirty(false);
      toast.push(withIssues('Draft saved.', left), left > 0 ? 'warn' : 'success');
      return true;
    } catch (err) {
      refused(err, 'Could not save the workflow.');
      return false;
    } finally {
      setSaving(false);
    }
  }, [
    adoptPublication,
    afterLastWrite,
    doc.id,
    doc.tags,
    flow,
    focusStep,
    graphRef,
    refused,
    setDirty,
    setEdges,
    setNodes,
    toast,
    viewRef,
  ]);

  /** The version that waited for approval went back to whoever sent it; the draft stays as it is. */
  const sentBack = useCallback(() => {
    setPendingRevisionId('');
    setAfterPublish(null);
  }, []);

  /** Whether the stored draft is still the one this page knows. */
  const knowsDraft = useCallback(
    (stored: WorkflowDocument) => draftOf(stored) === draftOf(storedRef.current),
    [],
  );

  /** Takes over what a decision about that version made of the workflow. */
  const decided = useCallback(
    (stored: WorkflowDocument) => {
      // A write on its way answers the same.
      if (lastWrite.current) return;
      setEnabled(stored.enabled);
      setPublishedNumber(stored.publishedRevisionNumber);
      setHasUnpublishedChanges(stored.hasUnpublishedChanges);
      setPendingRevisionId(stored.pendingRevisionId);
      setAfterPublish(null);
      if (knowsDraft(stored)) adopt(stored.updatedAt);
      else if (!sameVersion(stored.updatedAt, versionRef.current)) setConflict(true);
    },
    [adopt, knowsDraft],
  );

  const toggle = useCallback(
    async (next: boolean) => {
      setToggling(true);
      try {
        const answer = await afterLastWrite(() =>
          setWorkflowEnabled(doc.id, next, versionRef.current),
        );
        setEnabled(answer.enabled);
        if (answer.enabled) setAfterPublish((after) => (after === 'turned-off' ? null : after));
        if (answer.updatedAt) adopt(answer.updatedAt);
        const left = next ? report(answer.issues.length > 0 ? answer.issues : undefined) : 0;
        invalidateErpResources(WORKFLOWS_KEY);
        broadcastAutomationChange('workflow', doc.id);
        const words = next
          ? turnedOnWords({
              version: publishedNumber,
              changed: hasUnpublishedChanges,
              unsaved: dirty,
            })
          : 'The workflow is off. Nothing starts it.';
        toast.push(withIssues(words, left), left > 0 ? 'warn' : 'success');
      } catch (err) {
        if (isVersionConflict(err)) setConflict(true);
        else toast.push(errorMessage(err, 'Could not switch the workflow.'), 'error');
      } finally {
        setToggling(false);
      }
    },
    [adopt, afterLastWrite, dirty, doc.id, hasUnpublishedChanges, publishedNumber, report, toast],
  );

  const publish = useCallback(async () => {
    if (conflict || publishing) return;
    setPublishing(true);
    try {
      if (dirty && !(await save())) return;
      const outcome = await afterLastWrite(() => publishWorkflow(doc.id, versionRef.current));
      const { workflow } = outcome;
      const left = adoptPublication(workflow);
      setEnabled(workflow.enabled);
      if (outcome.revisionStatus === PENDING_STATUS) {
        setAfterPublish('pending');
        return;
      }
      const number = outcome.revisionNumber ?? workflow.publishedRevisionNumber;
      setAfterPublish(workflow.enabled ? null : 'turned-off');
      if (workflow.enabled)
        toast.push(
          withIssues(`Version ${number} is published. Runs use it from now on.`, left),
          left > 0 ? 'warn' : 'success',
        );
    } catch (err) {
      refused(err, 'Could not publish the workflow.');
    } finally {
      setPublishing(false);
    }
  }, [adoptPublication, afterLastWrite, conflict, dirty, doc.id, publishing, refused, save, toast]);

  return {
    enabled,
    version,
    issues,
    saving,
    publishing,
    toggling,
    publishedNumber,
    hasUnpublishedChanges,
    pendingRevisionId,
    afterPublish,
    dismissAfterPublish: useCallback(() => setAfterPublish(null), []),
    conflict,
    problem,
    setProblem,
    save,
    toggle,
    publish,
    sentBack,
    knowsDraft,
    decided,
  } as const;
}
