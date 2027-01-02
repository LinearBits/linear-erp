import type { BackendEdge, BackendGraph, BackendNode } from './types';
import type { WorkflowDocument } from './workflowApi';

export interface PortableWorkflow {
  readonly version: 1;
  readonly name: string;
  readonly tags: readonly string[];
  readonly nodes: readonly BackendNode[];
  readonly edges: readonly BackendEdge[];
  readonly view?: Readonly<Record<string, unknown>> | undefined;
}

export function workflowToPortable(doc: WorkflowDocument): PortableWorkflow {
  return {
    version: 1,
    name: doc.name,
    tags: [...doc.tags],
    nodes: [...doc.nodes],
    edges: [...doc.edges],
    ...(doc.view ? { view: doc.view } : {}),
  };
}

export function downloadJson(filename: string, data: unknown): void {
  const blob = new Blob([JSON.stringify(data, null, 2)], {
    type: 'application/json;charset=utf-8',
  });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.click();
  URL.revokeObjectURL(url);
}

/** Validates pasted/uploaded workflow JSON (supports single export or `{ workflows: [...] }`). */
export function parsePortableWorkflows(raw: string): {
  readonly items: readonly PortableWorkflow[];
  readonly error: string | null;
} {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return { items: [], error: 'That text is not valid JSON.' };
  }
  const list = Array.isArray(parsed)
    ? parsed
    : parsed &&
        typeof parsed === 'object' &&
        Array.isArray((parsed as { workflows?: unknown }).workflows)
      ? (parsed as { workflows: unknown[] }).workflows
      : [parsed];
  const items: PortableWorkflow[] = [];
  for (const entry of list) {
    if (!entry || typeof entry !== 'object') {
      return { items: [], error: 'Each workflow entry must be a JSON object.' };
    }
    const obj = entry as Record<string, unknown>;
    const name = typeof obj['name'] === 'string' && obj['name'].trim() ? obj['name'].trim() : '';
    const nodes = Array.isArray(obj['nodes']) ? (obj['nodes'] as BackendNode[]) : null;
    const edges = Array.isArray(obj['edges']) ? (obj['edges'] as BackendEdge[]) : [];
    if (!name) return { items: [], error: 'Every workflow JSON must include a non-empty "name".' };
    if (!nodes) return { items: [], error: `Workflow "${name}" is missing a "nodes" array.` };
    const tags = Array.isArray(obj['tags'])
      ? obj['tags'].filter((t): t is string => typeof t === 'string')
      : [];
    const view =
      obj['view'] && typeof obj['view'] === 'object' && !Array.isArray(obj['view'])
        ? (obj['view'] as Record<string, unknown>)
        : undefined;
    items.push({ version: 1, name, tags, nodes, edges, ...(view ? { view } : {}) });
  }
  if (items.length === 0) return { items: [], error: 'No workflows found in that JSON.' };
  return { items, error: null };
}

export function portableGraph(item: PortableWorkflow): BackendGraph {
  return {
    nodes: [...item.nodes],
    edges: [...item.edges],
    ...(item.view ? { view: item.view } : {}),
  };
}

export const slugFilename = (name: string): string =>
  `${
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '') || 'workflow'
  }.json`;
