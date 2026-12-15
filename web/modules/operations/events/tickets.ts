import {
  defineEntitySurface,
  type ErpActionInput,
  type ErpEntityField,
  type ErpRecord,
} from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { callForRecord } from '@erp/components/entityActions';
import { EVENT_REF, TICKET_TYPE_REF } from './fields';

const TICKET_STATUS: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: [
    { value: 'issued', label: 'Valid', tone: 'accent' },
    { value: 'checked_in', label: 'Checked in', tone: 'good' },
    { value: 'voided', label: 'Voided', tone: 'bad' },
  ],
};

export const TICKET_FIELDS: readonly ErpEntityField[] = [
  { key: 'ticket_code', label: 'Ticket', type: 'text', column: true },
  { ...EVENT_REF, column: true },
  { ...TICKET_TYPE_REF, column: true },
  { key: 'name', label: 'Holder', type: 'text', column: true },
  { ...TICKET_STATUS, column: true },
  { key: 'issued_at', label: 'Sold', type: 'datetime', column: true },
  { key: 'checked_in_at', label: 'Checked in at', type: 'datetime', column: false },
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: false },
  { key: 'void_reason', label: 'Voided because', type: 'text', column: false },
];

const voidTicket = callForRecord('voidTicket');

/** Voiding returns the place to its ticket type, so that list re-reads too. */
async function voidAndRestock(record: ErpRecord, input: ErpActionInput): Promise<unknown> {
  const result = await voidTicket(record, input);
  invalidateErpResources('entity:TicketType:');
  return result;
}

/** Issued tickets (linear-erp `IssuedTickets`): sold by the box office, checked in or voided here. */
export const issuedTicketsSurface = defineEntitySurface({
  id: 'tickets',
  entity: 'IssuedTicket',
  title: 'Issued tickets',
  noun: 'Ticket',
  description:
    'Every ticket sold, with whether it has been used. Voiding a ticket puts its place back on sale.',
  resource: 'issuedtickets',
  titleField: 'ticket_code',
  defaultSort: '-created_at',
  searchFields: ['ticket_code', 'name'],
  statusTabs: ['issued', 'checked_in', 'voided'],
  backendModules: ['ticketing'],
  fields: TICKET_FIELDS,
  actions: [
    {
      id: 'check-in',
      label: 'Check in',
      from: ['issued'],
      run: callForRecord('redeemTicket'),
      done: 'Checked in',
    },
    {
      id: 'void',
      label: 'Void',
      from: ['issued'],
      danger: true,
      reason: { label: 'Why is it voided?', required: true },
      run: voidAndRestock,
      done: 'Ticket voided; its place is back on sale',
    },
  ],
});
