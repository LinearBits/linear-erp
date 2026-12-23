import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { PencilIcon, PlusIcon, SaveIcon, Trash2Icon, XIcon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { resourceLabel, roleLabel, summarizePermissions, type PermissionLine } from '../roles';
import { errorText } from '../lib/format';
import { isSystemRole, roleName, text } from '../lib/roleRecords';
import { DetailList } from '../ui/DetailList';
import { GrantList } from '../ui/GrantList';

const EDITABLE_ACTIONS = [
  'view',
  'create',
  'edit',
  'delete',
  'approve',
  'export',
  'manage',
] as const;

interface GrantDraft {
  readonly resource: string;
  readonly action: string;
}

async function loadPermissions(role: ErpRecord, signal: AbortSignal): Promise<PermissionLine[]> {
  const id = String(role.id ?? '');
  const full = await getEntity('Role', id, signal);
  const lines = summarizePermissions(full['permissions']);
  if (lines.length > 0 || isSystemRole(role)) return lines;
  const custom = await callErpFunction<{ readonly permissions?: unknown } | null>(
    'getCustomRolePermissions',
    { role_id: id },
    signal,
  );
  return summarizePermissions(custom?.permissions);
}

function linesToDrafts(lines: readonly PermissionLine[]): GrantDraft[] {
  return lines.flatMap((line) =>
    line.actions.map((action) => ({ resource: line.resource, action })),
  );
}

const grantKey = (grant: GrantDraft) => `${grant.resource}:${grant.action}`;

function sameGrants(a: readonly GrantDraft[], b: readonly GrantDraft[]): boolean {
  const keys = new Set(a.map(grantKey));
  return keys.size === new Set(b.map(grantKey)).size && b.every((g) => keys.has(grantKey(g)));
}

const leaveNow = (leave: () => void) => leave();

/**
 * One role's facts and grants, with editing and deletion for a custom role.
 * `onDirtyChange` reports an unsaved permission draft, and `guard` asks before
 * Cancel drops it (the sheet around it guards its own close).
 */
export function RoleDetail({
  role,
  onDeleted,
  onUpdated,
  onDirtyChange,
  guard = leaveNow,
}: {
  readonly role: ErpRecord;
  readonly onDeleted: () => void;
  readonly onUpdated: () => void;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
  readonly guard?: ((leave: () => void) => void) | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const system = isSystemRole(role);
  const roleId = String(role.id ?? '');
  const canEdit = !system && can('roles:edit');
  const canDelete = !system && can('roles:delete');
  const permissions = useErpResource(`access:role:${roleId}`, (signal) =>
    loadPermissions(role, signal),
  );
  const lines = permissions.data ?? [];
  const base = text(role['base_role_type']);
  const description = text(role['description']);

  const [editing, setEditing] = useState(false);
  const [drafts, setDrafts] = useState<readonly GrantDraft[]>([]);
  const [newResource, setNewResource] = useState('');
  const [newAction, setNewAction] = useState<string>('view');
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const grantsHeadingId = useId();
  const resourceRef = useRef<HTMLInputElement>(null);
  const draftListRef = useRef<HTMLUListElement>(null);
  useFocusRescue(draftListRef, { rows: 'li', fallback: resourceRef });
  const dirty = editing && !sameGrants(drafts, linesToDrafts(lines));

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);

  const startEditing = () => {
    setDrafts(linesToDrafts(lines));
    setActionError(null);
    setEditing(true);
  };

  const addGrant = (e: FormEvent) => {
    e.preventDefault();
    const res = newResource.trim().toLowerCase();
    const act = newAction.trim().toLowerCase();
    if (!res || !act) return;
    const grant = { resource: res, action: act };
    if (drafts.some((d) => grantKey(d) === grantKey(grant))) {
      announce(`${grantKey(grant)} is already in the list`);
      return;
    }
    setDrafts([...drafts, grant]);
    setNewResource('');
    announce(`Added ${grantKey(grant)}`);
  };

  const removeGrant = (grant: GrantDraft) => {
    setDrafts(drafts.filter((d) => d !== grant));
    announce(`Removed ${grantKey(grant)}`);
  };

  const savePermissions = async () => {
    setSaving(true);
    setActionError(null);
    try {
      await callErpFunction('updateCustomRolePermissions', {
        role_id: roleId,
        permissions: drafts.map((d) => ({
          resource: d.resource,
          action: d.action,
          granted: true,
        })),
      });
      invalidateErpResources('access:role:');
      invalidateErpResources('entity:Role:');
      invalidateErpResources('access:matrix');
      invalidateErpResources('access:assignments:custom-roles');
      permissions.reload();
      onUpdated();
      setEditing(false);
      toast.push('Custom role permissions updated.', 'success');
    } catch (err) {
      setActionError(errorText(err, 'Could not update role permissions.'));
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    setDeleting(true);
    setActionError(null);
    try {
      await callErpFunction('deleteCustomRole', { role_id: roleId });
      invalidateErpResources('access:role:');
      invalidateErpResources('entity:Role:');
      invalidateErpResources('access:matrix');
      invalidateErpResources('access:assignments:custom-roles');
      setConfirmDelete(false);
      toast.push(`Deleted custom role "${roleName(role)}".`, 'success');
      onDeleted();
    } catch (err) {
      setActionError(errorText(err, 'Could not delete custom role.'));
      setConfirmDelete(false);
    } finally {
      setDeleting(false);
    }
  };

  return (
    <ErpStack className={chromeText.sm}>
      {description && <p className="text-ink2">{description}</p>}
      <DetailList
        items={[
          { label: 'Type', value: system ? 'Built in' : 'Custom' },
          base ? { label: 'Based on', value: roleLabel(base) } : null,
          { label: 'Status', value: role['is_active'] === false ? 'Inactive' : 'Active' },
        ]}
      />

      {actionError && <ErpFormError>{actionError}</ErpFormError>}

      {(canEdit || canDelete) && (
        <div className="flex flex-wrap items-center gap-2 border-y border-edge py-2.5">
          {canEdit && !editing && (
            <Btn
              size="sm"
              variant="quiet"
              icon={<PencilIcon className="size-3.5" />}
              disabled={!permissions.data}
              onClick={startEditing}
            >
              Edit permissions
            </Btn>
          )}
          {canDelete && (
            <Btn
              size="sm"
              variant="danger"
              icon={<Trash2Icon className="size-3.5" />}
              disabled={deleting}
              onClick={() => setConfirmDelete(true)}
            >
              Delete custom role
            </Btn>
          )}
        </div>
      )}

      {editing ? (
        <ErpStack as="section" tight aria-label="Edit custom role permissions">
          <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Edit permission grants</h3>
          <form
            onSubmit={addGrant}
            className="grid gap-2 sm:grid-cols-[1fr_auto_auto] sm:items-end"
          >
            <Field label="Resource" hint="The area's code, as in the matrix.">
              <TextInput
                ref={resourceRef}
                autoComplete="off"
                spellCheck={false}
                value={newResource}
                onChange={(e) => setNewResource(e.target.value)}
                placeholder="e.g. invoices, products, pos"
              />
            </Field>
            <Field label="Action">
              <select
                className={INPUT_CLS}
                value={newAction}
                onChange={(e) => setNewAction(e.target.value)}
              >
                {EDITABLE_ACTIONS.map((a) => (
                  <option key={a} value={a}>
                    {humanize(a)}
                  </option>
                ))}
              </select>
            </Field>
            <Btn type="submit" variant="quiet" size="sm" icon={<PlusIcon className="size-3.5" />}>
              Add
            </Btn>
          </form>

          {drafts.length === 0 ? (
            <p className="text-ink3">No grants selected. Add at least one resource grant above.</p>
          ) : (
            <ul
              ref={draftListRef}
              aria-label="Grants to save"
              className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
            >
              {drafts.map((grant) => {
                const key = grantKey(grant);
                return (
                  <li
                    key={key}
                    className="flex items-center justify-between gap-2 px-[var(--erp-cell-x,0.75rem)] py-0.5"
                  >
                    <span className="min-w-0 flex-1 text-ink">
                      {resourceLabel(grant.resource)}{' '}
                      <span className="font-mono text-xs text-ink3">({key})</span>
                    </span>
                    <button
                      tabIndex={0}
                      type="button"
                      onClick={() => removeGrant(grant)}
                      className={cn(
                        focusRing,
                        RADIUS_CTRL,
                        'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad',
                      )}
                      aria-label={`Remove ${key}`}
                      title={`Remove ${key}`}
                    >
                      <XIcon className="size-3.5" aria-hidden="true" />
                    </button>
                  </li>
                );
              })}
            </ul>
          )}

          <div className="flex flex-wrap items-center gap-2">
            <Btn
              variant="primary"
              size="sm"
              loading={saving}
              icon={<SaveIcon className="size-3.5" />}
              onClick={() => void savePermissions()}
            >
              Save permissions
            </Btn>
            <Btn
              variant="ghost"
              size="sm"
              disabled={saving}
              onClick={() => guard(() => setEditing(false))}
            >
              Cancel
            </Btn>
          </div>
        </ErpStack>
      ) : (
        <ErpStack as="section" tight aria-labelledby={grantsHeadingId}>
          <h3 id={grantsHeadingId} className={cn(chromeText.sm, 'font-semibold text-ink')}>
            What it can do
          </h3>
          {permissions.error && !permissions.data ? (
            <LoadFailed
              what="its permissions"
              error={permissions.error}
              onRetry={permissions.reload}
            />
          ) : permissions.loading && !permissions.data ? (
            <div role="status" className="flex flex-col gap-2" aria-label="Loading permissions">
              {[0, 1, 2].map((row) => (
                <Skeleton key={row} className="h-5 w-full" />
              ))}
            </div>
          ) : lines.length === 0 ? (
            <p className="text-ink3">
              {system
                ? 'A built-in role: its access is set by LinearBits and is the same in every workspace.'
                : 'This role grants nothing yet.'}
            </p>
          ) : (
            <GrantList
              label="What it can do"
              lines={lines.map((line) => ({ ...line, label: resourceLabel(line.resource) }))}
            />
          )}
        </ErpStack>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title={`Delete custom role "${roleName(role)}"?`}
        body="This archives the custom role and removes it from future assignments. Existing users with other roles keep their access."
        confirmLabel="Delete role"
        busy={deleting}
        onConfirm={() => void handleDelete()}
        onClose={() => setConfirmDelete(false)}
      />
    </ErpStack>
  );
}
