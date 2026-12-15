import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { erpModulePath } from '@erp/erpPaths';
import { fetchPublicSharedWorkflow } from '@erp/platform/publicApi';
import { backendNodeToCanvas } from './graph';
import type { BackendNode, WorkflowNodeData, WorkflowNodeKind } from './types';
import { objects, record, text } from './value';
import { tenantPath } from './workflowApi';

/**
 * Workflow sharing (linear-erp WorkflowShare / SharingHost; backend
 * `canvas_sharing_service.go`): who may see a workflow (private, the team,
 * or public), named collaborators as editors or viewers, and a read-only
 * share link — open only while the workflow is public, optionally expiring.
 * `GET /api/v1/public/workflow/share/{token}` reads a shared workflow.
 */

export const SHARE_VISIBILITIES = [
  { value: 'private', label: 'Only people added' },
  { value: 'team', label: 'Everyone in the company' },
  { value: 'public', label: 'Anyone with the link' },
] as const;

export type ShareVisibility = (typeof SHARE_VISIBILITIES)[number]['value'];
export type ShareRole = 'editor' | 'viewer';

interface ShareMember {
  readonly userId: string;
  readonly name: string;
  readonly email: string;
  readonly role: string;
  readonly addedAt: string;
}

export interface ShareSettings {
  readonly visibility: ShareVisibility;
  readonly members: readonly ShareMember[];
  readonly linkEnabled: boolean;
  /** The token, given only to editors while the link is on. */
  readonly token: string;
  /** RFC 3339, or '' for a link without a deadline. */
  readonly linkExpiresAt: string;
}

function isVisibility(value: string): value is ShareVisibility {
  return SHARE_VISIBILITIES.some((v) => v.value === value);
}

export function parseShareSettings(value: unknown): ShareSettings {
  const row = record(value);
  const visibility = text(row['visibility']).toLowerCase();
  return {
    visibility: isVisibility(visibility) ? visibility : 'team',
    members: objects<Record<string, unknown>>(row['members'])
      .map((m) => ({
        userId: text(m['userId']),
        name: text(m['name']) || text(m['email']),
        email: text(m['email']),
        role: text(m['role']).toLowerCase(),
        addedAt: text(m['addedAt']),
      }))
      .filter((m) => m.userId),
    linkEnabled: row['linkEnabled'] === true,
    token: text(row['shareLink']),
    linkExpiresAt: text(row['linkExpiresAt']),
  };
}

/** The link a recipient opens: the shared view inside LinearBits. */
export function shareUrl(token: string, origin: string): string {
  return `${origin}${erpModulePath('workflow', `shared/${encodeURIComponent(token)}`)}`;
}

export const LINK_LIFETIMES = [
  { value: 'never', label: 'No end date', days: 0 },
  { value: '1d', label: '1 day', days: 1 },
  { value: '7d', label: '7 days', days: 7 },
  { value: '30d', label: '30 days', days: 30 },
] as const;

export type LinkLifetime = (typeof LINK_LIFETIMES)[number]['value'];

/** The deadline a lifetime sets from `now`; undefined for a link that never ends. */
export function linkExpiry(lifetime: LinkLifetime, now: Date): string | undefined {
  const days = LINK_LIFETIMES.find((l) => l.value === lifetime)?.days ?? 0;
  return days > 0 ? new Date(now.getTime() + days * 86_400_000).toISOString() : undefined;
}

const sharingPath = (id: string, tail = '') =>
  tenantPath(`/workflows/${encodeURIComponent(id)}/sharing${tail}`);

async function settingsFrom(promise: Promise<unknown>): Promise<ShareSettings> {
  return parseShareSettings(unwrapData(await promise));
}

export function getSharing(id: string, signal?: AbortSignal): Promise<ShareSettings> {
  return settingsFrom(erpRequest(sharingPath(id), { signal }));
}

export function setShareVisibility(id: string, visibility: ShareVisibility) {
  return settingsFrom(
    erpRequest(sharingPath(id, '/visibility'), { method: 'PUT', body: { visibility } }),
  );
}

export function addShareMember(id: string, email: string, role: ShareRole) {
  return settingsFrom(
    erpRequest(sharingPath(id, '/collaborators'), { method: 'POST', body: { email, role } }),
  );
}

export function setShareMemberRole(id: string, userId: string, role: ShareRole) {
  return settingsFrom(
    erpRequest(sharingPath(id, `/collaborators/${encodeURIComponent(userId)}`), {
      method: 'PUT',
      body: { role },
    }),
  );
}

export function removeShareMember(id: string, userId: string) {
  return settingsFrom(
    erpRequest(sharingPath(id, `/collaborators/${encodeURIComponent(userId)}`), {
      method: 'DELETE',
    }),
  );
}

export function setShareLink(id: string, enabled: boolean, expiresAt?: string) {
  return settingsFrom(
    erpRequest(sharingPath(id, '/link'), {
      method: 'POST',
      body: { enabled, ...(expiresAt ? { expiresAt } : {}) },
    }),
  );
}

/* ── The shared view ───────────────────────────────────────────────────── */

interface SharedStep {
  readonly id: string;
  readonly title: string;
  readonly kind: WorkflowNodeKind;
  readonly data: WorkflowNodeData;
  /** Steps this one leads to, by title. */
  readonly next: readonly string[];
}

export interface SharedWorkflow {
  readonly name: string;
  readonly description: string;
  readonly steps: readonly SharedStep[];
}

/**
 * The shared payload as steps in reading order: from the trigger (or the
 * steps nothing leads to) along the edges, breadth first, then any step no
 * edge reaches. Notes are left out.
 */
export function parseSharedWorkflow(value: unknown): SharedWorkflow {
  const row = record(value);
  const nodes = objects<BackendNode>(row['nodes']);
  const edges = objects<Record<string, unknown>>(row['edges']).map((e) => ({
    from: text(e['source']) || text(e['from']),
    to: text(e['target']) || text(e['to']),
  }));
  const steps = new Map<string, Omit<SharedStep, 'next'>>();
  for (const node of nodes) {
    if (!text(node.id) || !text(node.type)) continue;
    try {
      const canvas = backendNodeToCanvas({ ...node, position: node.position ?? { x: 0, y: 0 } });
      const kind = canvas.type ?? 'logic';
      if (kind === 'note') continue;
      const title = canvas.data.title || text(node.data?.['label']) || text(node.type);
      steps.set(canvas.id, { id: canvas.id, title, kind, data: canvas.data });
    } catch {
      // A step this viewer cannot draw is left out of the read-only view.
    }
  }
  const outgoing = new Map<string, string[]>();
  for (const edge of edges) {
    if (!steps.has(edge.from) || !steps.has(edge.to)) continue;
    outgoing.set(edge.from, [...(outgoing.get(edge.from) ?? []), edge.to]);
  }
  const order: string[] = [];
  const seen = new Set<string>();
  const incoming = new Set([...outgoing.values()].flat());
  const triggers = [...steps.values()].filter((s) => s.kind === 'trigger').map((s) => s.id);
  // Without a trigger, start from the steps nothing leads to.
  const queue =
    triggers.length > 0 ? triggers : [...steps.keys()].filter((id) => !incoming.has(id));
  while (queue.length > 0) {
    const id = queue.shift()!;
    if (seen.has(id)) continue;
    seen.add(id);
    order.push(id);
    queue.push(...(outgoing.get(id) ?? []));
  }
  for (const id of steps.keys()) if (!seen.has(id)) order.push(id);
  return {
    name: text(row['name']) || 'Shared workflow',
    description: text(row['description']),
    steps: order.map((id) => ({
      ...steps.get(id)!,
      next: (outgoing.get(id) ?? []).map((to) => steps.get(to)?.title ?? to),
    })),
  };
}

export async function getSharedWorkflow(token: string, signal?: AbortSignal) {
  return parseSharedWorkflow(await fetchPublicSharedWorkflow(token, signal));
}
