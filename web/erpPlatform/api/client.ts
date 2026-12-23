import type { EntityRecord, PermissionMap } from '@linearbits/sdk';
import {
  customFieldColumns,
  gatherCustomFields,
  readCustomFields,
  spreadCustomFields,
  type ErpCustomField,
} from './customFields';
import { ErpApiError, sendForm, sendJson, unwrapData, type HttpOptions } from './http';
import { keptFunction, keptRead } from './terminalReads';
import {
  currentSelection,
  currentSessionSeq,
  currentTerminalBearerToken,
  terminalAwaitsSignIn,
  type ErpWorkspaceSelection,
} from './session';

const WRITE_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

function newIdempotencyKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `erp-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function erpHeaders(
  selection: ErpWorkspaceSelection | null,
  options: HttpOptions,
  idempotencyKey: string | null,
): Record<string, string> {
  const bearer = currentTerminalBearerToken();
  return {
    ...options.headers,
    'X-API-Version': 'v1',
    ...(bearer ? { Authorization: `Bearer ${bearer}` } : {}),
    ...(selection ? { 'X-Tenant-ID': selection.tenantId } : {}),
    ...(selection?.companyId ? { 'X-Company-ID': selection.companyId } : {}),
    ...(idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {}),
  };
}

export interface ErpRequestOptions extends HttpOptions {
  /** A read sent as POST (`/filter`): no Idempotency-Key, which the server would store. */
  readonly read?: boolean | undefined;
  /** The write's Idempotency-Key, kept by a caller that retries it; a fresh one otherwise. */
  readonly idempotencyKey?: string | undefined;
}

/** One ERP call, signed in by the LinearBits session cookie; writes carry an Idempotency-Key. */
async function sendErp<T>(
  path: string,
  selection: ErpWorkspaceSelection | null,
  options: ErpRequestOptions,
): Promise<T> {
  // Sent without a sign-in the server would refuse it, and the till would lock.
  if (terminalAwaitsSignIn()) {
    throw new ErpApiError('The till is not connected yet. It tries again by itself.', 0);
  }
  const { read, idempotencyKey, ...http } = options;
  const method = http.method ?? (http.body === undefined ? 'GET' : 'POST');
  const key = WRITE_METHODS.has(method) && !read ? idempotencyKey || newIdempotencyKey() : null;
  const result = await sendJson<unknown>(path, {
    ...http,
    method,
    headers: erpHeaders(selection, http, key),
  });
  return result.data as T;
}

/**
 * ERP call (`/api/v1/...`) in the workspace open when it starts, scoped by
 * `X-Tenant-ID` / `X-Company-ID`. An answer that arrives after the user
 * switched workspace is refused rather than shown in the new one.
 */
export async function erpRequest<T>(path: string, options: ErpRequestOptions = {}): Promise<T> {
  const seq = currentSessionSeq();
  const selection = currentSelection();
  if (!selection) throw new ErpApiError('Open an ERP workspace first.', 401);
  const data = await sendErp<T>(path, selection, options);
  if (currentSessionSeq() !== seq) {
    throw new ErpApiError('The workspace changed. Reload to see its data.', 0, 'workspace_changed');
  }
  return data;
}

/** A file stored by `POST /api/v1/files`: its storage key, and the URL records keep. */
export interface ErpUploadedFile {
  readonly key: string;
  readonly url: string;
  readonly filename: string;
  readonly size: number;
}

/** A document on a slow line takes longer to send than a JSON call. */
const UPLOAD_TIMEOUT_MS = 120_000;

/**
 * Sends one file to `path` in the open workspace, as the multipart field
 * `file`. The server checks its content against the extension of `filename`.
 */
export async function sendErpFile<T>(
  path: string,
  file: Blob,
  filename: string,
  options: Pick<HttpOptions, 'query' | 'signal' | 'timeoutMs'> = {},
): Promise<T> {
  const seq = currentSessionSeq();
  const selection = currentSelection();
  if (!selection) throw new ErpApiError('Open an ERP workspace first.', 401);
  const form = new FormData();
  form.append('file', file, filename);
  const result = await sendForm<unknown>(path, form, {
    timeoutMs: UPLOAD_TIMEOUT_MS,
    ...options,
    headers: erpHeaders(selection, {}, null),
  });
  if (currentSessionSeq() !== seq) {
    throw new ErpApiError('The workspace changed. Reload to see its data.', 0, 'workspace_changed');
  }
  return unwrapData<T>(result.data);
}

/**
 * Stores a file in the open workspace (`POST /api/v1/files`: pictures, PDFs
 * and the other types the server allows) at an address anyone who has it can
 * open. A document about a record is kept with it instead (`addAttachment`).
 */
export function uploadErpFile(
  file: Blob,
  filename: string,
  signal?: AbortSignal,
): Promise<ErpUploadedFile> {
  return sendErpFile<ErpUploadedFile>('/api/v1/files', file, filename, { signal });
}

/**
 * Platform-operator call (`/api/platform/...`, `/api/v1/platform/...`): no
 * workspace required; an optional `tenantId` scopes target-tenant actions such
 * as suspending a workspace or granting tenant admin.
 */
export async function erpPlatformRequest<T>(
  path: string,
  options: ErpRequestOptions & { readonly tenantId?: string | undefined } = {},
): Promise<T> {
  const { tenantId, headers, ...http } = options;
  const scope: ErpWorkspaceSelection | null = tenantId ? { tenantId } : null;
  return sendErp<T>(path, scope, {
    ...http,
    headers: {
      'X-Auth-Surface': 'platform',
      ...headers,
    },
  });
}

export async function callErpPlatformFunction<T = unknown>(
  name: string,
  body: Readonly<Record<string, unknown>> = {},
  options: {
    readonly read?: boolean | undefined;
    readonly tenantId?: string | undefined;
    readonly signal?: AbortSignal | undefined;
  } = {},
): Promise<T> {
  const payload = await erpPlatformRequest<{ data?: T } | T>(
    `/api/v1/functions/${encodeURIComponent(name)}`,
    {
      method: 'POST',
      body,
      read: options.read,
      tenantId: options.tenantId,
      signal: options.signal,
    },
  );
  return unwrapData<T>(payload);
}

/* ── Entities (`/api/v1/entities/<Entity>`) ─────────────────────────────── */

export interface EntityListParams {
  readonly page?: number | undefined;
  readonly size?: number | undefined;
  readonly q?: string | undefined;
  readonly sort?: string | undefined;
  readonly searchFields?: readonly string[] | undefined;
  /** Equality filter (`{ status: 'open' }`, or `{ id: { $in: [...] } }`). */
  readonly filter?: Readonly<Record<string, unknown>> | undefined;
  /** Columns to return; the list's default projection omits many fields. */
  readonly fields?: readonly string[] | undefined;
  /**
   * `pending` skips counting the matches: for a caller that shows no total and
   * no page count. `total` is then only the rows known so far.
   */
  readonly countMode?: 'exact' | 'pending' | undefined;
  /**
   * Counts the matches per value of this column (`groupCounts`) and returns no
   * records. 403 when the viewer's role may not read the column.
   */
  readonly groupBy?: string | undefined;
  readonly signal?: AbortSignal | undefined;
}

export interface EntityPage {
  readonly items: readonly EntityRecord[];
  /** Every match, or with `countMode: 'pending'` at least the rows up to this page. */
  readonly total: number;
  readonly page: number;
  readonly size: number;
  readonly hasMore: boolean;
  /**
   * With `groupBy`: the matches per stored value, records with none under
   * "Ungrouped". Absent when the server left some values out of the answer.
   */
  readonly groupCounts?: Readonly<Record<string, number>> | undefined;
}

/** The request fields every record list sends. */
function listBody(params: EntityListParams, page: number, size: number) {
  return {
    filters: params.filter ?? {},
    page,
    size,
    sort: params.sort || undefined,
    q: params.q?.trim() || undefined,
    search_fields: params.searchFields?.length ? params.searchFields : undefined,
    fields: params.fields?.length ? customFieldColumns(params.fields) : undefined,
    ...(params.groupBy ? { group_by: params.groupBy, include_items: false } : {}),
    count_mode: params.countMode ?? 'exact',
    response_mode: 'paginated',
  };
}

function readGroupCounts(
  meta: Record<string, unknown> | undefined,
): Readonly<Record<string, number>> | undefined {
  const counts = meta?.['group_counts'];
  if (!counts || typeof counts !== 'object') return undefined;
  const listed = Object.keys(counts).length;
  const all = meta['total_groups'];
  return typeof all === 'number' && all > listed ? undefined : (counts as Record<string, number>);
}

const entityPath = (entity: string) => `/api/v1/entities/${encodeURIComponent(entity)}`;

function readEntityPage(payload: unknown, page: number, size: number): EntityPage {
  let items: unknown[] | null = null;
  let meta: Record<string, unknown> | undefined;
  if (Array.isArray(payload)) {
    items = payload;
  } else if (payload && typeof payload === 'object') {
    const envelope = payload as { data?: unknown; meta?: Record<string, unknown> };
    if (Array.isArray(envelope.data)) {
      items = envelope.data;
      meta = envelope.meta;
    } else if (envelope.data && typeof envelope.data === 'object') {
      const inner = envelope.data as Record<string, unknown>;
      if (Array.isArray(inner['items'])) items = inner['items'];
      meta = inner;
    }
  }
  if (items === null) {
    throw new ErpApiError(
      'ERP returned an invalid record list. Try again.',
      502,
      'invalid_response',
    );
  }
  const records = (items as EntityRecord[]).map(spreadCustomFields);
  const servedPage = typeof meta?.['page'] === 'number' ? meta['page'] : page;
  const servedSize = typeof meta?.['size'] === 'number' ? meta['size'] : size;
  let total = records.length;
  if (meta?.['total_pending'] === true) {
    if (records.length > 0) total += (servedPage - 1) * servedSize;
  } else if (typeof meta?.['total'] === 'number') total = meta['total'];
  const groupCounts = readGroupCounts(meta);
  return {
    items: records,
    total,
    page: servedPage,
    size: servedSize,
    hasMore: meta?.['has_more'] === true,
    ...(groupCounts ? { groupCounts } : {}),
  };
}

export async function listPlatformEntities(
  entity: string,
  params: EntityListParams = {},
  tenantId?: string,
): Promise<EntityPage> {
  const page = params.page ?? 1;
  const size = params.size ?? 50;
  const payload = await erpPlatformRequest<
    { data?: unknown; meta?: Record<string, unknown> } | unknown[]
  >(`${entityPath(entity)}/filter`, {
    method: 'POST',
    read: true,
    tenantId,
    signal: params.signal,
    body: listBody(params, page, size),
  });
  return readEntityPage(payload, page, size);
}

export async function savePlatformEntity(
  entity: string,
  values: Readonly<Record<string, unknown>>,
  id?: string,
  tenantId?: string,
): Promise<EntityRecord> {
  const path = id ? `${entityPath(entity)}/${encodeURIComponent(id)}` : entityPath(entity);
  const payload = await erpPlatformRequest<{ data?: EntityRecord } | EntityRecord>(path, {
    method: id ? 'PATCH' : 'POST',
    body: values,
    tenantId,
  });
  return unwrapData<EntityRecord>(payload);
}

export async function deletePlatformEntity(
  entity: string,
  id: string,
  tenantId?: string,
): Promise<void> {
  await erpPlatformRequest(`${entityPath(entity)}/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    tenantId,
  });
}

export async function listEntities(
  entity: string,
  params: EntityListParams = {},
): Promise<EntityPage> {
  const page = params.page ?? 1;
  const size = params.size ?? 25;
  const payload = await erpRequest<{ data?: unknown; meta?: Record<string, unknown> } | unknown[]>(
    `${entityPath(entity)}/filter`,
    {
      method: 'POST',
      read: true,
      signal: params.signal,
      body: listBody(params, page, size),
    },
  );
  return readEntityPage(payload, page, size);
}

async function fetchEntityChunk(
  entity: string,
  ids: readonly string[],
  signal: AbortSignal | undefined,
  fields: readonly string[] | undefined,
): Promise<readonly EntityRecord[]> {
  if (ids.length === 0) return [];
  const payload = await erpRequest<{ data?: unknown } | unknown[]>(`${entityPath(entity)}/filter`, {
    method: 'POST',
    read: true,
    // By id, an archived record is still the record the caller points at.
    body: {
      filters: { id: { $in: ids }, include_archived: true },
      size: ids.length,
      fields: fields?.length ? customFieldColumns(fields) : undefined,
      response_mode: 'array',
    },
    signal,
  });
  return readEntityPage(payload, 1, ids.length).items;
}

/** Ids per lookup: under every entity's list page cap, so none is dropped. */
export const ID_LOOKUP_CHUNK = 100;
const ID_LOOKUPS_IN_FLIGHT = 4;

/**
 * The records with these ids the caller may read, however many ids there are.
 * `fields` are the columns to return; without it, the entity's own default ones.
 */
export async function fetchEntitiesById(
  entity: string,
  ids: readonly string[],
  signal?: AbortSignal,
  fields?: readonly string[],
): Promise<readonly EntityRecord[]> {
  const unique = [...new Set(ids)];
  const chunks: string[][] = [];
  for (let i = 0; i < unique.length; i += ID_LOOKUP_CHUNK) {
    chunks.push(unique.slice(i, i + ID_LOOKUP_CHUNK));
  }
  const found: EntityRecord[] = [];
  for (let i = 0; i < chunks.length; i += ID_LOOKUPS_IN_FLIGHT) {
    const pages = await Promise.all(
      chunks
        .slice(i, i + ID_LOOKUPS_IN_FLIGHT)
        .map((chunk) => fetchEntityChunk(entity, chunk, signal, fields)),
    );
    for (const page of pages) found.push(...page);
  }
  return found;
}

export async function getEntity(
  entity: string,
  id: string,
  signal?: AbortSignal,
): Promise<EntityRecord> {
  return spreadCustomFields(
    unwrapData<EntityRecord>(
      await erpRequest(`${entityPath(entity)}/${encodeURIComponent(id)}`, { signal }),
    ),
  );
}

/** Creates a record; a retry that passes the first attempt's `idempotencyKey` creates it once. */
export async function createEntity(
  entity: string,
  record: Record<string, unknown>,
  idempotencyKey?: string,
): Promise<EntityRecord> {
  return spreadCustomFields(
    unwrapData<EntityRecord>(
      await erpRequest(entityPath(entity), {
        method: 'POST',
        body: gatherCustomFields(record),
        idempotencyKey,
      }),
    ),
  );
}

export async function updateEntity(
  entity: string,
  id: string,
  record: Record<string, unknown>,
  expectedUpdatedAt?: string | undefined,
): Promise<EntityRecord> {
  const body = gatherCustomFields(record);
  return spreadCustomFields(
    unwrapData<EntityRecord>(
      await erpRequest(`${entityPath(entity)}/${encodeURIComponent(id)}`, {
        method: 'PUT',
        body: expectedUpdatedAt ? { ...body, __if_updated_at: expectedUpdatedAt } : body,
      }),
    ),
  );
}

export async function deleteEntity(entity: string, id: string): Promise<void> {
  await erpRequest(`${entityPath(entity)}/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function getEntityLifecycle(
  entity: string,
  signal?: AbortSignal,
): Promise<{ readonly can_delete: boolean; readonly archivable: boolean }> {
  return unwrapData(await erpRequest(`${entityPath(entity)}/lifecycle`, { signal }));
}

export async function archiveEntity(entity: string, id: string): Promise<void> {
  await erpRequest(`${entityPath(entity)}/${encodeURIComponent(id)}/archive`, {
    method: 'POST',
    body: {},
  });
}

export async function callErpFunction<T>(
  name: string,
  payload: Record<string, unknown> = {},
  signal?: AbortSignal,
  options: { readonly keepalive?: boolean | undefined } = {},
): Promise<T> {
  const call = async () =>
    unwrapData<T>(
      await erpRequest(`/api/v1/functions/${encodeURIComponent(name)}`, {
        method: 'POST',
        body: payload,
        signal,
        ...(options.keepalive ? { keepalive: true } : {}),
      }),
    );
  return keptFunction(name) ? keptRead(`${name}:${JSON.stringify(payload)}`, call) : call();
}

/* ── Bootstrap (`/api/v1/bootstrap/context`) ───────────────────────────── */

export interface ErpBootstrapCompany {
  readonly id: string;
  readonly name: string;
  readonly currency?: string | undefined;
  /** IANA zone the company keeps its books in. */
  readonly timezone?: string | undefined;
  readonly isDefault: boolean;
}

export interface ErpBootstrapRole {
  readonly role: string;
  /** A custom role's own name; empty for a built-in role. */
  readonly name: string;
  /** The locations the role is limited to; empty is the whole company. */
  readonly warehouseIds: readonly string[];
}

export interface ErpBootstrap {
  /** Backend module codes enabled for this tenant (lowercase). */
  readonly enabledModules: ReadonlySet<string>;
  readonly companies: readonly ErpBootstrapCompany[];
  /** The company the server works in for this session: the one opened, else the role's own. */
  readonly companyId?: string | undefined;
  readonly permissions: PermissionMap | null;
  /** The role this session acts as in its workspace and company (`tenant_admin`, `manager`, …). */
  readonly role: string | undefined;
  /** Every role this session acts under, strongest first; their permissions add up. */
  readonly roles?: readonly ErpBootstrapRole[] | undefined;
  /** Fields the session's roles hide, by record type. */
  readonly hiddenFields?: Readonly<Record<string, readonly string[]>> | undefined;
  /** Fields they show and do not let change, by record type. */
  readonly readOnlyFields?: Readonly<Record<string, readonly string[]>> | undefined;
  /** The company's own fields in use, of every record type, in order. */
  readonly customFields?: readonly ErpCustomField[] | undefined;
  /** `linearbits` when the LinearBits session signs people in; `erp` on a standalone ERP. */
  readonly authMode?: string | undefined;
}

/**
 * Plugin ids whose `modules.code` differs (backend/erp/internal/platform/pluginkit/module_codes.go).
 * The enabled set holds both spellings so a manifest may name either.
 */
const PLUGIN_MODULE_CODES: Readonly<Record<string, string>> = {
  finance: 'accounting',
  dashboard: 'core_dashboard',
  platform_admin_entities: 'platform_admin',
  platformadmin: 'platform_admin',
  knowledge: 'knowledge_management',
};

function asText(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() ? value.trim() : undefined;
}

function bootstrapRoles(value: unknown): readonly ErpBootstrapRole[] {
  if (!Array.isArray(value)) return [];
  return (value as Record<string, unknown>[]).flatMap((entry) => {
    const role = asText(entry?.['role']);
    if (!role) return [];
    const limits = entry['warehouseIds'];
    return [
      {
        role,
        name: asText(entry['name']) ?? '',
        warehouseIds: Array.isArray(limits) ? limits.filter((id) => typeof id === 'string') : [],
      },
    ];
  });
}

function bootstrapFields(value: unknown): Readonly<Record<string, readonly string[]>> {
  if (!value || typeof value !== 'object') return {};
  return Object.fromEntries(
    Object.entries(value).map(([entity, fields]) => [entity, Array.isArray(fields) ? fields : []]),
  );
}

export async function fetchErpBootstrap(signal?: AbortSignal): Promise<ErpBootstrap> {
  const raw = await keptRead('bootstrap', async () =>
    unwrapData<Record<string, unknown> | null>(
      await erpRequest('/api/v1/bootstrap/context', { signal, query: { surface: 'tenant' } }),
    ),
  );
  const enabled = new Set<string>();
  const plugins = raw?.['plugins'];
  if (Array.isArray(plugins)) {
    for (const entry of plugins as Record<string, unknown>[]) {
      const code = asText(entry?.['id'])?.toLowerCase();
      if (!code || entry['enabled'] === false) continue;
      enabled.add(code);
      const alias = PLUGIN_MODULE_CODES[code];
      if (alias) enabled.add(alias);
    }
  }
  const companies: ErpBootstrapCompany[] = [];
  if (Array.isArray(raw?.['companies'])) {
    for (const entry of raw['companies'] as Record<string, unknown>[]) {
      const id = asText(entry['company_id']) ?? asText(entry['id']);
      if (!id || entry['archived'] === true || entry['is_active'] === false) continue;
      companies.push({
        id,
        name: asText(entry['company_name']) ?? asText(entry['name']) ?? 'Company',
        currency: asText(entry['currency']),
        timezone: asText(entry['timezone']),
        isDefault: entry['is_default'] === true,
      });
    }
  }
  const perms = raw?.['effectivePermissions'];
  return {
    enabledModules: enabled,
    companies,
    companyId: asText(raw?.['companyId']),
    permissions: perms && typeof perms === 'object' ? (perms as PermissionMap) : null,
    role: asText(raw?.['role']),
    roles: bootstrapRoles(raw?.['roles']),
    hiddenFields: bootstrapFields(raw?.['hiddenFields']),
    readOnlyFields: bootstrapFields(raw?.['readOnlyFields']),
    customFields: readCustomFields(raw?.['customFields']),
    authMode: asText(raw?.['authMode']),
  };
}
