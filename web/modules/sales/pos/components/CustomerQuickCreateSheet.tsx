import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { createQuickCustomer } from '../lib/posRegisterApi';
import { errorText } from '../lib/errors';

/** Inline sheet to add a Customer from the POS cart without leaving the till. */
export function CustomerQuickCreateSheet({
  onClose,
  onCreated,
}: {
  readonly onClose: () => void;
  readonly onCreated: (customerId: string) => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [fullName, setFullName] = useState('');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [taxExempt, setTaxExempt] = useState(false);
  const [wantsOffers, setWantsOffers] = useState(false);
  const dirty = useEdited(fullName, phone, email, taxExempt, wantsOffers);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!fullName.trim()) {
      setError('Customer name is required.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const created = await createQuickCustomer({
        fullName,
        phone,
        email,
        taxExempt,
        wantsOffers,
      });
      const id = String(created['id'] ?? '');
      if (!id) throw new Error('Server returned no customer id.');
      invalidateErpResources('entity:Customer');
      invalidateErpResources('pos:customer:');
      toast.push('Customer created and attached to cart', 'success');
      onCreated(id);
      onClose();
    } catch (err) {
      setError(errorText(err, 'Could not create customer.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      title="New customer"
      subtitle="Attach a new customer profile directly to this sale."
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" type="submit" form={formId} disabled={busy} aria-busy={busy}>
            Save & attach
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={submit} className="flex flex-col gap-3">
        <Field label="Full name" required>
          <TextInput
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="e.g. Nadia Mansour"
            autoFocus
            className={INPUT_CLS}
          />
        </Field>
        <Field label="Phone">
          <TextInput
            type="tel"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            placeholder="+20 100 000 0000"
            className={INPUT_CLS}
          />
        </Field>
        <Field label="Email">
          <TextInput
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="nadia@example.com"
            className={INPUT_CLS}
          />
        </Field>
        <label className="flex cursor-pointer items-center gap-2 text-[13px] text-ink">
          <input
            type="checkbox"
            checked={taxExempt}
            onChange={(e) => setTaxExempt(e.target.checked)}
            className="size-4 rounded border-edge accent-[var(--eh-ink)]"
          />
          Tax exempt customer
        </label>
        <label className="flex cursor-pointer items-center gap-2 text-[13px] text-ink">
          <input
            type="checkbox"
            checked={wantsOffers}
            onChange={(e) => setWantsOffers(e.target.checked)}
            className="size-4 rounded border-edge accent-[var(--eh-ink)]"
          />
          They agree to get offers and news
        </label>
        {error && <ErpFormError>{error}</ErpFormError>}
      </form>
    </ErpDialog>
  );
}
