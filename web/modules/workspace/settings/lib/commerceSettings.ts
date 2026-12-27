import { MODULE_SETTINGS_BACKEND_MODULES } from '@erp/kit/settingsPermissions';
import { CUSTOMER_PAYMENT_TERMS } from '@erp/kit/paymentTerms';
import { opts } from './selectOptions';
import type { ModuleSettingsSchema } from './settingsSchemaTypes';

/*
 * The selling side's typed module settings (see `settingsSchema.ts`): sales,
 * tax, and the receiving keys the store rules leave out.
 */

export const SALES_SETTINGS: ModuleSettingsSchema = {
  category: 'sales',
  title: 'Sales & CRM',
  description: 'Payment terms, quotations, credit control, numbering and what invoices print.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.sales,
  sections: [
    {
      title: 'Invoices and terms',
      fields: [
        {
          key: 'default_payment_terms',
          label: 'Default payment terms',
          type: 'select',
          defaultValue: 'net_30',
          hint: 'When neither the invoice, its order nor the customer names terms.',
          options: CUSTOMER_PAYMENT_TERMS,
        },
        {
          key: 'order_invoice_status',
          label: 'Invoices made from an order start as',
          type: 'select',
          defaultValue: 'sent',
          options: opts([
            ['sent', 'Sent'],
            ['draft', 'Draft, for review'],
          ]),
        },
        {
          key: 'credit_note_window_days',
          label: 'Credit an invoice up to',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 3650,
          unit: 'days old',
          hint: '0 means no limit. A credit note rule of your own comes first.',
        },
        {
          key: 'invoice_footer',
          label: 'Invoice footer',
          type: 'longtext',
          defaultValue: '',
          maxLength: 2000,
          hint: 'Printed at the bottom of every invoice.',
        },
        {
          key: 'invoice_qr',
          label: 'Print a QR code on invoices',
          type: 'boolean',
          defaultValue: false,
          hint: 'It holds your name, tax number, the time of issue, the total and the tax. Needs your tax number in the company details.',
        },
        {
          key: 'einvoice_attach',
          label: 'Attach the electronic invoice to emails',
          type: 'boolean',
          defaultValue: false,
          hint: 'An emailed invoice or credit note then also carries an XML file (UBL 2.1). One that lacks a detail the file needs is not sent until you fill it in.',
        },
      ],
    },
    {
      title: 'Quotations',
      fields: [
        {
          key: 'quotation_validity_days',
          label: 'A new quotation is valid for',
          type: 'integer',
          defaultValue: 30,
          min: 0,
          max: 365,
          unit: 'days',
          hint: '0 means it never expires.',
        },
        {
          key: 'quotation_terms',
          label: 'Quotation terms',
          type: 'longtext',
          defaultValue: '',
          maxLength: 2000,
        },
      ],
    },
    {
      title: 'Links for customers',
      fields: [
        {
          key: 'share_links_enabled',
          label: 'Let customers open documents by a link',
          type: 'boolean',
          defaultValue: false,
          hint: 'Emails of quotations, orders, invoices, credit notes and statements then carry a link, and you can make one to send yourself. Anyone who has the link can open that one document. A customer can accept or decline a quotation there. Turning this off stops every link at once.',
        },
        {
          key: 'share_link_days',
          label: 'A link works for',
          type: 'integer',
          defaultValue: 30,
          min: 1,
          max: 365,
          unit: 'days',
          hint: 'Longer when the invoice is due or the quotation ends later than that.',
        },
        {
          key: 'payment_instructions',
          label: 'How to pay',
          type: 'longtext',
          defaultValue: '',
          maxLength: 2000,
          hint: 'Shown with an invoice or statement that is still to be paid: your bank, account number and anything the customer should write with the payment.',
        },
      ],
    },
    {
      title: 'Credit control',
      fields: [
        {
          key: 'credit_limit_action',
          label: 'An order past the credit limit',
          type: 'select',
          defaultValue: 'approval',
          options: opts([
            ['approval', 'Waits for approval'],
            ['block', 'Is refused'],
          ]),
        },
        {
          key: 'overdue_hold_days',
          label: 'Hold orders when an invoice is overdue by',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 365,
          unit: 'days',
          hint: '0 turns the hold off.',
        },
        {
          key: 'credit_check_invoices',
          label: 'Check the credit limit on invoices without an order',
          type: 'boolean',
          defaultValue: false,
        },
      ],
    },
    {
      title: 'Orders and deliveries',
      fields: [
        {
          key: 'allow_backorders',
          label: 'Confirm orders that are short of stock',
          type: 'boolean',
          defaultValue: false,
          hint: 'The order sets aside what there is and waits for the rest. Stock that arrives goes to the oldest waiting order first.',
        },
      ],
    },
    {
      title: 'Goods set aside at the till',
      fields: [
        {
          key: 'layaway',
          label: 'Set goods aside for customers who pay in parts',
          type: 'boolean',
          defaultValue: false,
          hint: 'The till takes a first payment and holds the goods until they are paid in full. They count as sold, with their invoice and VAT, on the day the customer collects them.',
        },
        {
          key: 'layaway_days',
          label: 'The customer pays the rest within',
          type: 'integer',
          defaultValue: 30,
          min: 1,
          max: 730,
          unit: 'days',
        },
        {
          key: 'layaway_first_percent',
          label: 'The first payment is at least',
          type: 'integer',
          defaultValue: 20,
          min: 0,
          max: 100,
          unit: '%',
        },
        {
          key: 'layaway_keep_percent',
          label: 'If the customer cancels, the shop keeps',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 100,
          unit: '% of what was paid',
          zeroLabel: 'Nothing',
          hint: '0 gives everything back. Each customer keeps the terms of the day their goods were set aside. Check what your local consumer rules allow.',
        },
        {
          key: 'layaway_keep_account_id',
          label: 'Income account for what the shop keeps',
          type: 'income-account',
          defaultValue: '',
          hint: 'Needed only when the shop keeps a part. Your accountant can say which one.',
        },
      ],
    },
    {
      title: 'Gift cards',
      fields: [
        {
          key: 'gift_card_validity_months',
          label: 'Gift cards expire after',
          type: 'integer',
          defaultValue: 0,
          min: 0,
          max: 120,
          unit: 'months',
          zeroLabel: 'Never',
          hint: '0 means cards never expire. New cards, sold at the till or issued here, expire this many months after the day they are issued; cards already issued keep their expiry. Some countries set a minimum validity; check local rules.',
        },
        {
          key: 'gift_card_auto_breakage',
          label: 'Recognize expired balances as income every day',
          type: 'boolean',
          defaultValue: false,
          hint: 'Value left on expired cards moves from gift card liability to gift card breakage income. Leave this off where unclaimed balances must be handed over to the state.',
        },
      ],
    },
    {
      title: 'Numbering and stock',
      fields: [
        {
          key: 'quotation_prefix',
          label: 'Quotation number prefix',
          type: 'text',
          defaultValue: 'QT',
          maxLength: 10,
          required: true,
          pattern: /^[A-Za-z0-9]+$/,
          patternHint: 'letters and digits only',
        },
        {
          key: 'sales_order_prefix',
          label: 'Sales order number prefix',
          type: 'text',
          defaultValue: 'SO',
          maxLength: 10,
          required: true,
          pattern: /^[A-Za-z0-9]+$/,
          patternHint: 'letters and digits only',
        },
        {
          key: 'default_warehouse_id',
          label: 'Sales ship from',
          type: 'warehouse',
          defaultValue: '',
          hint: 'Empty uses the company’s default warehouse.',
        },
      ],
    },
  ],
};

export const TAX_SETTINGS: ModuleSettingsSchema = {
  category: 'tax',
  title: 'Tax',
  description: 'How supplier prices and deposits treat tax, and how often VAT is filed.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.tax,
  sections: [
    {
      title: 'Tax',
      fields: [
        {
          key: 'purchase_prices_include_tax',
          label: 'Supplier prices include tax',
          type: 'boolean',
          defaultValue: false,
          hint: 'Tax is backed out of purchase order and bill prices.',
        },
        {
          key: 'tax_on_deposits',
          label: 'Tax is due when a deposit comes in',
          type: 'boolean',
          defaultValue: false,
          hint: 'Off: tax is due on the invoice only. On: the tax in a deposit is due in the period it is taken and comes off again when its invoice is made. The rule differs by country, so ask your accountant before you change it.',
        },
        {
          key: 'filing_frequency',
          label: 'VAT is filed',
          type: 'select',
          defaultValue: 'quarterly',
          hint: 'The VAT report and a new return cover the last full period.',
          options: opts([
            ['quarterly', 'Quarterly'],
            ['monthly', 'Monthly'],
          ]),
        },
      ],
    },
  ],
};

const REMINDER_WORDS =
  'Leave it empty for the standard wording. {customer}, {company}, {amount} and {days} are filled in.';

/** Mirrors platform/collectionsettings. */
export const COLLECTIONS_SETTINGS: ModuleSettingsSchema = {
  category: 'collections',
  title: 'Late payments',
  description: 'When customers who owe money are reminded, and what the email says.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.collections,
  sections: [
    {
      title: 'Automatic reminders',
      fields: [
        {
          key: 'automatic_reminders',
          label: 'Email reminders automatically',
          type: 'boolean',
          defaultValue: false,
          hint: 'Each customer with an email address gets every reminder once for their oldest unpaid invoice, between 9:00 and 17:00. A promise to pay or a dispute logged in Collections holds them back.',
        },
      ],
    },
    {
      title: 'Days after the due date',
      fields: [
        {
          key: 'reminder_days',
          label: 'Reminder from day',
          type: 'integer',
          defaultValue: 1,
          min: 1,
          max: 365,
          unit: 'days',
        },
        {
          key: 'second_notice_days',
          label: 'Second notice from day',
          type: 'integer',
          defaultValue: 15,
          min: 1,
          max: 365,
          unit: 'days',
        },
        {
          key: 'final_notice_days',
          label: 'Final notice from day',
          type: 'integer',
          defaultValue: 45,
          min: 1,
          max: 365,
          unit: 'days',
        },
        {
          key: 'escalate_days',
          label: 'Escalate from day',
          type: 'integer',
          defaultValue: 90,
          min: 1,
          max: 365,
          unit: 'days',
          hint: 'Collections marks the account to put on hold. No email is sent for this step.',
        },
      ],
    },
    {
      title: 'What the email says',
      fields: [
        {
          key: 'reminder_message',
          label: 'Reminder',
          type: 'longtext',
          defaultValue: '',
          maxLength: 4000,
          hint: REMINDER_WORDS,
        },
        {
          key: 'second_notice_message',
          label: 'Second notice',
          type: 'longtext',
          defaultValue: '',
          maxLength: 4000,
          hint: REMINDER_WORDS,
        },
        {
          key: 'final_notice_message',
          label: 'Final notice',
          type: 'longtext',
          defaultValue: '',
          maxLength: 4000,
          hint: REMINDER_WORDS,
        },
      ],
    },
  ],
};

/** The purchasing keys the store rules leave out (inventorysettings). */
export const RECEIVING_SETTINGS: ModuleSettingsSchema = {
  category: 'purchasing',
  title: 'Receiving',
  description: 'Where purchase orders and goods receipts go when they name no warehouse.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.purchasing,
  sections: [
    {
      title: 'Receiving warehouse',
      fields: [
        {
          key: 'default_warehouse_id',
          label: 'Receive into',
          type: 'warehouse',
          defaultValue: '',
          hint: 'Empty uses the company’s default warehouse (its oldest active one).',
        },
      ],
    },
  ],
};

export const BOOKINGS_SETTINGS: ModuleSettingsSchema = {
  category: 'bookings',
  title: 'Bookings',
  description:
    'What customers are emailed about their visits, what a missed appointment costs, and when a table deposit goes back.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.bookings,
  sections: [
    {
      title: 'Emails to customers',
      fields: [
        {
          key: 'appointment_emails',
          label: 'Email customers about their appointments',
          type: 'boolean',
          defaultValue: false,
          hint: 'When one is booked, moved or cancelled, and a reminder. Counts for bookings made or changed from now on.',
        },
        {
          key: 'reservation_emails',
          label: 'Email guests about their table reservations',
          type: 'boolean',
          defaultValue: false,
          hint: 'The same messages, for reservations.',
        },
        {
          key: 'reminder_hours',
          label: 'Send the reminder before the visit by',
          type: 'integer',
          defaultValue: 24,
          min: 0,
          max: 336,
          unit: 'hours',
          zeroLabel: 'No reminder',
          hint: '0 sends no reminder.',
        },
      ],
    },
    {
      title: 'No-shows',
      fields: [
        {
          key: 'no_show_fee_percent',
          label: 'Charge a customer who does not come',
          type: 'number',
          defaultValue: 0,
          min: 0,
          max: 100,
          unit: '% of the price',
          zeroLabel: 'No fee',
          hint: 'When you mark an appointment as a no-show, its customer is billed this share of the price on an invoice at once. A booking without a customer, or one already paid, waits on the Bookings page for you to decide. 0 charges nothing. Your own version of the rule “Booking cancellation policy” comes first when it speaks of a no-show.',
        },
      ],
    },
    {
      title: 'Text messages to customers',
      fields: [
        {
          key: 'appointment_texts',
          label: 'Text customers about their appointments',
          type: 'boolean',
          defaultValue: false,
          hint: 'The same messages by text, to the phone number on the booking. Needs your own Twilio account: set it up under Settings, Text messages.',
        },
        {
          key: 'reservation_texts',
          label: 'Text guests about their table reservations',
          type: 'boolean',
          defaultValue: false,
          hint: 'The same, for reservations.',
        },
      ],
    },
    {
      title: 'Table deposits',
      fields: [
        {
          key: 'deposit_return_hours',
          label: 'A guest gets the deposit back when they cancel by',
          type: 'integer',
          defaultValue: 24,
          min: 0,
          max: 720,
          unit: 'hours before',
          hint: 'Later than that, or when they do not come, you are advised to keep it. Which tables need a deposit, and how much per guest, is your rule “Reservation seating policy”.',
        },
      ],
    },
  ],
};

export const MEMBERSHIPS_SETTINGS: ModuleSettingsSchema = {
  category: 'memberships',
  title: 'Memberships',
  description: 'How loyalty points and membership tiers work together.',
  backendModules: MODULE_SETTINGS_BACKEND_MODULES.memberships,
  sections: [
    {
      title: 'Moving members up',
      fields: [
        {
          key: 'move_up_by_points',
          label: 'Move a member up when they earn the points for a higher tier',
          type: 'boolean',
          defaultValue: false,
          hint: 'Counts all the points a customer ever earned against each tier. Nobody is moved down, and spending points changes nothing. A membership tier rule of your own decides instead of this.',
        },
      ],
    },
  ],
};
