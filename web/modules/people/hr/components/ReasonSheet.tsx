import { useEffect, useState } from 'react';
import { Btn, Field, TextArea } from '@linearbits/sdk/ui';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';

/** Asks for the reason a decision needs (a rejection the employee reads), then runs it. */
export function ReasonSheet({
  open,
  title,
  subtitle,
  label,
  confirmLabel,
  busy,
  onConfirm,
  onClose,
}: {
  readonly open: boolean;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly label: string;
  readonly confirmLabel: string;
  readonly busy: boolean;
  readonly onConfirm: (reason: string) => void;
  readonly onClose: () => void;
}) {
  const [reason, setReason] = useState('');
  useEffect(() => {
    if (open) setReason('');
  }, [open]);
  const ready = reason.trim().length > 0 && !busy;
  const { guard, prompt } = useUnsavedChanges(open && reason.trim() !== '', {
    title: 'Discard this reason?',
    body: 'The reason you typed has not been sent.',
  });
  const close = () => guard(onClose);
  return (
    <>
      <Sheet
        open={open}
        onClose={busy ? () => undefined : close}
        title={title}
        subtitle={subtitle}
        footer={
          <>
            <Btn variant="quiet" onClick={close} disabled={busy}>
              Cancel
            </Btn>
            <Btn
              variant="danger"
              disabled={!ready}
              loading={busy}
              onClick={() => onConfirm(reason.trim())}
            >
              {confirmLabel}
            </Btn>
          </>
        }
      >
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (ready) onConfirm(reason.trim());
          }}
        >
          <Field label={label} required>
            <TextArea
              value={reason}
              rows={4}
              maxLength={1000}
              required
              disabled={busy}
              onChange={(event) => setReason(event.target.value)}
            />
          </Field>
        </form>
      </Sheet>
      {prompt}
    </>
  );
}
