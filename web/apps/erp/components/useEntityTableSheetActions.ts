import { useCallback, useEffect, useEffectEvent, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useToast } from '@linearbits/sdk/ui';
import {
  inputValueOf,
  type ErpActionInput,
  type ErpEntityAction,
  type ErpEntitySurface,
  type ErpRecord,
  nounInSentence,
} from '@erp/kit/entity';
import { erpModulePath } from '@erp/erpPaths';
import { duplicateSeed } from '@erp/kit/entityViews';
import { createRetryKey } from '@erp/kit/retryKey';
import { ErpApiError } from '@erp-platform/api/http';
import { createEntity, deleteEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { undoableEdit } from '@erp/hooks/undoableEdit';
import { useErpUndo } from '@erp/hooks/useErpUndo';
import { actionDoneText, actionDoneTone, ReasonRequired } from './entityActions';
import { useUnsavedChanges } from './UnsavedChanges';
import { errorText, type SheetState } from './useEntityTableParams';

interface UseEntityTableSheetActionsArgs {
  surface: ErpEntitySurface;
  prefix: string;
  screenModuleId: string | undefined;
  linkedRecord: string | null;
  wantsNew: boolean;
  wantedTemplate?: string | null | undefined;
  mayCreate: boolean;
  setRecordParam: (id: string | null) => void;
  clearNewParam: () => void;
  invalidateAfterWrite: () => void;
}

/** Manages detail/form/action sheet state, automations drawer, delete modal, and mutations. */
export function useEntityTableSheetActions({
  surface,
  prefix,
  screenModuleId,
  linkedRecord,
  wantsNew,
  wantedTemplate,
  mayCreate,
  setRecordParam,
  clearNewParam,
  invalidateAfterWrite,
}: UseEntityTableSheetActionsArgs) {
  const toast = useToast();
  const navigate = useNavigate();
  const { pushUndo, versions } = useErpUndo();

  const [sheet, setSheet] = useState<SheetState>({ kind: 'closed' });
  const [formError, setFormError] = useState<string | null>(null);
  const [formDirty, setFormDirtyState] = useState(false);
  const [formDirtyCount, setFormDirtyCount] = useState(0);
  const setFormDirty = useCallback((dirty: boolean, count?: number) => {
    setFormDirtyState(dirty);
    setFormDirtyCount(dirty ? (count ?? 1) : 0);
  }, []);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const [createKey] = useState(createRetryKey);
  const [reason, setReason] = useState('');
  const [actionValue, setActionValue] = useState<string | boolean>('');
  const actionRunning = useRef(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<ErpRecord | null>(null);
  const [deleting, setDeleting] = useState(false);
  const deletingRef = useRef(false);
  const [automationsTarget, setAutomationsTarget] = useState<{
    readonly recordId?: string | undefined;
    readonly recordLabel?: string | undefined;
    readonly record?: ErpRecord | undefined;
  } | null>(null);

  // `?record=<id>` opens that record's detail sheet.
  useEffect(() => {
    setSheet((current) => {
      if (current.kind === 'form' || current.kind === 'action') return current;
      if (!linkedRecord) return current.kind === 'detail' ? { kind: 'closed' } : current;
      if (current.kind === 'detail' && current.record.id === linkedRecord) return current;
      return { kind: 'detail', record: { id: linkedRecord } };
    });
  }, [linkedRecord]);

  const openDetail = (record: ErpRecord) => {
    if (surface.recordPage && screenModuleId && typeof record.id === 'string') {
      const target = surface.recordPage.includes(':id')
        ? erpModulePath(
            screenModuleId,
            surface.recordPage.replace(':id', encodeURIComponent(record.id)),
          )
        : `${erpModulePath(screenModuleId, surface.recordPage)}?id=${encodeURIComponent(record.id)}`;
      void navigate(target);
      return;
    }
    if (typeof record.id === 'string') {
      // Always edit from the latest copy, not one cached minutes ago.
      invalidateErpResources(`${prefix}record:${record.id}`);
      setRecordParam(record.id);
    }
    setSheet({ kind: 'detail', record });
  };

  const createPath =
    surface.createPage !== undefined && screenModuleId
      ? erpModulePath(screenModuleId, surface.createPage)
      : null;
  const openNewForm = useCallback(
    (templateId?: string) => {
      if (createPath) {
        void navigate(createPath);
        return;
      }
      setFormDirty(false, 0);
      setSheet({ kind: 'form', record: null, templateId });
    },
    [createPath, navigate, setFormDirty],
  );
  // Buttons pass their click event, which must not be taken for a template.
  const openCreate = useCallback(() => openNewForm(), [openNewForm]);

  const openEdit = (record: ErpRecord) => {
    setFormError(null);
    setFormDirty(false, 0);
    if (typeof record.id === 'string') setRecordParam(record.id);
    setSheet({ kind: 'form', record });
  };

  const openDuplicate = (record: ErpRecord) => {
    setFormError(null);
    setFormDirty(false, 0);
    setRecordParam(null);
    setSheet({ kind: 'form', record: null, seed: duplicateSeed(surface, record) });
  };

  const consumeCreateLink = useEffectEvent(() => {
    clearNewParam();
    if (mayCreate) openNewForm(wantedTemplate ?? undefined);
  });
  useEffect(() => {
    if (wantsNew) consumeCreateLink();
  }, [wantsNew]);

  const forceClose = () => {
    setSheet({ kind: 'closed' });
    setFormError(null);
    setFormDirty(false, 0);
    setRecordParam(null);
  };

  const actionInput = sheet.kind === 'action' ? sheet.action.input : undefined;
  const actionDirty =
    sheet.kind === 'action' &&
    (reason.trim() !== '' ||
      actionValue !== (actionInput ? inputValueOf(actionInput, undefined, true) : ''));
  const unsaved = useUnsavedChanges(sheet.kind === 'form' ? formDirty : actionDirty, {
    body: 'What you typed in this form will be lost.',
    cancelLabel: 'Keep editing',
  });
  const closeSheet = () => {
    if (saving || busyAction) return;
    unsaved.guard(forceClose);
  };
  /** Back from an action to the record it acts on. */
  const backToRecord = (record: ErpRecord) => {
    if (saving || busyAction) return;
    unsaved.guard(() => setSheet({ kind: 'detail', record }));
  };
  const stepToRecord = (record: ErpRecord) => {
    if (saving || busyAction) return;
    const go = () => {
      setFormError(null);
      setFormDirty(false, 0);
      if (typeof record.id === 'string') {
        invalidateErpResources(`${prefix}record:${record.id}`);
        setRecordParam(record.id);
      }
      setSheet((curr) =>
        curr.kind === 'form' ? { kind: 'form', record } : { kind: 'detail', record },
      );
    };
    unsaved.guard(go);
  };

  const runAction = async (record: ErpRecord, action: ErpEntityAction, input: ErpActionInput) => {
    if (actionRunning.current) return;
    actionRunning.current = true;
    const inSheet = sheet.kind === 'action';
    setBusyAction(`${String(record.id)}:${action.id}`);
    try {
      const result = await action.run(record, input);
      invalidateAfterWrite();
      toast.push(actionDoneText(action, result), actionDoneTone(result));
      forceClose();
    } catch (err) {
      if (err instanceof ReasonRequired) {
        setReason('');
        setSheet({
          kind: 'action',
          record,
          action,
          reasonPrompt: { label: err.prompt, required: true },
          error: err.message,
        });
        return;
      }
      const message = errorText(err, `Could not ${action.label.toLowerCase()}.`);
      if (inSheet)
        setSheet((current) =>
          current.kind === 'action' ? { ...current, error: message } : current,
        );
      else toast.push(message, 'error');
    } finally {
      actionRunning.current = false;
      setBusyAction(null);
    }
  };

  const startAction = (record: ErpRecord, action: ErpEntityAction, preview = false) => {
    if (actionRunning.current) return;
    // Also for an action that opens no form: the server may still ask for a reason.
    setReason('');
    setActionValue(action.input ? inputValueOf(action.input, undefined, true) : '');
    if (preview || action.confirm || action.reason || action.input) {
      setSheet({
        kind: 'action',
        record,
        action,
        reasonPrompt: action.reason
          ? { label: action.reason.label, required: action.reason.required === true }
          : null,
        error: null,
      });
      return;
    }
    void runAction(record, action, {});
  };

  const save = async (payload: Record<string, unknown>) => {
    if (sheet.kind !== 'form' || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setFormError(null);
    try {
      const id = sheet.record?.id;
      if (id && Object.keys(payload).length === 0) {
        forceClose();
        return;
      }
      if (id) {
        const editedAt = sheet.record?.['updated_at'];
        const priorValues: Record<string, unknown> = {};
        for (const key of Object.keys(payload)) {
          priorValues[key] = sheet.record?.[key] ?? null;
        }
        const saved = await updateEntity(
          surface.entity,
          id,
          payload,
          typeof editedAt === 'string' ? editedAt : undefined,
        );
        pushUndo({
          label: `Updated ${nounInSentence(surface.noun)}`,
          ...undoableEdit({
            versions,
            entity: surface.entity,
            id,
            edited: sheet.record,
            saved,
            before: priorValues,
            after: payload,
            onWritten: invalidateAfterWrite,
          }),
          invalidatePrefixes: [prefix, ...(surface.invalidates ?? [])],
        });
      } else {
        const body = { ...surface.baseFilter, ...payload };
        await createEntity(surface.entity, body, createKey.keyFor(JSON.stringify(body)));
        createKey.settle();
      }
      invalidateAfterWrite();
      toast.push(id ? `${surface.noun} saved` : `${surface.noun} created`, 'success');
      forceClose();
    } catch (err) {
      createKey.settle(err);
      setFormError(
        err instanceof ErpApiError && err.status === 412
          ? `Someone else saved this ${nounInSentence(surface.noun)} while you were editing. Close the form and open it again to see their changes.`
          : errorText(err, 'Could not save.'),
      );
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  const confirmDelete = async () => {
    const id = pendingDelete?.id;
    if (!id || deletingRef.current) return;
    deletingRef.current = true;
    setDeleting(true);
    try {
      await deleteEntity(surface.entity, id);
      invalidateAfterWrite();
      toast.push(`${surface.noun} deleted`, 'success');
      setPendingDelete(null);
      forceClose();
    } catch (err) {
      toast.push(errorText(err, 'Could not delete.'), 'error');
    } finally {
      deletingRef.current = false;
      setDeleting(false);
    }
  };

  return {
    sheet,
    setSheet,
    formError,
    formDirtyCount,
    setFormDirty,
    saving,
    reason,
    setReason,
    actionValue,
    setActionValue,
    busyAction,
    pendingDelete,
    setPendingDelete,
    deleting,
    automationsTarget,
    setAutomationsTarget,
    openDetail,
    openCreate,
    openEdit,
    openDuplicate,
    backToRecord,
    stepToRecord,
    unsaved,
    closeSheet,
    runAction,
    startAction,
    save,
    confirmDelete,
  };
}
