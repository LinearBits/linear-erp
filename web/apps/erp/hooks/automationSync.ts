import { useEffect, useRef } from 'react';
import { apiUrl } from '@linearbits/shared/api/request';
import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { currentSelection, currentTerminalBearerToken } from '@erp-platform/api/session';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpSession } from './useErpSession';

export const AUTOMATION_CATALOG_KEY = 'workflow:automation-catalog';
export const AUTOMATION_LOGIC_KEY = 'workflow:logic:';
export const LOGIC_CATALOG_KEY = `${AUTOMATION_LOGIC_KEY}catalog`;
export const DECISION_TABLES_ALL_KEY = `${AUTOMATION_LOGIC_KEY}decision-tables`;
/** What the automation sheets and panels of records and apps have read. */
export const RECORD_AUTOMATION_KEY = 'entity-automations:';

export const dependenciesKey = (kind: DependencyKind, id: string) =>
  `workflow:dependencies:${kind}:${id}`;

export type DependencyKind = 'rule' | 'decision_table' | 'edge_function' | 'entity' | 'module';

export interface DependentWorkflow {
  readonly workflowId: string;
  readonly name: string;
  readonly enabled: boolean;
  readonly draftStatus: string;
  readonly inPublished: boolean;
  readonly inDraft: boolean;
  readonly nodeIds: readonly string[];
  readonly matchedAs: string;
  readonly matchedValue: string;
}

export interface DependencyImpact {
  readonly kind: DependencyKind;
  readonly id: string;
  readonly workflows: readonly DependentWorkflow[];
  readonly entities: readonly string[];
  readonly module: string;
}

export type AutomationChangeKind =
  | 'logic'
  | 'decision_table'
  | 'workflow'
  | 'edge_function'
  | 'module';

export interface AutomationChangeEvent {
  readonly kind: AutomationChangeKind;
  readonly tenantId?: string | undefined;
  readonly id?: string | undefined;
}

function record(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

const text = (value: unknown) => (typeof value === 'string' ? value : '');

function objects<T>(value: unknown): T[] {
  return Array.isArray(value)
    ? (value.filter((item) => item && typeof item === 'object') as T[])
    : [];
}

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : [];

function workflowTenantPath(path: string): string {
  const selection = currentSelection();
  if (!selection) throw new ErpApiError('Open an ERP workspace first.', 401);
  return `/api/v1/workflow/tenants/${encodeURIComponent(selection.tenantId)}${path}`;
}

export async function fetchDependencies(
  kind: DependencyKind,
  id: string,
  signal?: AbortSignal,
): Promise<DependencyImpact> {
  const raw = record(
    unwrapData(
      await erpRequest(workflowTenantPath('/dependencies'), {
        query: { kind, id },
        signal,
      }),
    ),
  );
  return {
    kind,
    id,
    module: text(raw['module']),
    entities: strings(raw['entities']),
    workflows: objects<Record<string, unknown>>(raw['workflows']).map((w) => ({
      workflowId: text(w['workflowId']),
      name: text(w['name']) || 'Untitled workflow',
      enabled: w['enabled'] === true,
      draftStatus: text(w['draftStatus']) || 'draft',
      inPublished: w['inPublished'] === true,
      inDraft: w['inDraft'] === true,
      nodeIds: strings(w['nodeIds']),
      matchedAs: text(w['matchedAs']),
      matchedValue: text(w['matchedValue']),
    })),
  };
}

const CHANNEL_NAME = 'linear-automation-changes';

/** Broadcasts a local change immediately to every open tab in the browser. */
export function broadcastAutomationChange(kind: AutomationChangeKind, id?: string): void {
  if (typeof BroadcastChannel === 'undefined') return;
  try {
    const channel = new BroadcastChannel(CHANNEL_NAME);
    const selection = currentSelection();
    channel.postMessage({ kind, tenantId: selection?.tenantId, id });
    channel.close();
  } catch {
    // Best-effort sync; server SSE still propagates changes.
  }
}

/**
 * Opens an authenticated fetch SSE stream for automation catalog changes from
 * another backend replica. It connects again after a break, and gives up when
 * the server says that this person may not listen.
 */
function startAutomationEventStream(
  selection: { readonly tenantId: string; readonly companyId?: string | undefined },
  onEvent: (ev: AutomationChangeEvent) => void,
): () => void {
  const controller = new AbortController();
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let disposed = false;
  let connectedBefore = false;

  const connect = async (attempt: number) => {
    if (disposed || typeof fetch === 'undefined') return;
    const bearer = currentTerminalBearerToken();
    let next = attempt + 1;
    try {
      const res = await fetch(
        apiUrl(`/api/v1/workflow/tenants/${encodeURIComponent(selection.tenantId)}/events/stream`),
        {
          method: 'GET',
          credentials: 'include',
          headers: {
            Accept: 'text/event-stream',
            'X-API-Version': 'v1',
            'X-Tenant-ID': selection.tenantId,
            ...(selection.companyId ? { 'X-Company-ID': selection.companyId } : {}),
            ...(bearer ? { Authorization: `Bearer ${bearer}` } : {}),
          },
          signal: controller.signal,
        },
      );
      if (res.status === 403) return;
      if (!res.ok || !res.body) throw new Error(`SSE ${res.status}`);
      next = 0;
      // Anything may have changed during the break; an app switched on or off
      // has every page read again too.
      if (connectedBefore) onEvent({ kind: 'module' });
      connectedBefore = true;
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';
      while (!disposed) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const chunks = buffer.split('\n\n');
        buffer = chunks.pop() ?? '';
        for (const chunk of chunks) {
          const dataLine = chunk.split('\n').find((line) => line.startsWith('data:'));
          if (!dataLine) continue;
          try {
            const ev = JSON.parse(dataLine.slice(5).trim()) as AutomationChangeEvent;
            if (ev?.kind) onEvent(ev);
          } catch {
            // Ignore malformed heartbeat/event lines.
          }
        }
      }
    } catch {
      // Reconnect below unless unmounted.
    }
    if (!disposed) {
      const delay = Math.min(30_000, 1000 * 2 ** Math.min(next, 5));
      reconnectTimer = setTimeout(() => {
        void connect(next);
      }, delay);
    }
  };

  void connect(0);

  return () => {
    disposed = true;
    controller.abort();
    if (reconnectTimer) clearTimeout(reconnectTimer);
  };
}

/**
 * Invalidates cached automation catalogs when rules, decision tables,
 * workflows, edge functions, or modules change in this tab, another tab, or
 * another backend replica (via authenticated fetch SSE).
 */
export function useAutomationChangeSync(onEvent?: (ev: AutomationChangeEvent) => void): void {
  const onEventRef = useRef(onEvent);
  onEventRef.current = onEvent;
  const session = useErpSession();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const companyId = session.status === 'ready' ? session.selection.companyId : '';

  useEffect(() => {
    const invalidateFor = (ev: AutomationChangeEvent) => {
      const prefixes = [
        AUTOMATION_CATALOG_KEY,
        'workflow:dependencies:',
        RECORD_AUTOMATION_KEY,
      ];
      if (ev.kind === 'logic' || ev.kind === 'decision_table' || ev.kind === 'module') {
        prefixes.push(AUTOMATION_LOGIC_KEY);
      }
      if (ev.kind === 'workflow' || ev.kind === 'module') {
        prefixes.push('workflow:documents');
      }
      invalidateErpResources(...prefixes);
      onEventRef.current?.(ev);
    };

    let bc: BroadcastChannel | null = null;
    if (typeof BroadcastChannel !== 'undefined') {
      try {
        bc = new BroadcastChannel(CHANNEL_NAME);
        bc.onmessage = (msg: MessageEvent<AutomationChangeEvent>) => {
          const ev = msg.data;
          if (!ev?.kind) return;
          const sel = currentSelection();
          if (ev.tenantId && sel?.tenantId && ev.tenantId !== sel.tenantId) return;
          invalidateFor(ev);
        };
      } catch {
        bc = null;
      }
    }

    const selection = currentSelection();
    if (!selection) {
      return () => {
        bc?.close();
      };
    }

    const stopStream = startAutomationEventStream(selection, invalidateFor);
    return () => {
      stopStream();
      bc?.close();
    };
  }, [tenantId, companyId]);
}
