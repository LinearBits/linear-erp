import {
  isRecordLocked,
  recordStatus,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { getEntityLifecycle } from '@erp-platform/api/client';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { archiveRecordAction, restoreRecordAction } from './entityActions';
import { useReviewResource } from './useReviewResource';

/**
 * What the viewer may do to a list's records: the surface's own steps, Archive
 * where a record cannot be deleted, and Restore on an archived one.
 * `wantsArchived` is the list's `?archived=1`.
 */
export function useEntityRowActions(surface: ErpEntitySurface, wantsArchived: boolean) {
  const can = useErpCan();
  const hasDeletePermission = can(`${surface.resource}:delete`);
  const hasArchivePermission = can(`${surface.resource}:update`);
  const lifecycle = useReviewResource(
    (surface.allowDelete && (hasDeletePermission || hasArchivePermission)) || wantsArchived
      ? `entity-lifecycle:${surface.entity}`
      : null,
    (signal) => getEntityLifecycle(surface.entity, signal),
  );
  const archivable = lifecycle.data?.archivable === true;
  // A link can ask for archived records on a list whose records are never archived.
  const showArchived = wantsArchived && lifecycle.data?.archivable !== false;
  const mayEdit = surface.allowEdit === true && can(`${surface.resource}:update`);
  const mayDelete = hasDeletePermission && lifecycle.data?.can_delete === true;
  const configuredActions = surface.actions ?? [];
  const defaultArchive =
    hasArchivePermission &&
    lifecycle.data?.can_delete === false &&
    archivable &&
    !configuredActions.some((action) => action.id === 'archive')
      ? archiveRecordAction(surface.entity, surface.noun)
      : null;
  const defaultRestore =
    hasArchivePermission &&
    archivable &&
    !configuredActions.some((action) => action.id === 'restore')
      ? restoreRecordAction(surface.entity, surface.noun)
      : null;
  const actions = [
    ...configuredActions,
    ...(defaultArchive ? [defaultArchive] : []),
    ...(defaultRestore ? [defaultRestore] : []),
  ].filter((action) => can(action.permission ?? `${surface.resource}:edit`));
  const mayRestore = defaultRestore !== null && actions.includes(defaultRestore);
  const canRemoveRecord = (record: ErpRecord) =>
    !isRecordLocked(surface, record) &&
    (!surface.deletableIn || surface.deletableIn.includes(recordStatus(surface, record)));
  const actionAvailable = useActionAvailable();
  const statusActionsFor = (record: ErpRecord) => {
    // An archived or soft-deleted record is out of use: bringing it back is the one step it takes.
    if (
      record.archived === true ||
      (typeof record['deleted_at'] === 'string' && record['deleted_at'].trim() !== '')
    )
      return actions.filter((a) => a === defaultRestore);
    const current = recordStatus(surface, record);
    return actions.filter(
      (a) =>
        a !== defaultRestore &&
        (!a.from || a.from.includes(current)) &&
        (a !== defaultArchive || canRemoveRecord(record)),
    );
  };
  return {
    showArchived,
    archivable,
    mayEdit,
    mayDelete,
    actions,
    // Restore is for archived rows, so it takes a column only where those are listed.
    columnActions: showArchived ? actions : actions.filter((a) => a !== defaultRestore),
    batchActions: actions.filter((action) => !action.input && action.reason?.required !== true),
    mayBulk:
      defaultArchive !== null ||
      configuredActions.length > 0 ||
      mayDelete ||
      (showArchived && mayRestore),
    canEditRecord: (record: ErpRecord) => mayEdit && !isRecordLocked(surface, record),
    canDeleteRecord: (record: ErpRecord) => mayDelete && canRemoveRecord(record),
    actionAvailable,
    statusActionsFor,
    actionsFor: (record: ErpRecord) =>
      statusActionsFor(record).filter((action) => actionAvailable(action, record)),
  };
}
