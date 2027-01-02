import { useId, useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { Btn, Field, TextArea } from '@linearbits/sdk/ui';
import type { ErpEntityAction } from '@erp/kit/entity';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { focusFirstInvalid } from '@erp/components/ErpFormError';

/** Asks for the reason of a request's step before it runs. */
export function StepSheet({
  action,
  title,
  subtitle,
  busy,
  onRun,
  onClose,
}: {
  readonly action: ErpEntityAction;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly busy: boolean;
  readonly onRun: (reason: string) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [reason, setReason] = useState('');
  const [error, setError] = useState<string | null>(null);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (action.reason?.required && !reason.trim()) {
      flushSync(() => setError('Say why, so the customer can be told.'));
      focusFirstInvalid(formRef.current);
      return;
    }
    onRun(reason.trim());
  };

  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      onClose={onClose}
      dirty={reason.trim() !== ''}
      busy={busy}
      title={title}
      subtitle={subtitle}
      footer={
        <>
          <ErpDialogCancel />
          <Btn
            type="submit"
            form={formId}
            variant={action.danger ? 'danger' : 'primary'}
            loading={busy}
          >
            {action.label}
          </Btn>
        </>
      }
    >
      <form id={formId} ref={formRef} noValidate onSubmit={submit}>
        <Field
          label={action.reason?.label ?? 'Reason'}
          required={action.reason?.required === true}
          error={error}
        >
          <TextArea
            placeholder="The return window ended last month."
            value={reason}
            rows={3}
            autoFocus
            onChange={(e) => {
              setReason(e.target.value);
              setError(null);
            }}
          />
        </Field>
      </form>
    </ErpDialog>
  );
}
