import { useId, useState, type FormEvent } from 'react';
import { PencilIcon, Trash2Icon, UsersIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { isErased } from '@erp/components/PersonPrivacy';
import { ConfirmDialog, Sheet, SheetCancel } from '@erp/components/Sheet';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  contactsKey,
  EMPTY_CONTACT,
  fetchContacts,
  invoiceRecipients,
  removeContact,
  saveContact,
  type ContactDraft,
  type CustomerContact,
} from '../lib/contacts';

const errorText = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

/** The people to speak to at a customer, and which of them get its invoices. */
export function ContactsSection({
  customerId,
  record,
}: {
  readonly customerId: string;
  readonly record: ErpRecord;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [editing, setEditing] = useState<ContactDraft | null>(null);
  const [removing, setRemoving] = useState<CustomerContact | null>(null);
  const [busy, setBusy] = useState(false);
  const contacts = useErpResource(contactsKey(customerId), (signal) =>
    fetchContacts(customerId, signal),
  );
  const list = contacts.data ?? [];
  const canEdit = can('customers:edit') && !isErased(record) && record['archived'] !== true;

  const remove = async () => {
    if (!removing) return;
    setBusy(true);
    try {
      await removeContact(customerId, removing.id);
      toast.push(`${removing.name} was removed`, 'success');
      setRemoving(null);
    } catch (err) {
      toast.push(errorText(err, 'The person was not removed.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpSection
      id="contacts"
      title="People to speak to"
      icon={UsersIcon}
      padded
      actions={
        canEdit ? (
          <Btn size="xs" onClick={() => setEditing(EMPTY_CONTACT)}>
            Add a person
          </Btn>
        ) : undefined
      }
    >
      {contacts.data && contacts.lastError && (
        <RefreshFailed
          quiet
          what="the latest list of people"
          error={contacts.lastError}
          onRetry={contacts.reload}
        />
      )}
      {contacts.error && !contacts.data ? (
        <LoadFailed
          bare
          title="Could not load the people at this customer."
          error={contacts.error}
          onRetry={contacts.reload}
        />
      ) : contacts.loading && !contacts.data ? (
        <Skeleton className="h-10 w-full" />
      ) : list.length === 0 ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          Nobody is added yet. Add the people who order, who sign and who pay.
        </p>
      ) : (
        <>
          <ul
            aria-label="People to speak to"
            className="m-0 flex list-none flex-col gap-2 p-0 [&>li+li]:border-t [&>li+li]:border-edge [&>li+li]:pt-2"
          >
            {list.map((contact) => (
              <li key={contact.id} className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 flex-col gap-0.5">
                  <span
                    className={cn(chromeText.sm, 'flex flex-wrap items-center gap-1.5 text-ink')}
                  >
                    <span className="break-words">{contact.name}</span>
                    {contact.role && <span className="text-ink3">{contact.role}</span>}
                    {contact.gets_invoices && (
                      <Chip tone="good" icon={null}>
                        Gets invoices
                      </Chip>
                    )}
                  </span>
                  <span className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 break-all text-ink2')}>
                    {contact.email && <a href={`mailto:${contact.email}`}>{contact.email}</a>}
                    {contact.phone && (
                      <a href={`tel:${contact.phone.replace(/\s/g, '')}`}>{contact.phone}</a>
                    )}
                  </span>
                </div>
                {canEdit && (
                  <span className="flex shrink-0 gap-1">
                    <Btn
                      size="xs"
                      variant="quiet"
                      icon={<PencilIcon className="size-3.5" />}
                      aria-label={`Change ${contact.name}`}
                      onClick={() => setEditing(contact)}
                    />
                    <Btn
                      size="xs"
                      variant="quiet"
                      icon={<Trash2Icon className="size-3.5" />}
                      aria-label={`Remove ${contact.name}`}
                      onClick={() => setRemoving(contact)}
                    />
                  </span>
                )}
              </li>
            ))}
          </ul>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{invoiceRecipients(list)}</p>
        </>
      )}
      {editing && (
        <ContactSheet customerId={customerId} contact={editing} onClose={() => setEditing(null)} />
      )}
      <ConfirmDialog
        open={removing !== null}
        title={`Remove ${removing?.name ?? 'this person'}?`}
        body={
          removing?.gets_invoices
            ? 'Their details are deleted, and they get no more invoices.'
            : 'Their details are deleted.'
        }
        confirmLabel="Remove"
        busy={busy}
        onConfirm={() => void remove()}
        onClose={() => setRemoving(null)}
      />
    </ErpSection>
  );
}

function ContactSheet({
  customerId,
  contact,
  onClose,
}: {
  readonly customerId: string;
  readonly contact: ContactDraft;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [draft, setDraft] = useState<ContactDraft>(contact);
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const set = (patch: Partial<ContactDraft>) => setDraft((d) => ({ ...d, ...patch }));
  const dirty = (Object.keys(EMPTY_CONTACT) as (keyof ContactDraft)[]).some(
    (field) => draft[field] !== contact[field],
  );
  const noName = draft.name.trim() === '';
  const noEmail = draft.gets_invoices && draft.email.trim() === '';

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setChecked(true);
    if (busy || noName) return;
    setBusy(true);
    setError(null);
    try {
      await saveContact(customerId, draft);
      toast.push(`${draft.name.trim()} is saved`, 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'The person was not saved.'));
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={dirty}
      discardBody="What you entered about this person has not been saved."
      busy={busy}
      title={draft.id ? `Change ${contact.name}` : 'Add a person'}
      footer={
        <>
          <SheetCancel />
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Save
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        inert={busy}
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Name" required error={checked && noName ? 'Enter their name.' : undefined}>
          <TextInput
            placeholder="Maria Lopez"
            autoFocus
            value={draft.name}
            maxLength={200}
            onChange={(e) => set({ name: e.target.value })}
          />
        </Field>
        <Field label="What they do" hint="For example owner, buyer or accountant.">
          <TextInput
            placeholder="Accounts payable"
            value={draft.role}
            maxLength={200}
            onChange={(e) => set({ role: e.target.value })}
          />
        </Field>
        <Field
          label="Email"
          error={noEmail && checked ? 'Enter an address to send invoices to.' : undefined}
        >
          <TextInput
            placeholder="maria@example.com"
            type="email"
            value={draft.email}
            onChange={(e) => set({ email: e.target.value })}
          />
        </Field>
        <Field label="Phone">
          <TextInput
            placeholder="+1 555 010 0142"
            type="tel"
            value={draft.phone}
            maxLength={200}
            onChange={(e) => set({ phone: e.target.value })}
          />
        </Field>
        <ErpSwitch
          label="Gets invoices, statements and payment reminders"
          checked={draft.gets_invoices}
          onChange={(gets_invoices) => set({ gets_invoices })}
        />
      </form>
    </Sheet>
  );
}
