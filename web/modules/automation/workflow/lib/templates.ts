import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { matchTerms } from '@erp/kit/termSearch';
import { backendNodeToCanvas } from './graph';
import { exitsOf, SCHEDULED_TRIGGER } from './stepKinds';
import {
  parseSettingTexts,
  parseTemplateSettings,
  type SettingTexts,
  type TemplateSetting,
} from './templateSettings';
import type {
  BackendEdge,
  BackendGraph,
  BackendNode,
  WorkflowNodeData,
  WorkflowNodeKind,
} from './types';
import { objects, record, strings, text } from './value';
import { parseWorkflowDocument, tenantPath, type WorkflowDocument } from './workflowApi';

/**
 * Workflow templates (`GET /canvas/templates`): the built-in gallery, the
 * platform and workspace starters (`platform-wf:` / `tenant-wf:` ids) and the
 * company's saved templates, each with its graph. Using one
 * (`POST /canvas/templates/{id}/instantiate`) creates a workflow, switched off.
 * A company's own are written with POST, PUT and DELETE on the same path.
 */

export type TemplateSource = 'builtin' | 'platform' | 'workspace' | 'company';

export const TEMPLATE_SOURCE_LABELS: Readonly<Record<TemplateSource, string>> = {
  builtin: 'Built in',
  platform: 'LinearBits library',
  workspace: 'Workspace',
  company: 'Your company',
};

export interface TemplateStep {
  readonly id: string;
  readonly title: string;
  readonly kind: WorkflowNodeKind;
  readonly data: WorkflowNodeData;
  /** The one exit that leads to it ("Yes" of a condition); none where it simply follows a step. */
  readonly exit?: { readonly of: string; readonly title: string; readonly label: string };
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
  /** The values to choose before it is used (built-in templates). */
  readonly settings: readonly TemplateSetting[];
  readonly settingTexts: SettingTexts;
  /** The record as the server keeps it: a rename sends the whole template back. */
  readonly stored: StoredTemplate;
}

export interface StoredTemplate extends BackendGraph {
  readonly icon: string;
  readonly tags: readonly string[];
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

/** The steps with the exit each follows. One that several ways lead to follows none of them. */
function withExits(steps: readonly TemplateStep[], edges: readonly BackendEdge[]): TemplateStep[] {
  const byId = new Map(steps.map((step) => [step.id, step]));
  return steps.map((step) => {
    const [edge, ...others] = edges.filter((e) => text(e.target) === step.id);
    const from = edge && others.length === 0 ? byId.get(text(edge.source)) : undefined;
    const port =
      from && exitsOf(from.kind, from.data).ports.find((p) => p.id === text(edge?.sourceOutput));
    return from && port
      ? { ...step, exit: { of: from.id, title: from.title, label: port.label } }
      : step;
  });
}

/** When a step runs, said before its name in a list: a step elsewhere in the list is named. */
export function exitWords(step: TemplateStep, before: TemplateStep | undefined): string {
  const { exit } = step;
  if (!exit) return '';
  return before?.id === exit.of
    ? `When “${exit.label}”: `
    : `When “${exit.label}” at “${exit.title}”: `;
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
    steps: withExits(steps, objects<BackendEdge>(row['edges'])),
    settings: parseTemplateSettings(row['settings']),
    settingTexts: parseSettingTexts(row['settingTexts']),
    stored: storedOf(row),
  };
}

function storedOf(row: Record<string, unknown>): StoredTemplate {
  const view = record(row['view']);
  return {
    icon: text(row['icon']),
    tags: strings(row['tags']),
    nodes: objects<BackendNode>(row['nodes']),
    edges: objects<BackendEdge>(row['edges']),
    ...(Object.keys(view).length > 0 ? { view } : {}),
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

/** The parts of a business the gallery sorts templates by, and the tags that belong to each. */
const AREAS: readonly {
  readonly value: string;
  readonly label: string;
  readonly tags: readonly string[];
}[] = [
  { value: 'sales', label: 'Sales', tags: ['sales', 'b2b', 'promotions', 'subscriptions'] },
  { value: 'till', label: 'Till', tags: ['pos', 'giftcards'] },
  { value: 'customers', label: 'Customers', tags: ['customers', 'loyalty'] },
  { value: 'returns', label: 'Returns', tags: ['returns', 'rma'] },
  { value: 'stock', label: 'Stock', tags: ['stock', 'inventory', 'catalog'] },
  { value: 'purchasing', label: 'Purchasing', tags: ['purchasing', 'vendors'] },
  { value: 'finance', label: 'Finance', tags: ['finance', 'budgeting'] },
  { value: 'people', label: 'People', tags: ['people', 'hr', 'payroll'] },
  { value: 'support', label: 'Support and tasks', tags: ['support', 'tickets', 'tasks', 'auth'] },
];

export const TEMPLATE_AREAS: readonly { readonly value: string; readonly label: string }[] =
  AREAS.map(({ value, label }) => ({ value, label }));

export function templateAreas(template: Pick<WorkflowTemplate, 'tags'>): string[] {
  return AREAS.filter((area) => area.tags.some((tag) => template.tags.includes(tag))).map(
    (area) => area.value,
  );
}

export const areaLabel = (value: string) =>
  AREAS.find((area) => area.value === value)?.label ?? value;

export type TemplateFilter = 'all' | 'builtin' | 'library' | 'own' | 'starred';

/**
 * Search over name, description and tags, narrowed to built-in, the LinearBits
 * library, the organization's own, or the starred ones, and to one area.
 * Starred templates come first.
 */
export function filterTemplates(
  templates: readonly WorkflowTemplate[],
  query: string,
  filter: TemplateFilter,
  { area = '', stars }: { area?: string; stars?: ReadonlySet<string> } = {},
): WorkflowTemplate[] {
  const matches = matchTerms(query);
  const shown = templates.filter((template) => {
    if (filter === 'starred' && !stars?.has(template.id)) return false;
    if (area && !templateAreas(template).includes(area)) return false;
    if (filter === 'builtin' && template.source !== 'builtin') return false;
    if (filter === 'library' && template.source !== 'platform') return false;
    if (filter === 'own' && (template.source === 'builtin' || template.source === 'platform'))
      return false;
    return matches(template.name, template.description, ...template.tags);
  });
  if (!stars) return shown;
  return [
    ...shown.filter((template) => stars.has(template.id)),
    ...shown.filter((template) => !stars.has(template.id)),
  ];
}
export const TEMPLATES_KEY = 'workflow:templates';

/** Template ids keep their `platform-wf:` prefix readable, as the API routes them. */
const templatePath = (id: string) =>
  tenantPath(`/canvas/templates/${encodeURIComponent(id).replace(/%3A/gi, ':')}`);

export async function listTemplates(signal?: AbortSignal): Promise<WorkflowTemplate[]> {
  return parseTemplates(unwrapData(await erpRequest(tenantPath('/canvas/templates'), { signal })));
}

/**
 * A new workflow from the template, switched off, named after it unless `name`
 * is given. `settings` holds the values chosen for a built-in template.
 */
export async function instantiateTemplate(
  id: string,
  name?: string,
  settings?: Readonly<Record<string, string>>,
): Promise<WorkflowDocument> {
  const trimmed = name?.trim() ?? '';
  return parseWorkflowDocument(
    unwrapData(
      await erpRequest(`${templatePath(id)}/instantiate`, {
        method: 'POST',
        body: {
          ...(trimmed ? { name: trimmed } : {}),
          ...(settings && Object.keys(settings).length > 0 ? { settings } : {}),
        },
      }),
    ),
  );
}

export interface TemplateDetails {
  readonly name: string;
  readonly description: string;
  /** One of `TEMPLATE_AREAS`, or empty. */
  readonly area: string;
}

const detailsBody = (details: TemplateDetails) => ({
  name: details.name.trim(),
  description: details.description.trim(),
});

const areaTags = (area: string) => (area ? [area] : []);

/** Keeps a workflow's steps as a template the whole company can start from. */
export async function saveAsTemplate(details: TemplateDetails, graph: BackendGraph): Promise<void> {
  await erpRequest(tenantPath('/canvas/templates'), {
    method: 'POST',
    body: {
      ...detailsBody(details),
      tags: areaTags(details.area),
      trigger: graph.nodes.some((node) => node.type === SCHEDULED_TRIGGER) ? 'scheduled' : 'manual',
      nodes: graph.nodes,
      edges: graph.edges,
      ...(graph.view ? { view: graph.view } : {}),
    },
  });
}

/** A saved template's new name, description and area; its steps go back unchanged. */
export async function updateTemplate(
  template: WorkflowTemplate,
  details: TemplateDetails,
): Promise<void> {
  const { icon, tags, nodes, edges, view } = template.stored;
  const areaTagNames = new Set(AREAS.flatMap((area) => [area.value, ...area.tags]));
  const sameArea = (templateAreas(template)[0] ?? '') === details.area;
  await erpRequest(templatePath(template.id), {
    method: 'PUT',
    body: {
      ...detailsBody(details),
      icon,
      tags: sameArea
        ? tags
        : [...tags.filter((tag) => !areaTagNames.has(tag)), ...areaTags(details.area)],
      trigger: template.trigger,
      nodes,
      edges,
      ...(view ? { view } : {}),
    },
  });
}

export async function deleteTemplate(id: string): Promise<void> {
  await erpRequest(templatePath(id), { method: 'DELETE' });
}
