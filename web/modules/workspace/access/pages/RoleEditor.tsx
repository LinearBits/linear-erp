import { useEffect, useRef, useState } from 'react';
import { SaveIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { errorText } from '../lib/format';
import {
  areaChanges,
  roleSettingsPayload,
  sameSettings,
  type RoleSettings,
} from '../lib/roleRules';
import { RoleFieldsTab } from '../components/RoleFieldsTab';
import { RoleNeverTab } from '../components/RoleNeverTab';
import { PairWarning } from '../components/PairWarning';
import { RolePermissionsTab } from '../components/RolePermissionsTab';
import { RoleRecordsTab } from '../components/RoleRecordsTab';

type Tab = 'permissions' | 'records' | 'fields' | 'never';

/** The tab a refused setting is on, by the field the server names. */
const TAB_OF: Readonly<Record<string, Tab>> = {
  permissions: 'permissions',
  data_scope: 'records',
  field_rules: 'fields',
  restrictions: 'never',
};

function refusedTab(err: unknown): Tab | undefined {
  const details = err instanceof ErpApiError ? err.details : undefined;
  const field =
    details && typeof details === 'object' ? (details as Record<string, unknown>)['field'] : '';
  return typeof field === 'string' ? TAB_OF[field] : undefined;
}

/** Everything that lists or resolves roles, after one changes. */
export function refreshRoles(): void {
  invalidateErpResources('access:role:');
  invalidateErpResources('entity:Role:');
  invalidateErpResources('access:matrix');
  invalidateErpResources('access:assignments:custom-roles');
}

/** Changes what a custom role allows, whose records it reaches, and what it hides. */
export function RoleEditor({
  roleId,
  baseRoleType,
  baseLabel,
  settings,
  onSaved,
  onCancel,
  onDirtyChange,
}: {
  readonly roleId: string;
  readonly baseRoleType: string;
  readonly baseLabel: string;
  readonly settings: RoleSettings;
  readonly onSaved: () => void;
  readonly onCancel: () => void;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const [initial] = useState(settings);
  const [draft, setDraft] = useState(settings);
  const [tab, setTab] = useState<Tab>('permissions');
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = !sameSettings(draft, initial);

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);

  const save = async () => {
    if (savingRef.current || saving) return;
    savingRef.current = true;
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('updateCustomRolePermissions', {
        role_id: roleId,
        ...roleSettingsPayload(draft),
      });
      refreshRoles();
      toast.push('The role is saved. It applies to everyone who holds it.', 'success');
      onSaved();
    } catch (err) {
      setError(errorText(err, 'Could not save the role.'));
      // The page behind the draft reads the newer role, so that Cancel shows it.
      if (err instanceof ErpApiError && err.status === 412) refreshRoles();
      const refused = refusedTab(err);
      if (refused) setTab(refused);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const shared = { settings: draft, disabled: saving, onChange: setDraft };
  return (
    <ErpStack as="section" tight aria-label="Edit the role">
      <Segments
        label="What to edit"
        value={tab}
        onChange={setTab}
        options={[
          { value: 'permissions', label: 'Permissions', count: areaChanges(draft).length },
          { value: 'records', label: 'Records' },
          { value: 'fields', label: 'Fields', count: draft.fields.length },
          { value: 'never', label: 'Never allow', count: draft.never.length },
        ]}
      />
      {error && <ErpFormError>{error}</ErpFormError>}
      {tab === 'permissions' && <RolePermissionsTab {...shared} baseLabel={baseLabel} />}
      {tab === 'records' && <RoleRecordsTab {...shared} />}
      {tab === 'fields' && <RoleFieldsTab {...shared} />}
      {tab === 'never' && <RoleNeverTab {...shared} />}
      <PairWarning
        who="Whoever holds this role"
        question={{
          base_role_type: baseRoleType,
          permissions: draft.permissions,
          restrictions: draft.never,
        }}
      />
      <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2.5">
        <Btn
          variant="primary"
          size="sm"
          loading={saving}
          disabled={!dirty}
          icon={<SaveIcon className="size-3.5" />}
          onClick={() => void save()}
        >
          Save the role
        </Btn>
        <Btn variant="ghost" size="sm" disabled={saving} onClick={onCancel}>
          Cancel
        </Btn>
      </div>
    </ErpStack>
  );
}
