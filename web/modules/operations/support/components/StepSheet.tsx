import { useRef, useState } from 'react';
import { Btn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/records';
import { STEP_LABEL, type SupportMove } from '../lib/supportBoard';

interface StepSheetState {
  readonly move: SupportMove | null;
  readonly note: string;
  readonly setNote: (note: string) => void;
  readonly busy: boolean;
  readonly error: string | null;
  readonly close: () => void;
  readonly submit: () => void;
}

/**
 * Escalate, resolve or close a ticket or case. A step without a note runs at
 * once (a failure is toasted, with `failure` as the fallback message); one
 * that takes a note opens the step sheet first.
 */
export function useSupportStep<T>(
  run: (target: T, move: SupportMove, reason: string) => Promise<void>,
  failure = 'Could not save it.',
) {
  const toast = useToast();
  const [pending, setPending] = useState<{ readonly target: T; readonly move: SupportMove } | null>(
    null,
  );
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [running, setRunning] = useState(false);
  const submitting = useRef(false);
  const [error, setError] = useState<string | null>(null);

  const start = (target: T, move: SupportMove): Promise<void> | undefined => {
    if (submitting.current || pending) return;
    if (!move.reason) {
      submitting.current = true;
      setRunning(true);
      return run(target, move, '')
        .catch((err: unknown) => {
          toast.push(errorText(err, failure), 'error');
        })
        .finally(() => {
          submitting.current = false;
          setRunning(false);
        });
    }
    setNote('');
    setError(null);
    setPending({ target, move });
    return undefined;
  };

  const submit = async () => {
    if (!pending || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      await run(pending.target, pending.move, note);
      setPending(null);
    } catch (err) {
      setError(errorText(err, 'Could not save it.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const sheet: StepSheetState = {
    move: pending?.move ?? null,
    note,
    setNote,
    busy,
    error,
    close: () => {
      if (!busy) setPending(null);
    },
    submit: () => void submit(),
  };
  /** A step is saving (one without a note, or the sheet's), so its buttons wait. */
  const stepping = running || busy;
  return { pending, start, sheet, stepping } as const;
}

/** Asks for the resolution (or the optional closing note) before a step runs. */
export function StepSheet({
  state,
  name,
  subtitle,
}: {
  readonly state: StepSheetState;
  /** What the step acts on: its number, else its noun. */
  readonly name: string;
  readonly subtitle?: string | undefined;
}) {
  const { move, note, busy, error } = state;
  const required = move?.reason === 'required';
  const { guard, prompt } = useUnsavedChanges(move !== null && note.trim() !== '', {
    title: 'Discard the note?',
    body: 'What you wrote here has not been saved.',
    confirmLabel: 'Discard note',
    cancelLabel: 'Keep writing',
  });
  const close = () => {
    if (!busy) guard(state.close);
  };
  return (
    <>
      <Sheet
        open={move !== null}
        onClose={close}
        busy={busy}
        title={move ? `${STEP_LABEL[move.step]} ${name}` : ''}
        subtitle={subtitle}
        footer={
          <>
            <Btn variant="quiet" onClick={close} disabled={busy}>
              Cancel
            </Btn>
            <Btn
              variant="primary"
              loading={busy}
              disabled={required && !note.trim()}
              onClick={state.submit}
            >
              {busy ? 'Saving…' : move ? STEP_LABEL[move.step] : ''}
            </Btn>
          </>
        }
      >
        <div className="flex flex-col gap-3">
          {error && <ErpFormError>{error}</ErpFormError>}
          <Field
            label={required ? 'How was it resolved?' : 'Closing note (optional)'}
            required={required}
            hint="Saved as the resolution, which the customer may see."
          >
            <TextArea
              value={note}
              rows={4}
              autoFocus
              required={required}
              disabled={busy}
              onChange={(e) => state.setNote(e.target.value)}
            />
          </Field>
        </div>
      </Sheet>
      {prompt}
    </>
  );
}
