import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** Applies one patch to every merged record of an assignment, in turn. */
export async function updateAssignments(
  ids: readonly string[],
  patch: Record<string, unknown>,
): Promise<void> {
  for (const id of ids) {
    await callErpFunction('updateUserRoleAssignment', { assignment_id: id, ...patch });
  }
}

/** Drops every cached read an assignment change can alter. */
export function refreshAssignments(): void {
  invalidateErpResources('access:assignments');
  invalidateErpResources('access:people');
  invalidateErpResources('access:person');
}
