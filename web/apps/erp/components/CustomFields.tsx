import { useId, useMemo, useRef, useState } from 'react';
import { ListPlusIcon, PencilIcon } from 'lucide-react';
import { Btn, Field, useToast } from '@linearbits/sdk/ui';
import { updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import type { CustomFieldDraft } from '@erp/hooks/useCustomFieldDraft';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { EntityForm, FieldInput } from './EntityForm';
import type { FieldValueContext } from './FieldValue';
import { ErpGrid, ErpSection } from './PageKit';
import { RecordProperties } from './RecordProperties';
import { Sheet } from './Sheet';
import { useUnsavedChanges } from './UnsavedChanges';

const NO_CONTEXT: FieldValueContext = { refLabels: new Map(), fallbackCurrency: undefined };

/**
 * The company's own fields of a record, on a page of its own (a customer's
 * profile, an order): what they hold, and a form to change them. Nothing when
 * the company has none for this record type.
 */
export function CustomFieldsSection({
  entity,
  record,
  permission,
  className,
}: {
  readonly entity: string;
  readonly record: ErpRecord;
  /** What changing the record needs. */
  readonly permission: string;
  readonly className?: string | undefined;
}) {
  const fields = useCustomFields(entity);
  const can = useErpCan();
  const [editing, setEditing] = useState(false);
  const surface = useMemo<ErpEntitySurface>(
    () => ({
      id: 'custom-fields',
      entity,
      title: 'Your own fields',
      noun: 'Record',
      description: '',
      resource: entity.toLowerCase(),
      titleField: 'id',
      defaultSort: 'id',
      searchFields: [],
      fields,
    }),
    [entity, fields],
  );
  if (fields.length === 0 || !record.id) return null;
  const mayEdit = can(permission) && fields.some((field) => !field.readOnly);
  return (
    <ErpSection
      id="custom-fields"
      title="Your own fields"
      icon={ListPlusIcon}
      padded
      className={className}
      actions={
        mayEdit ? (
          <Btn
            size="xs"
            variant="quiet"
            icon={<PencilIcon className="size-3.5" />}
            onClick={() => setEditing(true)}
          >
            Edit
          </Btn>
        ) : undefined
      }
    >
      <RecordProperties key={record.id} surface={surface} record={record} context={NO_CONTEXT} />
      {editing && <EditSheet surface={surface} record={record} onClose={() => setEditing(false)} />}
    </ErpSection>
  );
}

function EditSheet({
  surface,
  record,
  onClose,
}: {
  readonly surface: ErpEntitySurface;
  readonly record: ErpRecord;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const toast = useToast();
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const save = async (values: Record<string, unknown>) => {
    if (savingRef.current) return;
    if (Object.keys(values).length === 0) {
      onClose();
      return;
    }
    savingRef.current = true;
    setSaving(true);
    setError(null);
    try {
      await updateEntity(surface.entity, record.id!, values);
      invalidateErpResources(`entity:${surface.entity}:`);
      toast.push('Saved', 'success');
      onClose();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'These fields could not be saved.');
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };
  return (
    <>
      <Sheet
        open
        busy={saving}
        onClose={() => {
          if (!savingRef.current && !saving) guard(onClose);
        }}
        title="Edit your own fields"
        footer={
          <>
            <Btn
              variant="quiet"
              disabled={saving}
              onClick={() => {
                if (!savingRef.current && !saving) guard(onClose);
              }}
            >
              Cancel
            </Btn>
            <Btn variant="primary" type="submit" form={formId} loading={saving}>
              Save
            </Btn>
          </>
        }
      >
        <EntityForm
          surface={surface}
          record={record}
          formId={formId}
          error={error}
          onDirtyChange={setDirty}
          onSubmit={(values) => void save(values)}
        />
      </Sheet>
      {prompt}
    </>
  );
}

/** The company's own fields to fill in, inside the form of a page that creates a record. */
export function CustomFieldInputs({
  custom,
  framed = true,
}: {
  readonly custom: CustomFieldDraft;
  /** Off inside a panel that already has a frame. */
  readonly framed?: boolean;
}) {
  if (custom.fields.length === 0) return null;
  const inputs = (
    <ErpGrid min="13rem">
      {custom.fields.map((field) => (
        <Field
          key={field.key}
          label={field.label}
          required={field.required === true}
          {...(field.hint ? { hint: field.hint } : {})}
        >
          <FieldInput
            field={field}
            isNew
            value={custom.draft[field.key] ?? ''}
            onChange={(value) => custom.set(field.key, String(value))}
          />
        </Field>
      ))}
    </ErpGrid>
  );
  if (!framed) return inputs;
  return (
    <ErpSection id="custom-fields" title="Your own fields" icon={ListPlusIcon} padded>
      {inputs}
    </ErpSection>
  );
}
