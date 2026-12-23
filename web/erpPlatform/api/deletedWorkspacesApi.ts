import { callErpPlatformFunction } from './client';

/** A deleted workspace, up to the day it is restored or its data is erased. */
export interface PlatformDeletedWorkspace {
  readonly id: string;
  readonly tenant_id: string;
  readonly name: string;
  readonly status: 'deleted' | 'erasing' | 'erased';
  readonly deleted_at: string;
  readonly deleted_by?: string;
  readonly erase_after: string;
  /** A personal or system workspace is never erased by the job. */
  readonly erasable: boolean;
  readonly on_hold: boolean;
  readonly hold_reason?: string;
  readonly removed?: Readonly<Record<string, number>>;
  readonly files_removed: number;
  readonly erased_at?: string;
  readonly error?: string;
}

interface PlatformDeletedWorkspaces {
  readonly workspaces: readonly PlatformDeletedWorkspace[];
  readonly erasure_enabled: boolean;
  readonly grace_days: number;
}

interface PlatformWorkspaceContents {
  readonly rows: Readonly<Record<string, number>>;
  readonly total: number;
  readonly files: number;
}

export async function fetchPlatformDeletedWorkspaces(
  signal?: AbortSignal,
): Promise<PlatformDeletedWorkspaces> {
  const data = await callErpPlatformFunction<Partial<PlatformDeletedWorkspaces> | null>(
    'getPlatformDeletedWorkspaces',
    {},
    { read: true, signal },
  );
  return {
    workspaces: data?.workspaces ?? [],
    erasure_enabled: data?.erasure_enabled === true,
    grace_days: data?.grace_days ?? 0,
  };
}

/** What erasing the workspace would remove. It changes nothing. */
export function fetchPlatformDeletedWorkspaceContents(
  tenantId: string,
  signal?: AbortSignal,
): Promise<PlatformWorkspaceContents> {
  return callErpPlatformFunction(
    'getPlatformDeletedWorkspaceContents',
    { tenant_id: tenantId },
    { read: true, tenantId, signal },
  );
}

export function restorePlatformTenant(
  tenantId: string,
): Promise<{ readonly name: string; readonly lost_host?: string }> {
  return callErpPlatformFunction('platformRestoreTenant', { tenant_id: tenantId }, { tenantId });
}

export function holdPlatformWorkspaceErasure(
  tenantId: string,
  hold: boolean,
  reason = '',
): Promise<{ readonly on_hold: boolean }> {
  return callErpPlatformFunction(
    'platformHoldWorkspaceErasure',
    { tenant_id: tenantId, hold, reason },
    { tenantId },
  );
}
