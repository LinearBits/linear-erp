import type { ErpEntityField, ErpFieldOption } from '@erp/kit/entity';

export const EVENT_STATUS_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral' },
  { value: 'scheduled', label: 'Scheduled', tone: 'accent' },
  { value: 'published', label: 'On sale', tone: 'accent' },
  { value: 'active', label: 'Live', tone: 'good' },
  { value: 'completed', label: 'Finished', tone: 'good' },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
];

export const EVENT_REF: ErpEntityField = {
  key: 'event_id',
  label: 'Event',
  type: 'ref',
  refEntity: 'Event',
};
export const TICKET_TYPE_REF: ErpEntityField = {
  key: 'ticket_type_id',
  label: 'Ticket type',
  type: 'ref',
  refEntity: 'TicketType',
};
