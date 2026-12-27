import { requireFinished, type EmittedInput } from './actionInputs';
import { DEFAULT_ACTION_ID, defaultActionParams, getAction } from './actions';
import { NO_CONDITION } from './conditions';
import { WorkflowGraphError } from './errors';
import {
  decodeCandidates,
  encode,
  isRecord,
  isWritable,
  sameValue,
  str,
  type Encoded,
} from './stepCodec';
import {
  DEFAULT_BRANCH_SELECTOR,
  exitsOf,
  FAILABLE_KINDS,
  MANUAL_EVENT,
  metadataWithRunSettings,
  runSettingsFromMetadata,
  TRIGGER_TYPES,
} from './stepKinds';
import type {
  BackendEdge,
  BackendGraph,
  BackendNode,
  BackendParameter,
  BranchCase,
  StoredNode,
  WorkflowEdge,
  WorkflowGraph,
  WorkflowNode,
  WorkflowNodeData,
  WorkflowNodeKind,
} from './types';

/**
 * The workflow graph as the ERP API stores it ⇄ the steps the designer edits
 * (ported from linear-erp `studio/lib/studio-backend-mapping.ts`).
 *
 * Load: a step keeps the node it was read from (`data.backend`) and gets the
 * editor of its executor type; a type without an editor here becomes a
 * read-only `logic` card. Save: an untouched step is written back exactly as
 * read; an edited one changes only the inputs its editor changed, and keeps
 * ports, credential, run settings and other writers' data keys.
 */

// ── Load ────────────────────────────────────────────────────────────────────

/** `data` keys the designer writes itself; every other key belongs to another writer. */
const OWN_DATA_KEYS: ReadonlySet<string> = new Set(['title', '_studioKind', 'actionType', 'cases']);

/** Inputs by name; null when one is unnamed or repeated. */
function inputsByName(inputs: readonly BackendParameter[]): Record<string, unknown> | null {
  const byName: Record<string, unknown> = Object.create(null) as Record<string, unknown>;
  for (const item of inputs) {
    if (
      !isRecord(item) ||
      typeof item.name !== 'string' ||
      !item.name.trim() ||
      Object.hasOwn(byName, item.name)
    )
      return null;
    byName[item.name] = item.value;
  }
  return byName;
}

/** The node without id and position; fields the API sends empty are left out. */
function storedFields(node: BackendNode, type: string): StoredNode {
  const fields: StoredNode = { type };
  for (const key of ['name', 'description', 'icon', 'credentialId'] as const) {
    const value = str(node[key]);
    if (value) fields[key] = value;
  }
  if (Array.isArray(node.inputs) && node.inputs.length > 0) fields.inputs = node.inputs;
  if (Array.isArray(node.outputs) && node.outputs.length > 0) fields.outputs = node.outputs;
  if (isRecord(node.metadata) && Object.keys(node.metadata).length > 0)
    fields.metadata = node.metadata;
  if (isRecord(node.data) && Object.keys(node.data).length > 0) fields.data = node.data;
  return fields;
}

function finite(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

export function backendNodeToCanvas(node: BackendNode): WorkflowNode {
  const type = str(node.type).trim();
  if (!type) throw new WorkflowGraphError(`Step ${str(node.id) || '<unknown>'} has no type`);
  const stored = storedFields(node, type);
  const data = stored.data ?? {};
  const inputs = inputsByName(stored.inputs ?? []);
  const effectiveInputs =
    inputs &&
    type === 'decision-table' &&
    !inputs['tableId'] &&
    typeof stored.metadata?.['tableId'] === 'string' &&
    stored.metadata['tableId'].trim()
      ? { ...inputs, tableId: stored.metadata['tableId'].trim() }
      : inputs;
  const candidate = effectiveInputs ? decodeCandidates(type, effectiveInputs, data) : null;
  const decoded = candidate && isWritable(candidate) ? candidate : null;
  const position: Record<string, unknown> = isRecord(node.position) ? node.position : {};
  return {
    id: node.id,
    type: decoded?.kind ?? 'logic',
    position: { x: finite(position['x']), y: finite(position['y']) },
    data: {
      title: str(data['title']).trim() || str(node.name).trim(),
      ...(decoded ? decoded.state : { backendType: type }),
      ...(decoded && FAILABLE_KINDS.has(decoded.kind)
        ? runSettingsFromMetadata(stored.metadata)
        : {}),
      backend: stored,
    },
  };
}

// ── Save ────────────────────────────────────────────────────────────────────

function settingsOf(data: WorkflowNodeData): WorkflowNodeData {
  return { ...data, backend: undefined };
}

/**
 * Inputs of an edited step: an input the edit did not change keeps its loaded
 * form, a changed one takes the new value, an emptied one is dropped, and
 * inputs the editor does not know stay. Inputs that say one thing together
 * (`replaces`) are kept together or written anew together.
 */
function mergeInputs(
  loaded: readonly BackendParameter[],
  { inputs: written, replaces = [] }: Encoded,
  writtenForLoaded: readonly EmittedInput[],
): BackendParameter[] {
  const now = new Map(written.map((item) => [item.name, item]));
  const before = new Map(writtenForLoaded.map((item) => [item.name, item]));
  const unchanged = (name: string) =>
    now.has(name) === before.has(name) && sameValue(now.get(name)?.value, before.get(name)?.value);
  const together = new Set(replaces);
  const keptTogether = replaces.every(unchanged);
  const merged: BackendParameter[] = [];
  const settled = new Set<string>(keptTogether ? replaces : []);
  for (const original of loaded) {
    const { name } = original;
    settled.add(name);
    const current = now.get(name);
    if (together.has(name) ? keptTogether : unchanged(name)) merged.push(original);
    else if (current)
      merged.push({ ...original, type: original.type || current.type, value: current.value });
  }
  for (const item of written) if (!settled.has(item.name)) merged.push({ ...item });
  return merged;
}

function storedData(node: WorkflowNode, encoded: Encoded): Record<string, unknown> {
  const foreign = Object.fromEntries(
    Object.entries(node.data.backend?.data ?? {}).filter(([key]) => !OWN_DATA_KEYS.has(key)),
  );
  return {
    ...foreign,
    ...(node.type === 'logic' ? {} : { _studioKind: node.type }),
    ...encoded.data,
  };
}

function encodeEdited(node: WorkflowNode, pristine?: WorkflowNode): BackendNode {
  const encoded = encode(node);
  const action = node.type === 'action' ? getAction(node.data.actionType) : undefined;
  if (action) requireFinished(action, node.data.params ?? {});
  const loaded = node.data.backend;
  // Changing what a step does starts a new node: nothing of the old type applies.
  const kept = loaded && loaded.type === encoded.type ? loaded : undefined;
  const inputs =
    kept && pristine
      ? mergeInputs(kept.inputs ?? [], encoded, encode(pristine).inputs)
      : encoded.inputs.map((item) => ({ ...item }));
  const name = node.data.title.trim();
  const data = storedData(node, encoded);
  const metadata = FAILABLE_KINDS.has(node.type as WorkflowNodeKind)
    ? metadataWithRunSettings(kept?.metadata, node.data)
    : kept?.metadata;
  return {
    id: node.id,
    ...(name ? { name } : {}),
    type: encoded.type,
    ...(kept?.description ? { description: kept.description } : {}),
    ...(kept?.icon ? { icon: kept.icon } : {}),
    position: node.position,
    ...(inputs.length > 0 ? { inputs } : {}),
    ...(kept?.outputs?.length ? { outputs: kept.outputs } : {}),
    ...(kept?.credentialId ? { credentialId: kept.credentialId } : {}),
    ...(metadata ? { metadata } : {}),
    ...(Object.keys(data).length > 0 ? { data } : {}),
  };
}

/** A step as the node the API stores. Throws WorkflowGraphError naming the step. */
export function canvasNodeToBackend(node: WorkflowNode): BackendNode {
  try {
    const loaded = node.data.backend;
    if (!loaded) return encodeEdited(node);
    const pristine = backendNodeToCanvas({ ...loaded, id: node.id, position: node.position });
    const untouched =
      pristine.type === node.type && sameValue(settingsOf(pristine.data), settingsOf(node.data));
    return untouched
      ? { ...loaded, id: node.id, position: node.position }
      : encodeEdited(node, pristine);
  } catch (err) {
    throw err instanceof WorkflowGraphError && !err.nodeId ? err.forNode(node.id) : err;
  }
}

// ── Edges ───────────────────────────────────────────────────────────────────

const NAMED_SOURCE_KINDS: ReadonlySet<string> = new Set(['condition', 'branch']);

/**
 * Only steps that draw a named port keep it as the edge's handle; any other
 * port rides along in `data` so the edge stays attached and is written back.
 */
function backendEdgeToCanvas(edge: BackendEdge, source?: WorkflowNode): WorkflowEdge {
  const sourcePort = str(edge.sourceOutput);
  const targetPort = str(edge.targetInput);
  const keepHandle =
    Boolean(sourcePort) &&
    (!source ||
      NAMED_SOURCE_KINDS.has(String(source.type)) ||
      exitsOf(source.type as WorkflowNodeKind, source.data).ports.some((p) => p.id === sourcePort));
  const ports = {
    ...(sourcePort && !keepHandle ? { sourceOutput: sourcePort } : {}),
    ...(targetPort ? { targetInput: targetPort } : {}),
  };
  const label = str(edge.label).trim();
  return {
    id:
      str(edge.id).trim() ||
      `${edge.source}:${sourcePort || 'out'}->${edge.target}:${targetPort || 'in'}`,
    source: edge.source,
    target: edge.target,
    type: 'workflow',
    sourceHandle: keepHandle ? sourcePort : null,
    targetHandle: null,
    ...(Object.keys(ports).length > 0 ? { data: ports } : {}),
    ...(label ? { label } : {}),
  };
}

function canvasEdgeToBackend(edge: WorkflowEdge): BackendEdge & { id: string } {
  const label = typeof edge.label === 'string' ? edge.label.trim() : '';
  return {
    id: edge.id,
    source: edge.source,
    target: edge.target,
    sourceOutput: edge.sourceHandle || str(edge.data?.sourceOutput),
    targetInput: edge.targetHandle || str(edge.data?.targetInput),
    ...(label ? { label } : {}),
  };
}

// ── Sticky notes (kept in the view, never executed) ─────────────────────────

function annotationsToNotes(value: unknown): WorkflowNode[] {
  if (!Array.isArray(value)) return [];
  return (value as unknown[]).flatMap((item): WorkflowNode[] => {
    if (!isRecord(item) || item['kind'] !== 'note' || typeof item['id'] !== 'string' || !item['id'])
      return [];
    const position: Record<string, unknown> = isRecord(item['position']) ? item['position'] : {};
    return [
      {
        id: item['id'],
        type: 'note',
        position: { x: finite(position['x']), y: finite(position['y']) },
        data: {
          title: '',
          text: str(item['text']),
          ...(typeof item['tone'] === 'string' ? { tone: item['tone'] } : {}),
        },
      },
    ];
  });
}

function noteToAnnotation(node: WorkflowNode): Record<string, unknown> {
  return {
    id: node.id,
    kind: 'note',
    position: { x: Math.round(node.position.x), y: Math.round(node.position.y) },
    text: str(node.data.text),
    ...(node.data.tone ? { tone: node.data.tone } : {}),
  };
}

// ── Graph ───────────────────────────────────────────────────────────────────

export function backendGraphToCanvas(graph: Partial<BackendGraph>): WorkflowGraph {
  const steps = (graph.nodes ?? []).map(backendNodeToCanvas);
  const byId = new Map(steps.map((node) => [node.id, node]));
  const view = isRecord(graph.view) ? graph.view : undefined;
  return {
    nodes: [...steps, ...annotationsToNotes(view?.['annotations'])],
    edges: (graph.edges ?? []).map((edge) => backendEdgeToCanvas(edge, byId.get(edge.source))),
    ...(view ? { view } : {}),
  };
}

export function canvasGraphToBackend(graph: WorkflowGraph): BackendGraph {
  const steps = graph.nodes.filter((node) => node.type !== 'note');
  const notes = graph.nodes.filter((node) => node.type === 'note');
  const nodes = steps.map(canvasNodeToBackend);
  if (nodes.filter((node) => TRIGGER_TYPES.has(node.type)).length > 1) {
    throw new WorkflowGraphError('A workflow can have only one start');
  }
  return {
    nodes,
    edges: graph.edges.map(canvasEdgeToBackend),
    // The view always carries the notes, so removing the last one is saved too.
    view: { ...graph.view, annotations: notes.map(noteToAnnotation) },
  };
}

// ── New steps ───────────────────────────────────────────────────────────────

export const KIND_TITLES: Readonly<Record<WorkflowNodeKind, string>> = {
  trigger: 'Start',
  condition: 'Condition',
  branch: 'Branch',
  action: 'Action',
  output: 'Output',
  delay: 'Delay',
  script: 'Script',
  logic: 'Logic step',
  note: 'Note',
};

const DEFAULT_DATA: Readonly<Record<WorkflowNodeKind, () => Partial<WorkflowNodeData>>> = {
  trigger: () => ({ event: MANUAL_EVENT }),
  condition: () => ({ conditions: NO_CONDITION }),
  branch: () => ({
    selector: DEFAULT_BRANCH_SELECTOR,
    cases: [{ id: 'case_1', label: '', match: '' }],
  }),
  action: () => {
    const action = getAction(DEFAULT_ACTION_ID);
    return { actionType: DEFAULT_ACTION_ID, params: action ? defaultActionParams(action) : {} };
  },
  output: () => ({ result: '' }),
  delay: () => ({ delayAmount: 1, delayUnit: 'm' }),
  script: () => ({ scriptLanguage: 'js', scriptCode: '' }),
  logic: () => ({ backendType: 'decision-table' }),
  note: () => ({ text: '' }),
};

export function createWorkflowNode(
  kind: WorkflowNodeKind,
  position: { x: number; y: number },
  overrides: Partial<WorkflowNodeData> = {},
): WorkflowNode {
  return {
    id: `${kind}_${crypto.randomUUID()}`,
    type: kind,
    position,
    data: {
      title: kind === 'note' ? '' : KIND_TITLES[kind],
      ...DEFAULT_DATA[kind](),
      ...overrides,
    },
  };
}

export function nextCaseId(cases: readonly BranchCase[]): string {
  const max = cases.reduce((n, c) => Math.max(n, Number(c.id.slice(5)) || 0), 0);
  return `case_${max + 1}`;
}
