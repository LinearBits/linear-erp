import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { backendNodeToCanvas } from './graph';
import type { BackendNode, WorkflowNodeData, WorkflowNodeKind } from './types';
import { objects, record, strings, text } from './value';
import { parseWorkflowDocument, tenantPath, type WorkflowDocument } from './workflowApi';

/**
 * Workflow templates (`GET /canvas/templates`): the built-in gallery, the
 * platform and workspace starters (`platform-wf:` / `tenant-wf:` ids) and the
 * company's saved templates, each with its graph. Using one
 * (`POST /canvas/templates/{id}/instantiate`) creates a workflow, switched off.
 */

export type TemplateSource = 'builtin' | 'platform' | 'workspace' | 'company';

export const TEMPLATE_SOURCE_LABELS: Readonly<Record<TemplateSource, string>> = {
  builtin: 'Built in',
  platform: 'LinearBits library',
  workspace: 'Workspace',
  company: 'Your company',
};

interface TemplateStep {
  readonly id: string;
  readonly title: string;
  readonly kind: WorkflowNodeKind;
  readonly data: WorkflowNodeData;
}

export interface WorkflowTemplate {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly tags: readonly string[];
  /** The stored trigger column (`manual`, `scheduled`, an event name), or empty. */
  readonly trigger: string;
  readonly source: TemplateSource;
  /** Every executable step, trigger first, in stored order. */
  readonly steps: readonly TemplateStep[];
}

function sourceOf(row: Record<string, unknown>, id: string): TemplateSource {
  if (row['builtin'] === true) return 'builtin';
  if (id.startsWith('platform-wf:')) return 'platform';
  if (id.startsWith('tenant-wf:')) return 'workspace';
  return 'company';
}

function stepOf(node: BackendNode): TemplateStep | null {
  if (!text(node.id) || !text(node.type)) return null;
  try {
    const canvas = backendNodeToCanvas({ ...node, position: node.position ?? { x: 0, y: 0 } });
    const kind = canvas.type ?? 'logic';
    if (kind === 'note') return null;
    return { id: canvas.id, title: canvas.data.title, kind, data: canvas.data };
  } catch {
    return null;
  }
}

/** Tags that only route the gallery (`from-template:…`, `entity:…`) are not shown. */
function displayTags(value: unknown): string[] {
  return strings(value)
    .map((tag) => tag.trim())
    .filter((tag) => !tag.includes(':'));
}

export function parseTemplate(value: unknown): WorkflowTemplate | null {
  const row = record(value);
  const id = text(row['id']).trim();
  if (!id) return null;
  const steps = objects<BackendNode>(row['nodes'])
    .map(stepOf)
    .filter((step): step is TemplateStep => step !== null);
  steps.sort((a, b) => Number(b.kind === 'trigger') - Number(a.kind === 'trigger'));
  return {
    id,
    name: text(row['name']).trim() || 'Untitled template',
    description: text(row['description']).trim(),
    tags: displayTags(row['tags']),
    trigger: text(row['trigger']).trim(),
    source: sourceOf(row, id),
    steps,
  };
}

const SOURCE_RANK: Readonly<Record<TemplateSource, number>> = {
  company: 0,
  workspace: 1,
  platform: 2,
  builtin: 3,
};

/** Templates as the gallery lists them: the company's own first, then by name. */
export function parseTemplates(payload: unknown): WorkflowTemplate[] {
  return objects<unknown>(record(payload)['templates'])
    .map(parseTemplate)
    .filter((template): template is WorkflowTemplate => template !== null)
    .sort(
      (a, b) =>
        SOURCE_RANK[a.source] - SOURCE_RANK[b.source] ||
        a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }),
    );
}

export type TemplateFilter = 'all' | 'builtin' | 'library' | 'own';

/** Search over name, description and tags, narrowed to built-in, the LinearBits library, or the organization's own. */
export function filterTemplates(
  templates: readonly WorkflowTemplate[],
  query: string,
  filter: TemplateFilter,
): WorkflowTemplate[] {
  const needle = query.trim().toLowerCase();
  return templates.filter((template) => {
    if (filter === 'builtin' && template.source !== 'builtin') return false;
    if (filter === 'library' && template.source !== 'platform') return false;
    if (filter === 'own' && (template.source === 'builtin' || template.source === 'platform'))
      return false;
    if (!needle) return true;
    return [template.name, template.description, ...template.tags]
      .join(' ')
      .toLowerCase()
      .includes(needle);
  });
}

export const TEMPLATES_KEY = 'workflow:templates';

/** Template ids keep their `platform-wf:` prefix readable, as the API routes them. */
const templatePath = (id: string) =>
  tenantPath(`/canvas/templates/${encodeURIComponent(id).replace(/%3A/gi, ':')}`);

export async function listTemplates(signal?: AbortSignal): Promise<WorkflowTemplate[]> {
  return parseTemplates(unwrapData(await erpRequest(tenantPath('/canvas/templates'), { signal })));
}

/** A new workflow from the template, switched off, named after it unless `name` is given. */
export async function instantiateTemplate(id: string, name?: string): Promise<WorkflowDocument> {
  const trimmed = name?.trim() ?? '';
  return parseWorkflowDocument(
    unwrapData(
      await erpRequest(`${templatePath(id)}/instantiate`, {
        method: 'POST',
        body: trimmed ? { name: trimmed } : {},
      }),
    ),
  );
}
