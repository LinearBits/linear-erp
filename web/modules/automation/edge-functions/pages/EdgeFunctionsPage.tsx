import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react';
import { Code2Icon, PlayIcon } from 'lucide-react';
import { announce, Btn, useToast } from '@linearbits/sdk/ui';
import { createEntity, deleteEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { ErpSwitch, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  broadcastAutomationChange,
  dependenciesKey,
  fetchDependencies,
  useAutomationChangeSync,
} from '@erp/hooks/automationSync';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import { FunctionEditor } from '../components/FunctionEditor';
import { FunctionList } from '../components/FunctionList';
import { StarterSheet } from '../components/StarterSheet';
import { TestRunner } from '../components/TestRunner';
import {
  cloneDraft,
  draftFrom,
  EMPTY_DRAFT,
  hasOwnEdits,
  sameDraft,
  toEdgeFunction,
  versionOf,
  withTemplate,
  type FunctionDraft,
} from '../lib/functions';
import { isReadyPayload, type StarterTemplate } from '../lib/templates';
import { useSaveShortcut } from '../lib/useSaveShortcut';
import { useTestRunner } from '../lib/useTestRunner';

const ENTITY = 'ServerlessFunction';

export default function EdgeFunctionsPage() {
  const toast = useToast();
  const can = useErpCan();
  const canInvoke = can('serverlessfunction:manage');
  const canCreate = can('serverlessfunction:manage') || can('serverlessfunction:create');
  const canEdit = can('serverlessfunction:manage') || can('serverlessfunction:edit');
  const canDelete = can('serverlessfunction:manage') || can('serverlessfunction:delete');
  const canApprove = can('serverlessfunction:manage') || can('serverlessfunction:approve');
  const fns = useErpResource('entity:ServerlessFunction:list', (signal) =>
    listEntities(ENTITY, {
      page: 1,
      size: 100,
      sort: 'name',
      fields: ['id', 'name', 'description', 'script_body', 'active', 'content_hash', 'updated_at'],
      signal,
    }),
  );
  const functions = useMemo(() => (fns.data?.items ?? []).map(toEdgeFunction), [fns.data]);
  const runner = useTestRunner();
  const nameRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const afterDeleteRef = useRef<HTMLElement | null>(null);
  const payloadRef = useRef<HTMLTextAreaElement>(null);
  const afterRender = useRef<(() => void) | null>(null);
  const [, rerender] = useReducer((tick: number) => tick + 1, 0);
  useEffect(() => {
    const run = afterRender.current;
    afterRender.current = null;
    run?.();
  });
  const afterNextRender = (run: () => void) => {
    afterRender.current = run;
    rerender();
  };

  const [draft, setDraft] = useState<FunctionDraft>(EMPTY_DRAFT);
  const [baseline, setBaseline] = useState<FunctionDraft>(EMPTY_DRAFT);
  const mayManage = draft.id ? canEdit : canCreate;
  const deletingRef = useRef(false);
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [confirmUnpublish, setConfirmUnpublish] = useState(false);
  const [browsing, setBrowsing] = useState(false);
  const [wrap, setWrap] = useScreenPref<boolean>('wrapLines', true);
  useAutomationChangeSync();
  const draftGeneration = useRef(0);
  const dirty = !sameDraft(draft, baseline);
  const atRisk = hasOwnEdits(draft, baseline);
  const depTarget = (baseline.id ? baseline.name : draft.name).trim();
  const target = draft.name.trim();
  const impact = useErpResource(
    depTarget ? dependenciesKey('edge_function', depTarget) : '',
    (signal) =>
      depTarget ? fetchDependencies('edge_function', depTarget, signal) : Promise.resolve(null),
  );
  const liveDependents = (impact.data?.workflows ?? []).filter((w) => w.inPublished);
  const unsaved = useUnsavedChanges(atRisk, {
    title: 'Discard unsaved changes?',
    body: `Your edits to ${target || 'this new function'} have not been saved and will be lost.`,
  });

  const { clearResult } = runner;
  const patchDraft = useCallback(
    (patch: Partial<FunctionDraft>) => {
      if (patch.name !== undefined || patch.body !== undefined) clearResult();
      setDraft((current) => ({ ...current, ...patch }));
    },
    [clearResult],
  );

  const openDraft = (next: FunctionDraft) => {
    draftGeneration.current += 1;
    setDraft(next);
    setBaseline(next);
    runner.clearResult();
  };

  const cloneCurrent = () => {
    clearResult();
    draftGeneration.current += 1;
    setDraft(cloneDraft);
    afterNextRender(() => {
      nameRef.current?.focus();
      nameRef.current?.select();
    });
    toast.push('Cloned into new draft — click Create function to save', 'info');
  };

  const applyTemplate = (template: StarterTemplate) => {
    clearResult();
    setDraft((current) => withTemplate(current, template));
    setBrowsing(false);
    if (isReadyPayload(runner.payload)) {
      runner.setPayload(template.sample);
      announce(`${template.label} starter applied.`);
    } else {
      toast.push(`${template.label} starter applied. Your test payload is unchanged.`, 'info');
    }
  };

  const invoke = async () => {
    if (!(await runner.invoke(target))) payloadRef.current?.focus();
  };

  const saveFn = async (skipUnpublishGuard = false) => {
    const name = draft.name.trim();
    if (!mayManage || saving) return;
    if (!name) {
      const input = nameRef.current;
      if (input && !focusFirstInvalid(input.form)) input.focus();
      return;
    }
    if (
      !skipUnpublishGuard &&
      baseline.id &&
      baseline.active &&
      (!draft.active || name !== baseline.name) &&
      liveDependents.length > 0
    ) {
      setConfirmUnpublish(true);
      return;
    }
    const saved = draft;
    const generation = draftGeneration.current;
    const stillOpen = () => draftGeneration.current === generation;
    setSaving(true);
    try {
      const payload = {
        name,
        description: saved.description.trim(),
        script_body: saved.body,
        ...(canApprove || saved.active === baseline.active ? { active: saved.active } : {}),
      };
      const stored = saved.id
        ? await updateEntity(ENTITY, saved.id, payload, saved.updatedAt)
        : await createEntity(ENTITY, payload);
      const id = saved.id || String(stored.id ?? '');
      // Without the approve permission, new or changed code is stored off
      // until an approver publishes it: show the function as the server keeps it.
      const updatedAt = versionOf(stored);
      const active = typeof stored.active === 'boolean' ? stored.active : saved.active;
      if (stillOpen()) {
        setDraft((current) => ({
          ...current,
          id,
          updatedAt,
          active: current.active === saved.active ? active : current.active,
        }));
        setBaseline({ ...saved, id, active, updatedAt });
      }
      const done = saved.id ? 'Edge function saved' : 'Edge function created';
      if (saved.active && !active) {
        toast.push(
          `${done}. It stays off until someone who can approve edge functions publishes it.`,
          'info',
        );
      } else {
        toast.push(done, 'success');
      }
      invalidateErpResources('entity:ServerlessFunction');
      broadcastAutomationChange('edge_function', id);
      setConfirmUnpublish(false);
    } catch (err) {
      const outdated = err instanceof ErpApiError && err.status === 412;
      if (outdated) invalidateErpResources('entity:ServerlessFunction');
      toast.push(
        outdated
          ? 'Someone saved this function since you opened it. Copy your script, open the function again and apply your change.'
          : err instanceof Error
            ? err.message
            : 'Save failed',
        'error',
      );
    } finally {
      setSaving(false);
    }
  };

  useSaveShortcut(() => void saveFn());

  const rowAfterOpen = (): HTMLElement | null => {
    const rows = [...(listRef.current?.querySelectorAll('button') ?? [])];
    const at = rows.findIndex((row) => row.getAttribute('aria-current') === 'true');
    return at === -1 ? null : (rows[at + 1] ?? rows[at - 1] ?? null);
  };

  const handleDelete = async () => {
    if (!draft.id || saving || deletingRef.current) return;
    deletingRef.current = true;
    setSaving(true);
    try {
      await deleteEntity(ENTITY, draft.id);
      toast.push('Edge function deleted', 'success');
      afterDeleteRef.current = rowAfterOpen() ?? nameRef.current;
      setConfirmDelete(false);
      openDraft(EMPTY_DRAFT);
      invalidateErpResources('entity:ServerlessFunction');
      broadcastAutomationChange('edge_function', draft.id);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Delete failed', 'error');
    } finally {
      deletingRef.current = false;
      setSaving(false);
    }
  };

  const startNew = canCreate
    ? () =>
        unsaved.guard(() => {
          openDraft(EMPTY_DRAFT);
          afterNextRender(() => nameRef.current?.focus());
        })
    : undefined;

  return (
    <ErpPage
      size="default"
      icon={Code2Icon}
      eyebrow="Automation"
      title="Edge functions studio"
      description="Write your own JavaScript functions, test them, and run them from workflows."
      actions={
        <>
          <ErpSwitch label="Wrap long lines" checked={wrap} onChange={setWrap} />
          <RefreshButton loading={fns.loading} onClick={fns.reload} updatedAt={fns.updatedAt} />
          {startNew && <NewButton noun="function" onClick={startNew} />}
        </>
      }
    >
      <SplitView
        inspectorTitle="Test runner"
        width="24rem"
        inspectorResetKeys={[draft.id]}
        inspectorActions={
          canInvoke ? (
            <Btn
              variant="primary"
              loading={runner.running}
              disabled={!target}
              icon={<PlayIcon className="size-3.5" />}
              onClick={() => void invoke()}
            >
              Invoke
            </Btn>
          ) : undefined
        }
        inspector={
          <div className="flex flex-col gap-3">
            <TestRunner
              target={target}
              payload={runner.payload}
              onPayloadChange={runner.setPayload}
              onFormat={runner.formatPayload}
              onClearHistory={runner.clearHistory}
              payloadError={runner.payloadError}
              payloadRef={payloadRef}
              result={runner.result}
              history={runner.history}
              running={runner.running}
              wrap={wrap}
            />
            {target && (
              <>
                {impact.error && (
                  <div className="flex flex-wrap items-center gap-2" role="status">
                    <span className="text-xs text-ink3">
                      Could not verify workflow references for this function.
                    </span>
                    <RefreshButton label="Retry" loading={impact.loading} onClick={impact.reload} />
                  </div>
                )}
                <WhereUsedPanel
                  kind="edge_function"
                  id={target}
                  title="Where this function is used"
                  compact
                />
              </>
            )}
          </div>
        }
      >
        <div className="@container">
          <div className="grid items-start gap-[var(--erp-section-gap,0.75rem)] @3xl:grid-cols-[16rem_minmax(0,1fr)]">
            <FunctionList
              functions={functions}
              total={Math.max(fns.data?.total ?? 0, functions.length)}
              loading={fns.loading}
              error={fns.error}
              onRetry={fns.reload}
              selectedId={draft.id}
              onSelect={(fn) => unsaved.guard(() => openDraft(draftFrom(fn)))}
              onCreate={startNew}
              listRef={listRef}
            />
            <FunctionEditor
              draft={draft}
              onChange={patchDraft}
              onBrowseStarters={() => setBrowsing(true)}
              onSave={() => void saveFn()}
              onClone={cloneCurrent}
              onDelete={
                canDelete
                  ? () => {
                      afterDeleteRef.current = null;
                      setConfirmDelete(true);
                    }
                  : undefined
              }
              canManage={mayManage}
              saving={saving}
              dirty={dirty}
              wrap={wrap}
              nameRef={nameRef}
            />
          </div>
        </div>
      </SplitView>

      <StarterSheet
        open={browsing}
        replaces={draft.id ? draft.name : null}
        onClose={() => setBrowsing(false)}
        onUse={(template) => unsaved.guard(() => applyTemplate(template))}
      />
      <ConfirmDialog
        open={confirmUnpublish}
        title={
          draft.active && target !== baseline.name
            ? `Rename ${baseline.name}?`
            : `Unpublish ${baseline.name || target}?`
        }
        body={
          liveDependents.length > 0
            ? `This function is used by ${liveDependents.length} published ${liveDependents.length === 1 ? 'workflow' : 'workflows'} (${liveDependents.map((w) => w.name).join(', ')}). Live runs will fail until the function is published as ${baseline.name} again or those workflows are updated.`
            : 'Unpublishing stops live workflows from executing this function.'
        }
        confirmLabel={
          draft.active && target !== baseline.name ? 'Rename anyway' : 'Unpublish function'
        }
        busy={saving}
        onConfirm={() => void saveFn(true)}
        onClose={() => {
          if (!saving) setConfirmUnpublish(false);
        }}
      />
      <ConfirmDialog
        open={confirmDelete}
        title={`Delete ${draft.name}?`}
        body={
          liveDependents.length > 0
            ? `Referenced by ${liveDependents.length} published ${liveDependents.length === 1 ? 'workflow' : 'workflows'} (${liveDependents.map((w) => w.name).join(', ')}). Those runs will fail until updated.`
            : 'Any workflow step or webhook invoking this edge function will fail until updated.'
        }
        confirmLabel="Delete function"
        busy={saving}
        restoreFocusTo={afterDeleteRef}
        onConfirm={() => void handleDelete()}
        onClose={() => {
          if (!saving) setConfirmDelete(false);
        }}
      />
      {unsaved.prompt}
    </ErpPage>
  );
}
