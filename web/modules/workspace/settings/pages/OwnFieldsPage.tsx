import { useRef, useState, type ReactNode } from 'react';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  ListPlusIcon,
  PencilIcon,
  PlusIcon,
  RotateCcwIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  Field,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import type { ErpCustomField } from '@erp-platform/api/customFields';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCompany, useErpRole } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useRegisteredModules } from '@erp/components/ErpRegistry';
import { OwnFieldSheet } from '../components/OwnFieldSheet';
import { errorText } from '../lib/common';
import {
  loadOwnFields,
  movedIds,
  OWN_FIELD_RECORDS,
  ownFieldRequest,
  ownFieldTypeLabel,
  type OwnFieldDraft,
} from '../lib/ownFields';
import { ownsWorkspace } from '../lib/workspaceOwner';

/**
 * `/erp/settings/own-fields`: the fields a company adds to its records, by
 * record type. A field that is no longer wanted is retired, not deleted: the
 * records keep what they hold for it.
 */
export default function OwnFieldsPage() {
  const toast = useToast();
  const role = useErpRole();
  const owner = ownsWorkspace(role ? [role] : []);
  const companies = useErpBootstrap().data?.companies.length ?? 0;
  const company = useErpCompany()?.name ?? 'this company';
  const modules = useRegisteredModules();
  const fields = useErpResource('settings:own-fields', loadOwnFields);
  const [picked, setPicked] = useQueryParam('record', '');
  const [sheet, setSheet] = useState<{ readonly field: ErpCustomField | null } | null>(null);
  const [retiring, setRetiring] = useState<ErpCustomField | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sheetError, setSheetError] = useState<string | null>(null);
  const addRef = useRef<HTMLButtonElement>(null);

  const all = fields.data ?? [];
  const shown = new Set(modules.flatMap((m) => (m.entities ?? []).map((s) => s.entity)));
  const records = OWN_FIELD_RECORDS.filter(
    ({ entity }) => shown.has(entity) || all.some((field) => field.entity === entity),
  );
  const record = records.find(({ entity }) => entity === picked) ?? records[0];
  const own = all.filter((field) => field.entity === record?.entity);
  const inUse = own.filter((field) => !field.retired);
  const retired = own.filter((field) => field.retired);
  const mayChange = (field: ErpCustomField) => field.company_id !== '' || owner;

  /** Runs one change; every form and list reads the fields again after it. */
  async function run(name: string, input: Record<string, unknown>, done: string) {
    setBusy(true);
    try {
      await callErpFunction(name, input);
      invalidateErpResources('settings:own-fields');
      invalidateErpResources('bootstrap');
      invalidateErpResources('entity:');
      toast.push(done, 'success');
      return null;
    } catch (cause) {
      return errorText(cause, 'The change was not saved. Try again.');
    } finally {
      setBusy(false);
    }
  }

  const save = async (draft: OwnFieldDraft) => {
    if (!record || !sheet) return;
    const failed = await run(
      'saveCustomField',
      ownFieldRequest(draft, record.entity, sheet.field),
      sheet.field ? 'Field saved' : `${draft.label.trim()} added to ${record.label.toLowerCase()}`,
    );
    setSheetError(failed);
    if (!failed) setSheet(null);
  };
  const setRetired = async (field: ErpCustomField, gone: boolean) => {
    setError(
      await run(
        'retireCustomField',
        { id: field.id, retired: gone },
        gone ? `${field.label} is no longer in use` : `${field.label} is back in use`,
      ),
    );
    setRetiring(null);
    addRef.current?.focus();
  };
  const move = async (index: number, by: -1 | 1) => {
    if (!record) return;
    setError(
      await run(
        'orderCustomFields',
        { entity: record.entity, ids: movedIds(inUse, index, by) },
        'Order saved',
      ),
    );
  };
  const open = (field: ErpCustomField | null) => {
    setSheetError(null);
    setSheet({ field });
  };

  const addButton = (
    <Btn
      ref={addRef}
      size="xs"
      variant="primary"
      icon={<PlusIcon className="size-3.5" />}
      onClick={() => open(null)}
    >
      Add a field
    </Btn>
  );

  return (
    <ErpPage
      size="small"
      icon={ListPlusIcon}
      eyebrow="Settings"
      title="Your own fields"
      description={`Add what ${company} needs to know that the standard forms do not ask.`}
      actions={
        <RefreshButton
          loading={fields.loading}
          onClick={fields.reload}
          updatedAt={fields.updatedAt}
        />
      }
    >
      <ErpStack className="max-w-4xl">
        {error && <ErpFormError>{error}</ErpFormError>}
        {fields.error && fields.data && (
          <LoadFailed
            quiet
            title="Could not refresh the fields"
            error={fields.error}
            onRetry={fields.reload}
          />
        )}
        {fields.error && !fields.data ? (
          <LoadFailed
            title="Could not load the fields"
            error={fields.error}
            onRetry={fields.reload}
          />
        ) : !fields.data || !record ? (
          <ErpSection padded>
            <ErpStack tight role="status" aria-label="Loading the fields">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </ErpStack>
          </ErpSection>
        ) : (
          <>
            <Field label="Fields on">
              <select
                className={cn(INPUT_CLS, 'erp-select max-w-sm')}
                value={record.entity}
                onChange={(event) => setPicked(event.target.value)}
              >
                {records.map(({ entity, label }) => {
                  const count = all.filter((f) => f.entity === entity && !f.retired).length;
                  return (
                    <option key={entity} value={entity}>
                      {count > 0 ? `${label} (${count})` : label}
                    </option>
                  );
                })}
              </select>
            </Field>
            {all.length === 0 ? (
              <EmptyStatePresentational
                icon={ListPlusIcon}
                title="Add your first field"
                description="A field you add appears on the form, the record, the list, the filters and the export."
              >
                {addButton}
              </EmptyStatePresentational>
            ) : (
              <ErpSection
                title={record.label}
                count={inUse.length}
                description="In the order the forms show them."
                actions={addButton}
              >
                {inUse.length === 0 ? (
                  <EmptyState
                    className="py-6"
                    icon={<ListPlusIcon />}
                    title="No fields of your own yet"
                    hint="Add one and it appears on the form, the record, the list, the filters and the export."
                  />
                ) : (
                  <ul aria-label={record.label} className="m-0 list-none divide-y divide-edge p-0">
                    {inUse.map((field, index) => (
                      <FieldRow key={field.id} field={field}>
                        {mayChange(field) ? (
                          <>
                            <Btn
                              size="xs"
                              variant="quiet"
                              aria-label={`Move ${field.label} up`}
                              title="Move up"
                              disabled={busy || index === 0}
                              icon={<ArrowUpIcon className="size-3.5" />}
                              onClick={() => void move(index, -1)}
                            />
                            <Btn
                              size="xs"
                              variant="quiet"
                              aria-label={`Move ${field.label} down`}
                              title="Move down"
                              disabled={busy || index === inUse.length - 1}
                              icon={<ArrowDownIcon className="size-3.5" />}
                              onClick={() => void move(index, 1)}
                            />
                            <Btn
                              size="xs"
                              variant="quiet"
                              aria-label={`Change ${field.label}`}
                              disabled={busy}
                              icon={<PencilIcon className="size-3.5" />}
                              onClick={() => open(field)}
                            >
                              Change
                            </Btn>
                            <Btn
                              size="xs"
                              variant="quiet"
                              aria-label={`Stop using ${field.label}`}
                              disabled={busy}
                              onClick={() => setRetiring(field)}
                            >
                              Stop using
                            </Btn>
                          </>
                        ) : (
                          <span className={cn(chromeText.xs, 'text-ink3')}>
                            Only a workspace owner can change it.
                          </span>
                        )}
                      </FieldRow>
                    ))}
                  </ul>
                )}
              </ErpSection>
            )}
            {retired.length > 0 && (
              <ErpSection
                title="No longer in use"
                count={retired.length}
                description="Off the forms and lists. The records keep what they hold, and the export still has it."
              >
                <ul
                  aria-label="No longer in use"
                  className="m-0 list-none divide-y divide-edge p-0"
                >
                  {retired.map((field) => (
                    <FieldRow key={field.id} field={field}>
                      {mayChange(field) && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          aria-label={`Bring back ${field.label}`}
                          disabled={busy}
                          icon={<RotateCcwIcon className="size-3.5" />}
                          onClick={() => void setRetired(field, false)}
                        >
                          Bring back
                        </Btn>
                      )}
                    </FieldRow>
                  ))}
                </ul>
              </ErpSection>
            )}
          </>
        )}
      </ErpStack>
      {sheet && record && (
        <OwnFieldSheet
          key={sheet.field?.id ?? 'new'}
          field={sheet.field}
          recordLabel={record.label}
          offerAllCompanies={owner && companies > 1}
          saving={busy}
          error={sheetError}
          onSave={(draft) => void save(draft)}
          onClose={() => setSheet(null)}
        />
      )}
      {retiring && (
        <ConfirmDialog
          open
          title={`Stop using “${retiring.label}”?`}
          body="It leaves the forms, lists and filters. What the records already hold is kept, and you can bring the field back."
          confirmLabel="Stop using it"
          busy={busy}
          onConfirm={() => void setRetired(retiring, true)}
          onClose={() => setRetiring(null)}
        />
      )}
    </ErpPage>
  );
}

function FieldRow({
  field,
  children,
}: {
  readonly field: ErpCustomField;
  readonly children?: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 p-[var(--erp-panel-pad,0.75rem)]">
      <div className="min-w-0 flex-1 basis-60">
        <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-1.5 text-ink')}>
          <span className="font-medium [overflow-wrap:anywhere]">{field.label}</span>
          {field.required && (
            <Chip tone="accent" icon={null}>
              Has to be filled in
            </Chip>
          )}
          {field.in_list && (
            <Chip tone="muted" icon={null}>
              In the list
            </Chip>
          )}
          {field.company_id === '' && (
            <Chip tone="muted" icon={null}>
              Every company
            </Chip>
          )}
        </p>
        <p className={cn(chromeText.xs, 'm-0 text-ink3 [overflow-wrap:anywhere]')}>
          {[
            field.type === 'choice'
              ? `${ownFieldTypeLabel(field.type)}: ${field.options.join(', ')}`
              : ownFieldTypeLabel(field.type),
            field.help,
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-1" data-print="hide">
        {children}
      </div>
    </li>
  );
}
