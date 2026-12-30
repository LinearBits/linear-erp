import type { PlatformAuditLogRow } from './api/platformApi';

export const LOG_SOURCES = [
  { value: 'all', label: 'All events' },
  { value: 'user', label: 'User activity' },
  { value: 'system', label: 'System activity' },
] as const;

export const SEARCH_FIELDS = [
  { value: 'any', label: 'All fields' },
  { value: 'action', label: 'Action' },
  { value: 'actor', label: 'Actor' },
  { value: 'entity', label: 'Entity' },
  { value: 'tenant', label: 'Tenant' },
  { value: 'id', label: 'Event ID' },
] as const;

export type LogSource = (typeof LOG_SOURCES)[number]['value'];
export type LogField = (typeof SEARCH_FIELDS)[number]['value'];
export type WindowOption = '15m' | '1h' | '24h' | 'all';

export interface LogView {
  source: LogSource;
  field: LogField;
  query: string;
  window: WindowOption;
}

export const DEFAULT_VIEW: LogView = { source: 'all', field: 'any', query: '', window: '24h' };
export const MAX_SAVED_LOG_VIEWS = 12;

export function logSource(row: PlatformAuditLogRow): LogSource {
  return row.actor_email || row.user_id ? 'user' : 'system';
}

export function matchesLogField(row: PlatformAuditLogRow, field: LogField, needle: string) {
  if (!needle) return true;
  const fields = {
    action: [row.action],
    actor: [row.actor_email, row.user_id],
    entity: [row.entity_id, row.entity_name],
    tenant: [row.tenant_id],
    id: [row.id],
  };
  const values = field === 'any' ? Object.values(fields).flat() : fields[field];
  return values.some((value) => value?.toLowerCase().includes(needle));
}

export function sameLogView(a: LogView, b: LogView) {
  return (
    a.source === b.source && a.field === b.field && a.query === b.query && a.window === b.window
  );
}

export function readLogViews(raw: string): LogView[] {
  let values: unknown;
  try {
    values = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(values)) return [];
  return values
    .filter(
      (v): v is LogView =>
        v &&
        typeof v === 'object' &&
        typeof v.query === 'string' &&
        v.query.length <= 300 &&
        LOG_SOURCES.some(({ value }) => value === v.source) &&
        SEARCH_FIELDS.some(({ value }) => value === v.field) &&
        ['15m', '1h', '24h', 'all'].includes(v.window),
    )
    .slice(0, MAX_SAVED_LOG_VIEWS);
}
