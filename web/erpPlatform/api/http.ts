import {
  EMPTY_RESPONSE_ERROR_MESSAGE,
  NETWORK_ERROR_MESSAGE,
  REQUEST_TIMEOUT_MS,
  SERVER_ERROR_MESSAGE,
  apiUrl,
  isServerFailureStatus,
  parseJsonText,
  requestAbortScope,
} from '@linearbits/shared/api/request';
// The module, not the `@linearbits/shared/api` barrel: ERP suite chunks take in
// their manifests' imports, and the barrel would carry Learn's API contracts in.
import { publishSessionUnauthorized } from '@linearbits/shared/api/sessionSignal';
import { observeServerDateHeader } from './clockSkew';
import { noticeRuleRefusal, ruleBehind } from './ruleRefusal';
import { noticeSignInRefusal } from './signInRefusal';

/** A failed ERP or bridge call. `status` 0 means the network never answered. */
export class ErpApiError extends Error {
  readonly status: number;
  readonly code: string | undefined;
  /** The server's structured `details` (e.g. `{ recount_required: true }`), when it sent any. */
  readonly details: unknown;
  /** Per-field validation details from an RFC 7807 Problem body, when sent. */
  readonly fields: Record<string, unknown> | undefined;
  /** Server correlation ID from `request_id`, when sent. */
  readonly requestId: string | undefined;

  constructor(
    message: string,
    status: number,
    code?: string,
    details?: unknown,
    fields?: Record<string, unknown>,
    requestId?: string,
  ) {
    super(message);
    this.name = 'ErpApiError';
    this.status = status;
    this.code = code;
    this.details = details;
    this.fields = fields;
    this.requestId = requestId;
  }
}

type QueryValue = string | number | boolean | null | undefined;

export interface HttpOptions {
  readonly method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | undefined;
  readonly body?: unknown;
  readonly query?: Readonly<Record<string, QueryValue>> | undefined;
  readonly headers?: Readonly<Record<string, string>> | undefined;
  readonly signal?: AbortSignal | undefined;
  readonly timeoutMs?: number | undefined;
  /** Read a successful answer as text (a CSV export), not JSON. */
  readonly text?: boolean | undefined;
  /** Read a successful answer as bytes (a file), not JSON. */
  readonly blob?: boolean | undefined;
  /** Finishes sending after the page is closed. */
  readonly keepalive?: boolean | undefined;
}

function withQuery(path: string, query: HttpOptions['query']): string {
  if (!query) return path;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue;
    params.set(key, String(value));
  }
  const qs = params.toString();
  return qs ? `${path}${path.includes('?') ? '&' : '?'}${qs}` : path;
}

/**
 * A server message as a sentence: "name is required" reads "Name is required".
 * A one-word answer is a code some callers read ("expired") and stays as sent.
 */
function asSentence(message: string): string {
  const text = message.trim();
  return text.includes(' ') ? text.charAt(0).toUpperCase() + text.slice(1) : message;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function firstText(...values: unknown[]): string | undefined {
  for (const value of values) {
    if (typeof value === 'string' && value.trim() !== '') return value;
  }
  return undefined;
}

function detailsOf(body: unknown): unknown {
  const record = asRecord(body);
  if (!record) return undefined;
  if (record['details'] !== undefined) return record['details'];
  const nested = asRecord(record['error']);
  return nested?.['details'];
}

function readErrorMessage(
  body: unknown,
  status: number,
): {
  message: string;
  code?: string;
  details?: unknown;
  fields?: Record<string, unknown>;
  requestId?: string;
} {
  // A company's rule that could not run (503) says which one: only the company can mend it.
  const details = detailsOf(body);
  const record = asRecord(body);
  const rawError = record?.['error'];
  const nested = asRecord(rawError);
  const requestId = firstText(record?.['request_id'], nested?.['request_id']);
  if (isServerFailureStatus(status) && !ruleBehind(details)) {
    return { message: SERVER_ERROR_MESSAGE, ...(requestId ? { requestId } : {}) };
  }
  if (record) {
    const errorText = typeof rawError === 'string' ? rawError : undefined;
    const message = firstText(
      record['detail'],
      errorText,
      nested?.['message'],
      nested?.['detail'],
      nested?.['title'],
      record['message'],
      record['title'],
    );
    const code = firstText(record['code'], nested?.['code'], record['reason']);
    const fields = asRecord(record['fields']) ?? asRecord(nested?.['fields']);
    if (message) {
      return {
        message: asSentence(message),
        ...(code ? { code } : {}),
        ...(details !== undefined ? { details } : {}),
        ...(fields ? { fields } : {}),
        ...(requestId ? { requestId } : {}),
      };
    }
  }
  return { message: `Request failed (${status})`, ...(requestId ? { requestId } : {}) };
}

/**
 * One JSON round trip to the unified Pad + ERP API origin. Same-origin Pad
 * session cookies (`credentials: 'include'`) authenticate both `/api/erp/*`
 * and `/api/v1/*` / `/api/platform/*`.
 */
export async function sendJson<T>(
  path: string,
  options: HttpOptions = {},
): Promise<{ status: number; data: T }> {
  const headers = new Headers(options.headers);
  const hasBody = options.body !== undefined;
  if (hasBody) headers.set('Content-Type', 'application/json');
  return send<T>(
    path,
    options,
    headers,
    options.method ?? (hasBody ? 'POST' : 'GET'),
    hasBody ? JSON.stringify(options.body) : undefined,
  );
}

/**
 * One multipart POST to the same origin (a file upload), answered in JSON.
 * No Content-Type is set: the browser writes it, with the form's boundary.
 */
export async function sendForm<T>(
  path: string,
  form: FormData,
  options: Omit<HttpOptions, 'body' | 'method'> = {},
): Promise<{ status: number; data: T }> {
  return send<T>(path, options, new Headers(options.headers), 'POST', form);
}

async function send<T>(
  path: string,
  options: HttpOptions,
  headers: Headers,
  method: string,
  body: BodyInit | undefined,
): Promise<{ status: number; data: T }> {
  headers.set('Accept', options.text ? 'text/csv, application/json;q=0.9' : 'application/json');
  const scope = requestAbortScope(options.signal, options.timeoutMs ?? REQUEST_TIMEOUT_MS);
  let res: Response;
  try {
    res = await fetch(apiUrl(withQuery(path, options.query)), {
      method,
      headers,
      credentials: 'include',
      signal: scope.signal,
      ...(options.keepalive ? { keepalive: true } : {}),
      ...(body !== undefined ? { body } : {}),
    });
  } catch (err) {
    scope.cleanup();
    if (options.signal?.aborted) throw err;
    throw new ErpApiError(NETWORK_ERROR_MESSAGE, 0);
  }
  try {
    observeServerDateHeader(res.headers.get('Date'));
    if (res.status === 204) return { status: res.status, data: null as T };
    if (options.blob && res.ok) {
      const blob = await res.blob().catch((err: unknown) => {
        if (options.signal?.aborted) throw err;
        throw new ErpApiError(NETWORK_ERROR_MESSAGE, 0);
      });
      return { status: res.status, data: blob as T };
    }
    let body: unknown = null;
    try {
      const raw = await res.text();
      if (options.text && res.ok && !/json/i.test(res.headers.get('Content-Type') ?? '')) {
        return { status: res.status, data: raw as T };
      }
      body = parseJsonText(raw);
    } catch (err) {
      if (options.signal?.aborted) throw err;
      if (res.ok) throw new ErpApiError(NETWORK_ERROR_MESSAGE, 0);
    }
    if (!res.ok) {
      if (res.status === 401) publishSessionUnauthorized(path);
      const { message, code, details, fields, requestId } = readErrorMessage(body, res.status);
      noticeSignInRefusal(headers.get('X-Tenant-ID'), res.status, message, details);
      noticeRuleRefusal(message, details);
      throw new ErpApiError(message, res.status, code, details, fields, requestId);
    }
    if (body === null) {
      throw new ErpApiError(EMPTY_RESPONSE_ERROR_MESSAGE, 502, 'invalid_response');
    }
    return { status: res.status, data: body as T };
  } finally {
    scope.cleanup();
  }
}

/** `{ data, meta }` envelopes → `data`; anything else passes through. */
export function unwrapData<T>(payload: unknown): T {
  if (payload && typeof payload === 'object' && !Array.isArray(payload) && 'data' in payload) {
    const keys = Object.keys(payload);
    if (keys.every((k) => k === 'data' || k === 'meta' || k === 'success')) {
      return (payload as { data: T }).data;
    }
  }
  return payload as T;
}
