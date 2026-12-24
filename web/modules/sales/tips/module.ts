import { CoinsIcon, SendIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';

/**
 * Tips (linear-erp `domains/tips`). Entries are booked by a sale's checkout,
 * voided with the sale, and paid by `payoutTips` — the table is read-only.
 */
export default defineModule({
  id: 'tips',
  suite: 'people',
  title: 'Tips',
  description: 'Tips taken at checkout, owed to each cashier until paid out.',
  icon: CoinsIcon,
  category: 'Sales',
  order: 40,
  pages: [
    {
      path: '',
      title: 'Pay out tips',
      permission: 'tip_entries:view',
      icon: SendIcon,
      load: () => import('./pages/TipPayoutPage'),
    },
    {
      path: 'payout',
      title: 'Pay out tips',
      permission: 'tip_entries:view',
      nav: false,
      icon: SendIcon,
      load: () => import('./pages/TipPayoutPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'entries',
      entity: 'TipEntry',
      title: 'Tip entries',
      noun: 'Tip entry',
      description: 'Every tip a sale booked, with its payout status.',
      resource: 'tip_entries',
      defaultSort: '-created_at',
      titleField: 'employee_id',
      statusTabs: ['unpaid', 'paid', 'voided'],
      fields: [
        { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee', column: true },
        { key: 'amount', label: 'Amount', type: 'money', column: true },
        { key: 'currency', label: 'Currency', type: 'text', column: true },
        { key: 'tip_date', label: 'Tip date', type: 'date', column: true },
        {
          key: 'payment_method',
          label: 'Taken in',
          type: 'enum',
          column: true,
          options: [
            { value: 'cash', label: 'Cash' },
            { value: 'card', label: 'Card' },
          ],
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          options: [
            { value: 'unpaid', label: 'Unpaid', tone: 'warn' },
            { value: 'paid', label: 'Paid', tone: 'good' },
            { value: 'voided', label: 'Voided', tone: 'bad' },
          ],
        },
        { key: 'paid_at', label: 'Paid at', type: 'datetime', column: true },
        {
          key: 'payout_method',
          label: 'Paid from',
          type: 'enum',
          column: true,
          options: [
            { value: 'cash', label: 'Cash' },
            { value: 'bank', label: 'Bank' },
          ],
        },
        { key: 'cashier_session_id', label: 'Sale session', type: 'text', column: false },
      ],
    }),
  ],
});
