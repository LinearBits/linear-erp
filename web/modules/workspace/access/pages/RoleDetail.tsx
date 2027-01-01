import { useId, useRef, useState } from 'react';
import { PencilIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId, useErpRole } from '@erp/hooks/useErpSession';
import { isWorkspaceOwner } from '../lib/workspaceAdmin';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { roleLabel, summarizePermissions, type PermissionLine } from '../lib/roles';
import { errorText } from '../lib/format';
import { resourceLabel } from '../lib/permissionAreas';
import { isSystemRole, roleName, text } from '../lib/roleRecords';
import {
  areaChanges,
  fieldsSentence,
  neverLabel,
  parseRoleSettings,
  recordsSentence,
  type RoleSettings,
} from '../lib/roleRules';
import { DetailList } from '../components/DetailList';
import { GrantList } from '../components/GrantList';
import { PairWarning } from '../components/PairWarning';
import { refreshRoles, RoleEditor } from './RoleEditor';

interface RoleAccess {
  /** A built-in role's grants. */
  readonly lines: readonly PermissionLine[];
  /** A custom role's own settings. */
  readonly settings: RoleSettings | null;
}

async function loadAccess(role: ErpRecord, signal: AbortSignal): Promise<RoleAccess> {
  const id = String(role.id ?? '');
  if (isSystemRole(role)) {
    const full = await getEntity('Role', id, signal);
    return { lines: summarizePermissions(full['permissions']), settings: null };
  }
  const custom = await callErpFunction<Record<string, unknown> | null>(
    'getCustomRolePermissions',
    { role_id: id },
    signal,
  );
  return { lines: [], settings: parseRoleSettings(custom) };
}

const leaveNow = (leave: () => void) => leave();

/** What a custom role adds to, and leaves out of, the built-in one it is based on. */
function CustomGrants({
  settings,
  baseLabel,
}: {
  readonly settings: RoleSettings;
  readonly baseLabel: string;
}) {
  const changes = areaChanges(settings);
  const allows = changes.filter((c) => c.allows.length > 0);
  const refuses = changes.filter((c) => c.refuses.length > 0);
  if (changes.length === 0) {
    return <p className="text-ink3">{`It allows what ${baseLabel} allows.`}</p>;
  }
  return (
    <>
      {allows.length > 0 && (
        <GrantList
          label="What it can do"
          lines={allows.map((c) => ({ ...c, actions: c.allows }))}
        />
      )}
      {refuses.length > 0 && (
        <>
          <p className={cn(chromeText.xs, 'text-ink3')}>{`Left out of ${baseLabel}`}</p>
          <GrantList
            label="What it leaves out"
            change="removed"
            lines={refuses.map((c) => ({ ...c, actions: c.refuses }))}
          />
        </>
      )}
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {`Everything else works as it does for ${baseLabel}.`}
      </p>
    </>
  );
}

/**
 * One role's facts and grants, with editing and deletion for a custom role.
 * `onDirtyChange` reports an unsaved draft, and `guard` asks before Cancel
 * drops it (the sheet around it guards its own close).
 */
export function RoleDetail({
  role,
  onDeleted,
  onUpdated,
  onDirtyChange,
  blocked = false,
  guard = leaveNow,
}: {
  readonly role: ErpRecord;
  readonly onDeleted: () => void;
  readonly onUpdated: () => void;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
  readonly blocked?: boolean;
  readonly guard?: ((leave: () => void) => void) | undefined;
}) {
  const can = useErpCan();
  const callerRole = useErpRole();
  const activeCompanyId = useErpCompanyId();
  const toast = useToast();
  const system = isSystemRole(role);
  const roleId = String(role.id ?? '');
  const base = text(role['base_role_type']);
  const roleCompanyId = text(role['company_id']);
  const callerOwnsWorkspace = isWorkspaceOwner(callerRole);
  // A company_admin can manage only custom roles scoped to their own company
  // and based on a non-admin role (matching backend custom_roles_validate.go).
  const inCallerScope =
    callerOwnsWorkspace ||
    (Boolean(roleCompanyId) &&
      roleCompanyId === activeCompanyId &&
      !isWorkspaceOwner(base) &&
      base.toLowerCase() !== 'company_admin');
  const canEdit = !system && inCallerScope && can('roles:edit');
  const canDelete = !system && inCallerScope && can('roles:delete');
  const access = useReviewResource(`access:role:${roleId}`, (signal) => loadAccess(role, signal));
  const error = access.lastError || access.error;
  const ready = !blocked && !access.loading && !error && Boolean(access.data);
  const settings = access.data?.settings ?? null;
  const lines = access.data?.lines ?? [];
  const baseLabel = base ? roleLabel(base) : 'an empty role';
  const description = text(role['description']);

  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const deletingRef = useRef(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const grantsHeadingId = useId();
  if (confirmDelete && !deleting && (!ready || !canDelete)) setConfirmDelete(false);

  const handleDelete = async () => {
    if (!canDelete || !ready || deletingRef.current || !confirmDelete) return;
    deletingRef.current = true;
    setDeleting(true);
    setActionError(null);
    try {
      await callErpFunction('deleteCustomRole', { role_id: roleId });
      refreshRoles();
      setConfirmDelete(false);
      toast.push(`Deleted custom role "${roleName(role)}".`, 'success');
      onDeleted();
    } catch (err) {
      setActionError(errorText(err, 'Could not delete custom role.'));
      setConfirmDelete(false);
    } finally {
      deletingRef.current = false;
      setDeleting(false);
    }
  };

  const hides = settings ? fieldsSentence(settings) : '';
  return (
    <ErpStack className={chromeText.sm}>
      {description && <p className="text-ink2">{description}</p>}
      <DetailList
        items={[
          { label: 'Type', value: system ? 'Built in' : 'Custom' },
          base ? { label: 'Based on', value: roleLabel(base) } : null,
          { label: 'Status', value: role['is_active'] === false ? 'Inactive' : 'Active' },
          settings ? { label: 'Works with', value: recordsSentence(settings) } : null,
          hides ? { label: 'Fields', value: hides } : null,
          settings && settings.never.length > 0
            ? { label: 'Never allows', value: settings.never.map(neverLabel).join(', ') }
            : null,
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
              disabled={!settings || !ready}
              onClick={() => {
                setActionError(null);
                setEditing(true);
              }}
            >
              Edit the role
            </Btn>
          )}
          {canDelete && (
            <Btn
              size="sm"
              variant="danger"
              icon={<Trash2Icon className="size-3.5" />}
              disabled={deleting || !ready}
              onClick={() => setConfirmDelete(true)}
            >
              Delete custom role
            </Btn>
          )}
        </div>
      )}

      {editing && settings && canEdit ? (
        <fieldset disabled={!ready} className="m-0 min-w-0 border-0 p-0">
          {!ready && <ErpFormError>Refresh role permissions before saving.</ErpFormError>}
          <RoleEditor
            roleId={roleId}
            baseRoleType={base}
            baseLabel={baseLabel}
            settings={settings}
            onDirtyChange={onDirtyChange}
            onSaved={() => {
              setEditing(false);
              access.reload();
              onUpdated();
            }}
            onCancel={() => guard(() => setEditing(false))}
          />
        </fieldset>
      ) : (
        <ErpStack as="section" tight aria-labelledby={grantsHeadingId}>
          <h3 id={grantsHeadingId} className={cn(chromeText.sm, 'font-semibold text-ink')}>
            What it can do
          </h3>
          {error ? (
            <LoadFailed what="its permissions" error={error} onRetry={access.reload} />
          ) : access.loading && !access.data ? (
            <div role="status" className="flex flex-col gap-2" aria-label="Loading permissions">
              {[0, 1, 2].map((row) => (
                <Skeleton key={row} className="h-5 w-full" />
              ))}
            </div>
          ) : settings ? (
            <>
              <CustomGrants settings={settings} baseLabel={baseLabel} />
              <PairWarning
                who="Whoever holds this role"
                question={{ roles: [{ role_type: base, role_id: roleId }] }}
              />
            </>
          ) : lines.length === 0 ? (
            <p className="text-ink3">
              A built-in role: its access is set by LinearBits and is the same in every workspace.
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
        open={confirmDelete && ready && canDelete}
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
