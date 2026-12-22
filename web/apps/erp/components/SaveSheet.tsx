import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { ErpFormError, focusFirstInvalid } from './ErpFormError';
import { Sheet } from './Sheet';
import { useUnsavedChanges } from './UnsavedChanges';

/** A small form in a sheet: checks, saves, and says what went wrong. Mount it to open it. */
export function SaveSheet({
  title,
  subtitle,
  saveLabel,
  saved,
  changed,
  saving,
  setSaving,
  check,
  save,
  onClose,
  onDone,
  children,
}: {
  readonly title: string;
  readonly subtitle: string;
  readonly saveLabel: string;
  readonly saved: string;
  readonly changed: boolean;
  readonly saving: boolean;
  readonly setSaving: (saving: boolean) => void;
  /** Marks what is wrong; true when nothing is. */
  readonly check: () => boolean;
  readonly save: () => Promise<unknown>;
  readonly onClose: () => void;
  readonly onDone: () => void;
  readonly children: ReactNode;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [error, setError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  const { guard, prompt } = useUnsavedChanges(changed, {
    body: 'What you typed here has not been saved.',
  });
  const close = () => {
    if (!saving) guard(onClose);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setError(null);
    if (!check()) {
      setFailedTries((n) => n + 1);
      return;
    }
    setSaving(true);
    try {
      await save();
      toast.push(saved, 'success');
      onDone();
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It did not save.');
    } finally {
      setSaving(false);
    }
  };
  return (
    <Sheet
      open
      onClose={close}
      title={title}
      subtitle={subtitle}
      footer={
        <>
          <Btn variant="quiet" disabled={saving} onClick={close}>
            Back
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={saving}>
            {saving ? 'Saving…' : saveLabel}
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={formId}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        {children}
      </form>
      {prompt}
    </Sheet>
  );
}
