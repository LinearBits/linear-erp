import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { errorText } from './shared';
import { SourcePicker, sourcePayload, type PickedSource } from './SourcePicker';

/** Says which invoice or till sale the goods of a request written by hand were bought on. */
export function LinkDocumentSheet({
  id,
  title,
  onClose,
  onLinked,
}: {
  readonly id: string;
  readonly title: string;
  readonly onClose: () => void;
  readonly onLinked: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [picked, setPicked] = useState<PickedSource>({ kind: 'invoice', id: '' });
  const [missing, setMissing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (!picked.id) {
      setMissing(true);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('linkRmaDocument', { id, ...sourcePayload(picked) });
      toast.push('Linked: its items are matched to what was sold', 'success');
      onLinked();
    } catch (err) {
      setError(errorText(err, 'It was not linked. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      dirty={picked.id !== ''}
      busy={busy}
      title="Link what it was bought on"
      subtitle={title}
      footer={
        <>
          <ErpDialogCancel />
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Link it
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        onSubmit={(event) => void submit(event)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          The refund, credit or replacement is made from this document, at the prices on it.
        </p>
        <SourcePicker
          value={picked}
          error={missing && !picked.id ? 'Choose the document.' : undefined}
          onChange={(next) => {
            setPicked(next);
            setMissing(false);
            setError(null);
          }}
        />
      </form>
    </ErpDialog>
  );
}
