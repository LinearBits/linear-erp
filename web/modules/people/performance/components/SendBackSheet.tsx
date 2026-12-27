import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText, type Review } from '../lib/performanceHub';

/**
 * Sends a submitted review back to draft with the approver's reason
 * (`rejectPerformanceReview`). Each review it opens for starts with a blank
 * reason; closing with a reason typed asks before discarding it.
 */
export function SendBackSheet({
  review,
  subtitle,
  onClose,
  onSent,
}: {
  readonly review: Review | null;
  readonly subtitle: string | undefined;
  readonly onClose: () => void;
  readonly onSent: (review: Review) => void;
}) {
  const formId = useId();
  const [openedFor, setOpenedFor] = useState<Review | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (review !== openedFor) {
    setOpenedFor(review);
    if (review) {
      setReason('');
      setError(null);
    }
  }

  const { guard, prompt } = useUnsavedChanges(review !== null && reason.trim() !== '', {
    title: 'Discard your reason?',
    body: 'The review stays submitted and what you wrote is lost.',
    cancelLabel: 'Keep writing',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };

  const sendBack = async (event: FormEvent) => {
    event.preventDefault();
    if (!review || !reason.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('rejectPerformanceReview', { id: review.id, reason: reason.trim() });
      onSent(review);
    } catch (err) {
      setError(errorText(err, 'Could not send the review back.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Sheet
        open={review !== null}
        onClose={close}
        title="Send the review back"
        subtitle={subtitle}
        footer={
          <>
            <Btn variant="quiet" disabled={busy} onClick={close}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="danger"
              loading={busy}
              disabled={!reason.trim()}
            >
              Send back
            </Btn>
          </>
        }
      >
        <ErpStack as="form" id={formId} onSubmit={(event) => void sendBack(event)}>
          {error && <ErpFormError>{error}</ErpFormError>}
          <p className={cn(chromeText.sm, 'text-ink2')}>
            The review returns to draft. Its reviewer sees your reason and can change it.
          </p>
          <Field label="What should change" required>
            <TextArea
              placeholder="Please add an example for the teamwork score."
              value={reason}
              rows={3}
              required
              autoFocus
              onChange={(event) => setReason(event.target.value)}
            />
          </Field>
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
