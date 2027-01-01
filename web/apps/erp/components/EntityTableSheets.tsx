import { useState, type ReactNode } from 'react';
import { PencilIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogTemplateRail,
  Field,
  TextArea,
  TextConfirmDialog,
} from '@linearbits/sdk/ui';
import { useRecordTemplates } from './useRecordTemplates';
import { shortcutHint } from '@/lib/utils/keyboard';
import {
  coerceFormValue,
  type ErpActionInput,
  type ErpEntityAction,
  type ErpEntitySurface,
  type ErpRecord,
  nounInSentence,
} from '@erp/kit/entity';
import { actionConfirmTitle, pluralNoun, skippedNote } from '@erp/kit/actionRules';
import { deleteEntity } from '@erp-platform/api/client';
import { EditPaginationBar } from './EditPaginationBar';
import { EntityDetailBody, type SheetPagination } from './EntityDetailBody';
import { EntityForm, FieldInput } from './EntityForm';
import { ErpFormError } from './ErpFormError';
import type { FieldValueContext } from './FieldValue';
import { ConfirmDialog, Sheet } from './Sheet';
import { LoadErrorNotice } from './EntityTableBoardAndGrid';
import { AutomationsSheet } from './RecordAutomationBar';
import { RecordGone } from './RecordLoadFailed';
import { errorText, type SheetState } from './useEntityTableParams';

/** Records about a person: deleting one asks for its name, since nobody can bring it back. */
const PERSON_RECORDS = new Set(['EmployeeDocument', 'EmploymentContract', 'JobApplication']);

interface EntityTableSheetsProps {
  surface: ErpEntitySurface;
  sheet: SheetState;
  openRecord: ErpRecord | null;
  fullRecordHasData: boolean;
  fullRecordError: string | null;
  fullRecordErrorStatus: number | null;
  recordLoading: boolean;
  recordUnavailable: boolean;
  busyAction: string | null;
  reason: string;
  actionValue: string | boolean;
  saving: boolean;
  formId: string;
  formError: string | null;
  formDirtyCount?: number | undefined;
  mayCreateInForm: boolean;
  context: FieldValueContext;
  unsavedPrompt: ReactNode;
  bulkConfirm: {
    readonly action: ErpEntityAction | null;
    readonly skipped?: number | undefined;
  } | null;
  selectedCount: number;
  bulkBusy: string | null;
  automationsTarget: {
    readonly recordId?: string | undefined;
    readonly recordLabel?: string | undefined;
    readonly record?: ErpRecord | undefined;
  } | null;
  pendingDelete: ErpRecord | null;
  deleting: boolean;
  eligibleActions?: readonly ErpEntityAction[] | undefined;
  pagination?: SheetPagination | null | undefined;
  recordTitle: (record: ErpRecord) => string;
  canDeleteRecord: (record: ErpRecord) => boolean;
  canEditRecord: (record: ErpRecord) => boolean;
  actionButtons: (record: ErpRecord, size: 'xs' | 'sm') => ReactNode;
  onCloseSheet: () => void;
  onSetSheet: (state: SheetState) => void;
  onBackToRecord: (record: ErpRecord) => void;
  onSetReason: (value: string) => void;
  onSetActionValue: (value: string | boolean) => void;
  onSetFormDirty: (dirty: boolean, changedCount?: number) => void;
  onClearRecordParam: () => void;
  onReloadFullRecord: () => void;
  onStartAction?:
    | ((record: ErpRecord, action: ErpEntityAction, preview?: boolean) => void)
    | undefined;
  onRunAction: (record: ErpRecord, action: ErpEntityAction, input: ErpActionInput) => Promise<void>;
  onSaveForm: (payload: Record<string, unknown>) => Promise<void>;
  onRequestDelete: (record: ErpRecord) => void;
  onCloseDelete: () => void;
  onConfirmDelete: () => Promise<void>;
  onRunBulk: (
    label: string,
    work: (record: ErpRecord) => Promise<unknown>,
    action?: ErpEntityAction | null,
  ) => Promise<void>;
  onCloseBulkConfirm: () => void;
  onSetAutomationsTarget: (
    target: {
      readonly recordId?: string | undefined;
      readonly recordLabel?: string | undefined;
      readonly record?: ErpRecord | undefined;
    } | null,
  ) => void;
}

/** Detail/action drawer, create/edit drawer, unsaved prompt, automations, and confirm dialogs. */
export function EntityTableSheets({
  surface,
  sheet,
  openRecord,
  fullRecordHasData,
  fullRecordError,
  fullRecordErrorStatus,
  recordLoading,
  recordUnavailable,
  busyAction,
  reason,
  actionValue,
  saving,
  formId,
  formError,
  formDirtyCount = 0,
  mayCreateInForm,
  context,
  unsavedPrompt,
  bulkConfirm,
  selectedCount,
  bulkBusy,
  automationsTarget,
  pendingDelete,
  deleting,
  eligibleActions = [],
  pagination = null,
  recordTitle,
  canDeleteRecord,
  canEditRecord,
  actionButtons,
  onCloseSheet,
  onSetSheet,
  onBackToRecord,
  onSetReason,
  onSetActionValue,
  onSetFormDirty,
  onClearRecordParam,
  onReloadFullRecord,
  onStartAction,
  onRunAction,
  onSaveForm,
  onRequestDelete,
  onCloseDelete,
  onConfirmDelete,
  onRunBulk,
  onCloseBulkConfirm,
  onSetAutomationsTarget,
}: EntityTableSheetsProps) {
  const acting = sheet.kind === 'action' ? sheet : null;
  const reasonMissing = acting?.reasonPrompt?.required === true && reason.trim() === '';
  const valueMissing =
    acting?.action.input?.required === true &&
    (actionValue === '' || (typeof actionValue === 'string' && actionValue.trim() === ''));

  const bulkSkipped = bulkConfirm?.skipped ?? 0;
  const bulkCount = selectedCount - bulkSkipped;
  const bulkSkipNote = bulkConfirm?.action
    ? skippedNote(bulkSkipped, bulkConfirm.action.unavailableReason)
    : '';

  const asksName = PERSON_RECORDS.has(surface.entity);
  const selectedNoun =
    selectedCount === 1 ? nounInSentence(surface.noun) : pluralNoun(surface.noun);
  const deleteTitle = pendingDelete
    ? `Delete ${titleInSentence(recordTitle(pendingDelete), surface.noun)}?`
    : '';
  const deleteSelected = () =>
    void onRunBulk('Deleted', async (record) => {
      if (typeof record.id === 'string') await deleteEntity(surface.entity, record.id);
    });

  const buildActionInput = (): ErpActionInput => {
    const field = acting?.action.input;
    return {
      ...(reason.trim() ? { reason: reason.trim() } : {}),
      ...(field ? { value: coerceFormValue(field, actionValue) } : {}),
    };
  };

  const isCreateForm = sheet.kind === 'form' && !sheet.record && !sheet.seed;
  const [railTemplatePick, setRailTemplatePick] = useState<{
    readonly id: string;
    readonly nonce: number;
  } | null>(null);

  return (
    <>
      <Sheet
        open={sheet.kind === 'detail' || sheet.kind === 'action'}
        onClose={onCloseSheet}
        title={
          openRecord
            ? acting
              ? `${acting.action.label}: ${recordTitle(openRecord)}`
              : recordLoading || recordUnavailable
                ? surface.noun
                : recordTitle(openRecord)
            : ''
        }
        subtitle={surface.noun}
        footer={
          acting ? (
            <>
              <Btn
                variant="quiet"
                disabled={busyAction !== null}
                onClick={() => onBackToRecord(acting.record)}
              >
                Back
              </Btn>
              <Btn
                variant={acting.action.danger ? 'danger' : 'primary'}
                disabled={busyAction !== null || reasonMissing || valueMissing}
                onClick={() => {
                  try {
                    void onRunAction(acting.record, acting.action, buildActionInput());
                  } catch (err) {
                    onSetSheet({
                      ...acting,
                      error: errorText(err, 'Check the value and try again.'),
                    });
                  }
                }}
              >
                {busyAction ? 'Working…' : acting.action.label}
              </Btn>
            </>
          ) : sheet.kind === 'detail' && openRecord && !recordLoading && !recordUnavailable ? (
            <>
              {canDeleteRecord(openRecord) && (
                <Btn
                  variant="danger"
                  className="me-auto"
                  icon={<Trash2Icon className="size-3.5" />}
                  onClick={() => onRequestDelete(openRecord)}
                >
                  Delete
                </Btn>
              )}
              {actionButtons(openRecord, 'sm')}
              {canEditRecord(openRecord) && fullRecordHasData && (
                <Btn
                  variant="primary"
                  icon={<PencilIcon className="size-3.5" />}
                  onClick={() => {
                    onSetFormDirty(false, 0);
                    onSetSheet({ kind: 'form', record: openRecord });
                  }}
                >
                  Edit
                </Btn>
              )}
            </>
          ) : undefined
        }
      >
        {acting ? (
          <div className="flex flex-col gap-3">
            {acting.error && <ErpFormError>{acting.error}</ErpFormError>}
            {!acting.action.confirm && !acting.action.input && !acting.reasonPrompt && (
              <p className={cn(chromeText.sm, 'text-ink2')}>
                Apply {acting.action.label} to {recordTitle(acting.record)}?
              </p>
            )}
            {acting.action.confirm && (
              <p className={cn(chromeText.sm, 'text-ink2')}>{acting.action.confirm}</p>
            )}
            {acting.action.input && (
              <Field
                label={
                  acting.action.input.required
                    ? `${acting.action.input.label} *`
                    : acting.action.input.label
                }
                {...(acting.action.input.hint ? { hint: acting.action.input.hint } : {})}
              >
                <FieldInput
                  field={acting.action.input}
                  value={actionValue}
                  onChange={onSetActionValue}
                />
              </Field>
            )}
            {acting.reasonPrompt && (
              <Field
                label={
                  acting.reasonPrompt.required
                    ? `${acting.reasonPrompt.label} *`
                    : acting.reasonPrompt.label
                }
              >
                <TextArea
                  rows={3}
                  value={reason}
                  required={acting.reasonPrompt.required}
                  onChange={(e) => onSetReason(e.target.value)}
                />
              </Field>
            )}
          </div>
        ) : recordUnavailable && fullRecordErrorStatus === 404 ? (
          <RecordGone
            noun={nounInSentence(surface.noun)}
            back={
              <Btn variant="quiet" onClick={onCloseSheet}>
                Back to {surface.title.toLowerCase()}
              </Btn>
            }
          />
        ) : recordUnavailable && fullRecordError ? (
          <LoadErrorNotice
            title={surface.noun}
            error={fullRecordError}
            status={fullRecordErrorStatus}
            onRetry={onReloadFullRecord}
          />
        ) : sheet.kind === 'detail' && openRecord ? (
          <EntityDetailBody
            surface={surface}
            openRecord={openRecord}
            fullRecordHasData={fullRecordHasData}
            recordLoading={recordLoading}
            mayCreateInForm={mayCreateInForm}
            context={context}
            eligibleActions={eligibleActions}
            busyAction={busyAction}
            pagination={pagination}
            recordTitle={recordTitle}
            onClearRecordParam={onClearRecordParam}
            onSetFormDirty={onSetFormDirty}
            onSetSheet={onSetSheet}
            onStartAction={onStartAction}
            onSetAutomationsTarget={onSetAutomationsTarget}
          />
        ) : null}
      </Sheet>

      <EntityFormSheetContainer
        open={sheet.kind === 'form'}
        surface={surface}
        isCreateForm={isCreateForm}
        record={sheet.kind === 'form' ? sheet.record : null}
        seed={sheet.kind === 'form' ? sheet.seed : null}
        templateId={sheet.kind === 'form' ? (railTemplatePick?.id ?? sheet.templateId) : undefined}
        railPickNonce={railTemplatePick?.nonce ?? 0}
        onPickRailTemplate={(id) =>
          setRailTemplatePick((prev) => ({ id, nonce: (prev?.nonce ?? 0) + 1 }))
        }
        saving={saving}
        formId={formId}
        formError={formError}
        formDirtyCount={formDirtyCount}
        pagination={pagination}
        onClose={onCloseSheet}
        onSetFormDirty={onSetFormDirty}
        onSaveForm={onSaveForm}
      />

      {unsavedPrompt}

      <ConfirmDialog
        open={bulkConfirm !== null && !(asksName && bulkConfirm.action === null)}
        title={
          bulkConfirm?.action
            ? actionConfirmTitle(bulkConfirm.action.label, surface.noun, bulkCount)
            : `Delete ${selectedCount} ${selectedNoun}?`
        }
        body={
          bulkConfirm?.action
            ? [
                bulkConfirm.action.confirm ??
                  `This runs “${bulkConfirm.action.label}” on each one.`,
                bulkSkipNote,
              ]
                .filter(Boolean)
                .join(' ')
            : "This removes them for everyone in the workspace and can't be undone."
        }
        confirmLabel={bulkConfirm?.action ? bulkConfirm.action.label : `Delete ${selectedNoun}`}
        busy={bulkBusy !== null}
        onConfirm={() => {
          const action = bulkConfirm?.action;
          if (action) void onRunBulk(action.label, (record) => action.run(record, {}), action);
          else deleteSelected();
        }}
        onClose={onCloseBulkConfirm}
      />

      <TextConfirmDialog
        open={asksName && bulkConfirm !== null && bulkConfirm.action === null}
        title={`Delete ${selectedCount} ${selectedNoun}?`}
        description="This removes them for everyone in the workspace and can't be undone."
        confirmString={`${selectedCount} ${selectedNoun}`}
        confirmLabel={`Delete ${selectedNoun}`}
        loading={bulkBusy !== null}
        onConfirm={deleteSelected}
        onClose={onCloseBulkConfirm}
      />

      {automationsTarget && (
        <AutomationsSheet
          entity={surface.entity}
          {...automationsTarget}
          onClose={() => onSetAutomationsTarget(null)}
        />
      )}

      <TextConfirmDialog
        open={asksName && pendingDelete !== null}
        title={deleteTitle}
        description="This removes it for everyone in the workspace and can't be undone."
        confirmString={pendingDelete ? recordTitle(pendingDelete) : null}
        confirmLabel={`Delete ${nounInSentence(surface.noun)}`}
        loading={deleting}
        onConfirm={() => void onConfirmDelete()}
        onClose={onCloseDelete}
      />
      <ConfirmDialog
        open={!asksName && pendingDelete !== null}
        title={deleteTitle}
        body="This removes it for everyone in the workspace and can't be undone."
        confirmLabel={`Delete ${nounInSentence(surface.noun)}`}
        busy={deleting}
        onConfirm={() => void onConfirmDelete()}
        onClose={onCloseDelete}
      />
    </>
  );
}

function EntityFormSheetContainer(props: {
  readonly open: boolean;
  readonly surface: ErpEntitySurface;
  readonly isCreateForm: boolean;
  readonly record: ErpRecord | null;
  readonly seed: ErpRecord | null | undefined;
  readonly templateId: string | undefined;
  readonly railPickNonce: number;
  readonly onPickRailTemplate: (id: string) => void;
  readonly saving: boolean;
  readonly formId: string;
  readonly formError: string | null;
  readonly formDirtyCount: number;
  readonly pagination: SheetPagination | null;
  readonly onClose: () => void;
  readonly onSetFormDirty: (dirty: boolean, changedCount?: number) => void;
  readonly onSaveForm: (payload: Record<string, unknown>) => Promise<void>;
}) {
  if (!props.open) return null;
  return <EntityFormSheetOpen {...props} />;
}

function EntityFormSheetOpen({
  surface,
  isCreateForm,
  record,
  seed,
  templateId,
  railPickNonce,
  onPickRailTemplate,
  saving,
  formId,
  formError,
  formDirtyCount,
  pagination,
  onClose,
  onSetFormDirty,
  onSaveForm,
}: {
  readonly open: boolean;
  readonly surface: ErpEntitySurface;
  readonly isCreateForm: boolean;
  readonly record: ErpRecord | null;
  readonly seed: ErpRecord | null | undefined;
  readonly templateId: string | undefined;
  readonly railPickNonce: number;
  readonly onPickRailTemplate: (id: string) => void;
  readonly saving: boolean;
  readonly formId: string;
  readonly formError: string | null;
  readonly formDirtyCount: number;
  readonly pagination: SheetPagination | null;
  readonly onClose: () => void;
  readonly onSetFormDirty: (dirty: boolean, changedCount?: number) => void;
  readonly onSaveForm: (payload: Record<string, unknown>) => Promise<void>;
}) {
  const { ranked: surfaceTemplates } = useRecordTemplates(surface);
  const templateRailItems = isCreateForm
    ? surfaceTemplates.map((item) => ({
        id: item.id,
        title: item.title,
        description: item.description,
        badge: item.visibility === 'company' ? 'SHARED' : item.category,
        badgeTone: item.visibility === 'company' ? ('good' as const) : ('accent' as const),
        category: item.category ?? (item.visibility === 'company' ? 'Shared' : undefined),
      }))
    : [];

  return (
    <Sheet
      open
      onClose={onClose}
      title={
        record
          ? `Edit ${nounInSentence(surface.noun)}`
          : seed
            ? `Duplicate ${nounInSentence(surface.noun)}`
            : `New ${nounInSentence(surface.noun)}`
      }
      subtitle={surface.title}
      defaultSideRailOpen
      sideRailCount={templateRailItems.length}
      sideRail={
        templateRailItems.length > 0 ? (
          <DialogTemplateRail
            title={`${surface.noun} templates`}
            items={templateRailItems}
            activeId={templateId ?? null}
            onSelect={(item) => onPickRailTemplate(item.id)}
          />
        ) : undefined
      }
      footer={
        <>
          <div className="me-auto flex min-w-0 items-center gap-2">
            {formDirtyCount > 0 && (
              <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink2')}>
                <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-warn" />
                <span className="truncate tabular-nums">
                  {formDirtyCount} {formDirtyCount === 1 ? 'change' : 'changes'}
                </span>
              </span>
            )}
            <span
              className={cn(
                chromeText.xs,
                'hidden text-ink3 sm:inline-flex sm:items-center sm:gap-1',
              )}
            >
              <kbd className="erp-kbd">{shortcutHint('S')}</kbd>
              <span>to save</span>
            </span>
          </div>
          <Btn variant="quiet" onClick={onClose} disabled={saving}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId} loading={saving}>
            {saving ? 'Saving…' : 'Save'}
          </Btn>
        </>
      }
    >
      {record && pagination && (
        <div className="mb-2 flex justify-end">
          <EditPaginationBar
            currentIndex={pagination.currentIndex}
            total={pagination.total}
            onPrev={pagination.onPrev}
            onNext={pagination.onNext}
            disabled={saving}
          />
        </div>
      )}
      <EntityForm
        key={String(
          record?.id ??
            (seed ? 'duplicate' : templateId ? `new:${templateId}:${railPickNonce}` : 'new'),
        )}
        surface={surface}
        record={record}
        seed={seed}
        templateId={templateId}
        hideInlineTemplates={templateRailItems.length > 0}
        formId={formId}
        error={formError}
        onChangedCountChange={(count) => onSetFormDirty(count > 0, count)}
        onSubmit={(payload) => void onSaveForm(payload)}
      />
    </Sheet>
  );
}

/** An untitled record's "Draft journal entry" reads "draft journal entry" mid-sentence; a real name is kept. */
function titleInSentence(title: string, noun: string): string {
  const [head = '', ...rest] = title.split(' · ');
  const nounText = nounInSentence(noun);
  if (!head.endsWith(` ${nounText}`) && head !== noun) return title;
  const lowered = head === noun ? nounText : head[0]!.toLowerCase() + head.slice(1);
  return [lowered, ...rest].join(' · ');
}
