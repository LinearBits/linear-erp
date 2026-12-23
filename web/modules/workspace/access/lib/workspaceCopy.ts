import { apiUrl } from '@linearbits/shared/api/request';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { formatDay } from './format';

export const WORKSPACE_COPIES_KEY = 'access:security:workspace-copies';

type WorkspaceCopyStatus = 'queued' | 'running' | 'ready' | 'failed' | 'expired';

/** A full copy of the workspace that was asked for (`listWorkspaceExports`). */
export interface WorkspaceCopy {
  readonly id: string;
  readonly status: WorkspaceCopyStatus;
  readonly created_at: string;
  readonly requested_by?: string;
  readonly size_bytes?: number;
  readonly record_count?: number;
  readonly file_count?: number;
  readonly files_missing?: number;
  readonly error?: string;
  readonly expires_at?: string;
}

interface WorkspaceCopies {
  readonly copies: readonly WorkspaceCopy[];
  /** Days the owner can bring a deleted workspace back. */
  readonly restoreDays: number;
}

export async function listWorkspaceCopies(signal: AbortSignal): Promise<WorkspaceCopies> {
  const data = await callErpFunction<{
    exports?: WorkspaceCopy[] | null;
    restore_grace_days?: number;
  } | null>('listWorkspaceExports', {}, signal);
  return { copies: data?.exports ?? [], restoreDays: Number(data?.restore_grace_days) || 0 };
}

export function useWorkspaceCopies(): ErpResource<WorkspaceCopies> {
  return useErpResource(WORKSPACE_COPIES_KEY, listWorkspaceCopies);
}

export function requestWorkspaceCopy(): Promise<WorkspaceCopy> {
  return callErpFunction<WorkspaceCopy>('requestWorkspaceExport', {});
}

/** A link that starts the download; it works for a few minutes. */
export async function workspaceCopyLink(id: string): Promise<string> {
  const data = await callErpFunction<{ url?: string } | null>('getWorkspaceExportLink', { id });
  if (!data?.url) throw new Error('The server gave no download link.');
  return apiUrl(data.url);
}

/** Whether the server is still working on it. */
export function isBeingMade(copy: WorkspaceCopy): boolean {
  return copy.status === 'queued' || copy.status === 'running';
}

function size(bytes: number): string {
  const mb = bytes / (1024 * 1024);
  if (mb >= 1024) return `${formatDecimal(mb / 1024, 1)} GB`;
  return mb >= 0.1 ? `${formatDecimal(mb, 1)} MB` : `${formatCount(Math.ceil(bytes / 1024))} KB`;
}

const count = (n: number, one: string, many: string) => `${formatCount(n)} ${n === 1 ? one : many}`;

/** "12,480 records · 310 files · 84.2 MB". */
export function copyContents(copy: WorkspaceCopy): string {
  return [
    copy.record_count === undefined ? '' : count(copy.record_count, 'record', 'records'),
    copy.file_count ? count(copy.file_count, 'file', 'files') : '',
    copy.size_bytes ? size(copy.size_bytes) : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/** What deleting the workspace today would mean for bringing it back. */
export function restoreUntilText(days: number): string {
  if (!days) return 'You can bring it back from your list of workspaces for a while.';
  const until = new Date();
  until.setDate(until.getDate() + days);
  return `You can bring it back from your list of workspaces until ${formatDay(until.toISOString())}. After that its data can be erased for good.`;
}
