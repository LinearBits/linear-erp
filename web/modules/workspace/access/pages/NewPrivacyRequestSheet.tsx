import { useId, useState, type FormEvent } from 'react';
import {
  Btn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  QuickFillChips,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { ErpFormError } from '@erp/components/ErpFormError';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  createPrivacyRequest,
  type PersonKind,
  type PrivacyRequest,
  type PrivacyRequestKind,
} from '../lib/privacy';
import { errorText } from '../lib/format';

const PEOPLE = [
  { value: 'customer', label: 'Customer' },
  { value: 'employee', label: 'Former employee' },
] as const;
const KINDS = [
  { value: 'export', label: 'A copy of their data' },
  { value: 'erase', label: 'To be erased' },
] as const;

/** Records what a person asked for and when; answering it happens on the request itself. */
export function NewPrivacyRequestSheet({
  person,
  onClose,
  onCreated,
}: {
  /** Somebody already chosen, from their own page. */
  readonly person: { readonly kind: PersonKind; readonly id: string } | null;
  readonly onClose: () => void;
  readonly onCreated: (request: PrivacyRequest) => void;
}) {
  const toast = useToast();
  const formId = useId();
  const today = localIsoDay();
  const [personKind, setPersonKind] = useState<PersonKind>(person?.kind ?? 'customer');
  const [personId, setPersonId] = useState(person?.id ?? '');
  const [kind, setKind] = useState<PrivacyRequestKind>('export');
  const [received, setReceived] = useState(today);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(
    note !== '' || received !== today || personId !== (person?.id ?? ''),
  );
  const close = () => guard(onClose);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!personId) {
      setError('Choose the person first.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const request = await createPrivacyRequest({
        person_kind: personKind,
        person_id: personId,
        kind,
        received_on: received,
        note: note.trim(),
      });
      toast.push('The request is recorded', 'success');
      onCreated(request);
    } catch (err) {
      setError(errorText(err, 'The request was not recorded.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : close}
      title="New privacy request"
      subtitle="Nothing is sent or erased yet. You check it on the next screen."
      footer={
        <>
          <DialogShortcutHint label="to record" className="me-auto" />
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Record request
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        <Segments
          label="Who is asking"
          options={PEOPLE}
          value={personKind}
          onChange={(value) => {
            setPersonKind(value);
            setPersonId('');
          }}
        />
        <Field label={personKind === 'customer' ? 'Customer' : 'Employee'} required>
          <RefPicker
            key={personKind}
            entity={personKind === 'customer' ? 'Customer' : 'Employee'}
            name="person_id"
            label={personKind === 'customer' ? 'Customer' : 'Employee'}
            value={personId}
            onChange={setPersonId}
            allowCreate={false}
            placeholder="Search by name, email or phone"
          />
        </Field>
        <Segments label="What they ask for" options={KINDS} value={kind} onChange={setKind} />
        <Field
          label="Asked on"
          required
          hint="The days to answer count from here."
          quickFill={
            <QuickFillChips
              label="Quick received dates"
              activeValue={received}
              onPick={setReceived}
              options={[0, -1, -3].map((offset) => {
                const d = new Date(`${today}T00:00:00`);
                d.setDate(d.getDate() + offset);
                const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                return {
                  label: offset === 0 ? 'Today' : offset === -1 ? 'Yesterday' : '3d ago',
                  value: iso,
                };
              })}
            />
          }
        >
          <TextInput
            type="date"
            required
            max={today}
            value={received}
            onChange={(e) => setReceived(e.target.value)}
          />
        </Field>
        <Field
          label="Note"
          hint="How they asked and how you checked it was them. It is removed when they are erased."
        >
          <textarea
            className={INPUT_CLS}
            rows={3}
            maxLength={2000}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
