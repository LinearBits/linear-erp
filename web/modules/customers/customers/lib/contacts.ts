import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** A person to speak to at a customer (`listCustomerContacts`). */
export interface CustomerContact {
  readonly id: string;
  readonly name: string;
  readonly role: string;
  readonly email: string;
  readonly phone: string;
  readonly gets_invoices: boolean;
}

export type ContactDraft = Omit<CustomerContact, 'id'> & { readonly id?: string };

export const EMPTY_CONTACT: ContactDraft = {
  name: '',
  role: '',
  email: '',
  phone: '',
  gets_invoices: false,
};

export const contactsKey = (customerId: string) => `customers:contacts:${customerId}`;

interface ContactsAnswer {
  readonly contacts?: readonly CustomerContact[] | null;
}

export async function fetchContacts(
  customerId: string,
  signal: AbortSignal,
): Promise<readonly CustomerContact[]> {
  const data = await callErpFunction<ContactsAnswer | null>(
    'listCustomerContacts',
    { customer_id: customerId },
    signal,
  );
  return data?.contacts ?? [];
}

export async function saveContact(customerId: string, draft: ContactDraft): Promise<void> {
  await callErpFunction('saveCustomerContact', {
    customer_id: customerId,
    ...(draft.id ? { id: draft.id } : {}),
    name: draft.name.trim(),
    role: draft.role.trim(),
    email: draft.email.trim(),
    phone: draft.phone.trim(),
    gets_invoices: draft.gets_invoices,
  });
  invalidateErpResources(contactsKey(customerId));
}

export async function removeContact(customerId: string, id: string): Promise<void> {
  await callErpFunction('removeCustomerContact', { customer_id: customerId, id });
  invalidateErpResources(contactsKey(customerId));
}

/** Who a customer's invoices go to, in one sentence. */
export function invoiceRecipients(contacts: readonly CustomerContact[]): string {
  const chosen = contacts.filter((c) => c.gets_invoices).map((c) => c.name);
  if (chosen.length === 0) {
    return 'Invoices, statements and payment reminders go to the customer’s own email address.';
  }
  return `Invoices, statements and payment reminders go to ${new Intl.ListFormat('en', { type: 'conjunction' }).format(chosen)}.`;
}
