import type { ErpFormPreset } from '@erp/kit/entity';

export const SUPPORT_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'urgent-blocker',
    label: 'Urgent Blocker',
    description: 'High-severity outage or service blocker escalated immediately.',
    values: {
      priority: 'urgent',
      channel: 'phone',
      subject: 'Urgent issue blocking service',
    },
  },
  {
    id: 'order-delivery',
    label: 'Order / Delivery Issue',
    description: 'Missing, delayed, or damaged order requiring fulfillment follow-up.',
    values: {
      priority: 'high',
      channel: 'email',
      subject: 'Order or delivery issue',
    },
  },
  {
    id: 'billing-refund',
    label: 'Billing / Refund',
    description: 'Invoice discrepancy, payment check, or refund request.',
    values: {
      priority: 'normal',
      channel: 'email',
      subject: 'Billing or refund inquiry',
    },
  },
  {
    id: 'walk-in-inquiry',
    label: 'Walk-in Inquiry',
    description: 'In-person question or request logged at the counter.',
    values: {
      priority: 'low',
      channel: 'walk_in',
      subject: 'Walk-in customer inquiry',
    },
  },
  {
    id: 'return-exchange',
    label: 'Return or exchange',
    description:
      'They want to send something back or swap it. Write the order number in the details.',
    values: {
      priority: 'normal',
      channel: 'email',
      subject: 'Return or exchange request',
      description: 'Order number:\nItem:\nWhy it comes back:\nRefund or exchange:',
    },
  },
  {
    id: 'faulty-product',
    label: 'Faulty product or repair',
    description: 'Something stopped working. Ask for a photo and the day of purchase.',
    values: {
      priority: 'high',
      channel: 'phone',
      subject: 'Faulty product',
      description: 'Product and serial number:\nBought on:\nWhat happens:\nPhoto received:',
    },
  },
  {
    id: 'account-access',
    label: 'Cannot sign in',
    description: 'An account or portal problem. Confirm who is asking before you change anything.',
    values: {
      priority: 'high',
      channel: 'email',
      subject: 'Cannot sign in to the account',
      description: 'Email on the account:\nExact error message:\nIdentity confirmed:',
    },
  },
  {
    id: 'complaint',
    label: 'Complaint about service',
    description: 'They were treated badly or waited too long. Answer the same day.',
    values: {
      priority: 'high',
      channel: 'phone',
      subject: 'Complaint about our service',
      description: 'What happened:\nWhen and where:\nWho they talked to:\nWhat they ask for:',
    },
  },
  {
    id: 'product-question',
    label: 'Question before buying',
    description: 'Price, size, stock or delivery. A quick answer can win the sale.',
    values: {
      priority: 'normal',
      channel: 'chat',
      subject: 'Question about a product',
      description: 'Product:\nQuestion:\nNeeded by:',
    },
  },
  {
    id: 'invoice-copy',
    label: 'Invoice copy or correction',
    description: 'They need the document again, or a detail on it is wrong.',
    values: {
      priority: 'low',
      channel: 'email',
      subject: 'Invoice copy or correction',
      description: 'Invoice number:\nWhat should change:\nSend it to:',
    },
  },
];
