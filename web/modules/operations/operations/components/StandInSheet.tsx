import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { UserCheckIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  MultiPillChoiceGroup,
  QuickFillChips,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, type ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { requestLabel } from '../lib/approvalChain';
import {
  draftOf,
  draftProblem,
  isCurrent,
  newDraft,
  standInCovers,
  standInDays,
  type StandIn,
  type StandInDraft,
  type StandInList,
} from '../lib/standIns';

const STATES = {
  active: { label: 'Now', tone: 'good' },
  upcoming: { label: 'Coming', tone: 'warn' },
  over: { label: 'Over', tone: 'muted' },
  ended: { label: 'Handed back', tone: 'muted' },
} as const;

const errorOf = (err: unknown, fallback: string) => {
  const message = err instanceof Error && err.message ? err.message : fallback;
  return message.charAt(0).toUpperCase() + message.slice(1);
};

function StandInRow({
  row,
  disabled,
  ending,
  onEdit,
  onEnd,
}: {
  readonly row: StandIn;
  readonly disabled: boolean;
  readonly ending: boolean;
  readonly onEdit?: (() => void) | undefined;
  readonly onEnd?: (() => void) | undefined;
}) {
  const state = STATES[row.state];
  const mayEdit = Boolean(onEdit) && row.can_edit;
  const mayEnd = Boolean(onEnd) && row.can_end;
  return (
    <li className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2">
      <div className="flex items-start gap-2">
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
            {`${row.stand_in_name} for ${row.approver_name}`}
          </span>
          <span className={cn(chromeText.xs, 'block text-ink3')}>
            {`${standInDays(row)} · ${standInCovers(row.record_types)}`}
          </span>
        </span>
        <Chip tone={state.tone} icon={null}>
          {state.label}
        </Chip>
      </div>
      {(mayEdit || mayEnd) && (
        <div className="flex flex-wrap gap-2">
          {mayEdit && (
            <Btn size="xs" variant="ghost" disabled={disabled} onClick={onEdit}>
              Change
            </Btn>
          )}
          {mayEnd && (
            <Btn
              size="xs"
              variant="quiet"
              disabled={disabled && !ending}
              loading={ending}
              onClick={onEnd}
            >
              Hand back now
            </Btn>
          )}
        </div>
      )}
    </li>
  );
}

function StandInForm({
  id,
  list,
  draft,
  started,
  busy,
  onChange,
  onSubmit,
}: {
  readonly id: string;
  readonly list: StandInList;
  readonly draft: StandInDraft;
  /** The stand-in being changed has begun: who and since when stay. */
  readonly started: boolean;
  readonly busy: boolean;
  readonly onChange: (draft: StandInDraft) => void;
  readonly onSubmit: () => void;
}) {
  const mayNameFor = list.people.filter((p) => p.can_name_for);
  const others = list.people.filter((p) => p.id !== draft.approver);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    onSubmit();
  };
  const setTypes = (types: string[]) => onChange({ ...draft, types });
  return (
    <form id={id} onSubmit={submit} className="flex flex-col gap-3">
      {(mayNameFor.length > 1 || (draft.id === '' && mayNameFor[0]?.id !== draft.approver)) && (
        <Field label="Who is away" required>
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={draft.approver}
            disabled={busy || draft.id !== ''}
            onChange={(e) => onChange({ ...draft, approver: e.target.value, standIn: '' })}
          >
            {mayNameFor.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field
        label="Who stands in"
        required
        hint={
          others.length === 0
            ? 'Nobody else in this company may decide approval requests.'
            : 'Somebody who may already decide approval requests here. They see nothing more than they do now.'
        }
      >
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={draft.standIn}
          disabled={busy || started}
          onChange={(e) => onChange({ ...draft, standIn: e.target.value })}
        >
          <option value="">Choose a person</option>
          {others.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </Field>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="First day" required>
          <TextInput
            type="date"
            value={draft.from}
            min={started ? undefined : list.today}
            disabled={busy || started}
            onChange={(e) => onChange({ ...draft, from: e.target.value })}
          />
        </Field>
        <Field
          label="Last day"
          required
          quickFill={
            <QuickFillChips
              label="Stand-in duration presets"
              activeValue={draft.to}
              disabled={busy}
              onPick={(value) => onChange({ ...draft, to: value })}
              options={[3, 7, 14, 30].map((days) => {
                const base = new Date(`${draft.from || list.today}T00:00:00`);
                base.setDate(base.getDate() + days);
                const iso = `${base.getFullYear()}-${String(base.getMonth() + 1).padStart(2, '0')}-${String(base.getDate()).padStart(2, '0')}`;
                return { label: `+${days}d`, value: iso };
              })}
            />
          }
        >
          <TextInput
            type="date"
            value={draft.to}
            min={draft.from > list.today ? draft.from : list.today}
            disabled={busy}
            onChange={(e) => onChange({ ...draft, to: e.target.value })}
          />
        </Field>
      </div>
      <details open={draft.types.length > 0 || undefined}>
        <summary className={cn(chromeText.sm, 'cursor-pointer py-1 font-medium text-ink2')}>
          {`Which requests: ${standInCovers(draft.types).toLowerCase()}`}
        </summary>
        <div className="mt-1.5 flex flex-col gap-1.5">
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Select requests to limit it to them. Requests sent from a till are never included.
          </p>
          <MultiPillChoiceGroup
            aria-label="Which requests the stand-in covers"
            values={draft.types}
            onChange={setTypes}
            disabled={busy}
            options={list.record_types.map((type) => ({
              value: type,
              label: requestLabel(type),
            }))}
          />
        </div>
      </details>
    </form>
  );
}

/**
 * Who decides approval requests for somebody who is away, from one day to
 * another (`listApprovalStandIns`, `saveApprovalStandIn`, `endApprovalStandIn`).
 */
export function StandInSheet({
  open,
  onClose,
  stands,
  userId,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly stands: ErpResource<StandInList>;
  readonly userId: string;
}) {
  const toast = useToast();
  const formId = useId();
  const list = stands.data;
  const [draft, setDraft] = useState<StandInDraft | null>(null);
  const [before, setBefore] = useState<StandInDraft | null>(null);
  const [busy, setBusy] = useState('');
  const busyRef = useRef(false);
  const [error, setError] = useState<string | null>(null);

  const start = (next: StandInDraft | null) => {
    setDraft(next);
    setBefore(next);
    setError(null);
  };
  useEffect(() => {
    if (!open) start(null);
  }, [open]);

  const dirty = open && draft !== null && JSON.stringify(draft) !== JSON.stringify(before);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);

  const send = async (
    name: string,
    body: Record<string, unknown>,
    busyWith: string,
    done: string,
  ) => {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(busyWith);
    setError(null);
    try {
      await callErpFunction(name, body);
      invalidateErpResources('operations:inbox');
      toast.push(done, 'success');
      start(null);
    } catch (err) {
      setError(errorOf(err, 'Could not save.'));
    } finally {
      busyRef.current = false;
      setBusy('');
    }
  };
  const save = () => {
    if (!draft || busyRef.current) return;
    const problem = draftProblem(draft);
    if (problem) {
      setError(problem);
      return;
    }
    void send(
      'saveApprovalStandIn',
      {
        ...(draft.id ? { id: draft.id } : {}),
        approver_id: draft.approver,
        stand_in_id: draft.standIn,
        starts_on: draft.from,
        ends_on: draft.to,
        record_types: draft.types,
      },
      'save',
      'Stand-in saved. They have been told.',
    );
  };

  const current = (list?.items ?? []).filter(isCurrent);
  const past = (list?.items ?? []).filter((row) => !isCurrent(row));
  const editing = list?.items.find((row) => row.id === draft?.id);
  return (
    <Sheet
      open={open}
      size="lg"
      onClose={busy ? () => undefined : close}
      title="Stand-ins"
      subtitle="Somebody else decides the approval requests that wait for you while you are away."
      footer={
        draft ? (
          <>
            <DialogShortcutHint label="to save" className="me-auto" />
            <Btn variant="quiet" disabled={busy !== ''} onClick={() => guard(() => start(null))}>
              Back
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              loading={busy === 'save'}
              icon={<UserCheckIcon className="size-3.5" />}
            >
              {draft.id ? 'Save' : 'Name the stand-in'}
            </Btn>
          </>
        ) : (
          <>
            <Btn variant="quiet" disabled={busy !== ''} onClick={close}>
              Close
            </Btn>
            <Btn
              variant="primary"
              disabled={busy !== '' || !list || list.people.every((p) => !p.can_name_for)}
              icon={<UserCheckIcon className="size-3.5" />}
              onClick={() => list && start(newDraft(list, userId))}
            >
              Name a stand-in
            </Btn>
          </>
        )
      }
    >
      <div className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        {stands.error && !list ? (
          <LoadFailed what="the stand-ins" error={stands.error} onRetry={stands.reload} />
        ) : !list ? (
          <div role="status" aria-label="Loading stand-ins" className="flex flex-col gap-2">
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        ) : draft ? (
          <StandInForm
            id={formId}
            list={list}
            draft={draft}
            started={editing?.state === 'active'}
            busy={busy !== ''}
            onChange={setDraft}
            onSubmit={save}
          />
        ) : (
          <>
            {current.length === 0 && (
              <p className={cn(chromeText.sm, 'py-4 text-center text-ink3')}>
                Nobody stands in for anybody now. Name one before you go on leave, so requests do
                not wait for you.
              </p>
            )}
            {current.length > 0 && (
              <ul aria-label="Current stand-ins" className="flex flex-col gap-2">
                {current.map((row) => (
                  <StandInRow
                    key={row.id}
                    row={row}
                    disabled={busy !== ''}
                    ending={busy === row.id}
                    onEdit={row.can_edit ? () => start(draftOf(row)) : undefined}
                    onEnd={
                      row.can_end
                        ? () =>
                            void send(
                              'endApprovalStandIn',
                              { id: row.id },
                              row.id,
                              `${row.stand_in_name} no longer decides for ${row.approver_name}`,
                            )
                        : undefined
                    }
                  />
                ))}
              </ul>
            )}
            {past.length > 0 && (
              <details>
                <summary className={cn(chromeText.sm, 'cursor-pointer py-1 text-ink2')}>
                  {`Earlier (${past.length})`}
                </summary>
                <ul aria-label="Earlier stand-ins" className="mt-1 flex flex-col gap-2">
                  {past.map((row) => (
                    <StandInRow key={row.id} row={row} disabled={false} ending={false} />
                  ))}
                </ul>
              </details>
            )}
          </>
        )}
      </div>
      {prompt}
    </Sheet>
  );
}
