import { callErpFunction } from '@erp-platform/api/client';
import { summarizePermissions, type PermissionLine } from '../roles';
import { text } from './roleRecords';

/** A role every company has, with what the server lets it do. */
export interface BuiltInRole {
  readonly code: string;
  readonly lines: readonly PermissionLine[];
}

export async function loadBuiltInRoles(signal: AbortSignal): Promise<BuiltInRole[]> {
  const roles = await callErpFunction<readonly Record<string, unknown>[] | null>(
    'listBuiltInRoles',
    {},
    signal,
  );
  return (roles ?? []).map((r) => ({
    code: text(r['role_type']),
    lines: summarizePermissions(r['permissions']),
  }));
}
