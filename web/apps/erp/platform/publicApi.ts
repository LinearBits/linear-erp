import { ErpApiError, sendJson, unwrapData } from '@erp-platform/api/http';
import { checkTenantHostAvailability } from '@erp-platform/api/platformApi';
import { apiWebSocketUrl } from './wsClient';

export { checkTenantHostAvailability };

/* ── Demo Requests (`POST /api/v1/public/demo-request`) ─────────────────── */

export interface DemoRequestPayload {
  readonly name: string;
  readonly email: string;
  readonly company?: string | undefined;
  readonly message?: string | undefined;
}

export async function submitDemoRequest(
  payload: DemoRequestPayload,
  signal?: AbortSignal,
): Promise<{ readonly ok?: boolean; readonly message?: string }> {
  const { data } = await sendJson<{ ok?: boolean; message?: string }>(
    '/api/v1/public/demo-request',
    { method: 'POST', body: payload, signal },
  );
  return data ?? { ok: true };
}

/* ── Guest Live Interview Canvas (`/api/v1/public/interview-canvas/:token`) */

export interface PublicInterviewCanvas {
  readonly code?: string;
  readonly language?: string;
  readonly prompt?: string;
}

export interface PublicInterviewSession {
  readonly id?: string;
  readonly title?: string;
  readonly status?: string;
  readonly canvas_locked?: boolean;
  readonly canvas?: PublicInterviewCanvas;
  readonly candidate_name?: string;
  readonly company_name?: string;
  readonly prompt?: string;
  readonly language?: string;
  readonly initial_code?: string;
  readonly started_at?: string;
  readonly expires_at?: string;
}

export async function fetchPublicInterviewSession(
  token: string,
  signal?: AbortSignal,
): Promise<PublicInterviewSession> {
  const { data } = await sendJson<unknown>(
    `/api/v1/public/interview-canvas/${encodeURIComponent(token)}`,
    { signal },
  );
  if (!data) throw new ErpApiError('Interview session not found.', 404);
  return unwrapData<PublicInterviewSession>(data);
}

export function interviewCanvasWsUrl(token: string): string {
  return apiWebSocketUrl(`/api/v1/public/interview-canvas/${encodeURIComponent(token)}/ws`);
}

/* ── Public Shared Workflow (`/api/v1/public/workflow/share/:token`) ─────── */

export interface PublicSharedWorkflow {
  readonly id?: string;
  readonly name?: string;
  readonly description?: string;
  readonly status?: string;
  readonly trigger_type?: string;
  readonly nodes?: readonly {
    readonly id?: string;
    readonly type?: string;
    readonly label?: string;
    readonly data?: Readonly<Record<string, unknown>>;
    readonly position?: { readonly x?: number; readonly y?: number };
  }[];
  readonly edges?: readonly {
    readonly id?: string;
    readonly source?: string;
    readonly target?: string;
    readonly label?: string;
  }[];
  readonly updated_at?: string;
}

export async function fetchPublicSharedWorkflow(
  token: string,
  signal?: AbortSignal,
): Promise<PublicSharedWorkflow> {
  const { data } = await sendJson<PublicSharedWorkflow>(
    `/api/v1/public/workflow/share/${encodeURIComponent(token)}`,
    { signal },
  );
  if (!data) throw new ErpApiError('Shared workflow not found.', 404);
  return data;
}
