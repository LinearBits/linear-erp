import { GiftIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { GIFT_CARD_TRANSACTION_TYPES } from './lib/giftCards';

/**
 * Gift cards (backend module `giftcards`; linear-erp `GiftCards` and the
 * loyalty hub's `GiftcardLedgers`). Cards are issued and topped up through
 * the funded `/giftcards` routes, never a plain save; the ledger is the
 * server's record of every value a card took on or gave up.
 */
export default defineModule({
  id: 'giftcards',
  suite: 'commerce',
  title: 'Gift cards',
  description: 'Gift cards sold or given, their balances, top ups, and every redemption.',
  icon: GiftIcon,
  category: 'Customers',
  order: 40,
  pages: [
    {
      path: '',
      title: 'Cards',
      permission: 'gift_cards:view',
      icon: GiftIcon,
      load: () => import('./pages/GiftCardsPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'ledger',
      entity: 'GiftCardTransaction',
      title: 'Gift card ledger',
      noun: 'Transaction',
      description:
        'Every value a card took on or gave up: issued, topped up, redeemed at the till, refunded, voided, or taken to income when it expired, with the balance after.',
      resource: 'gift_cards',
      titleField: 'transaction_type',
      defaultSort: '-created_at',
      searchFields: ['reference_type', 'reference_id', 'description'],
      fields: [
        { key: 'created_at', label: 'When', type: 'datetime', column: true },
        { key: 'gift_card_id', label: 'Card', type: 'ref', refEntity: 'GiftCard', column: true },
        {
          key: 'transaction_type',
          label: 'Type',
          type: 'enum',
          column: true,
          options: GIFT_CARD_TRANSACTION_TYPES,
        },
        { key: 'amount', label: 'Amount', type: 'money', column: true },
        { key: 'balance_after', label: 'Balance after', type: 'money', column: true },
        { key: 'reference_type', label: 'Source', type: 'text', column: true },
        { key: 'sale_id', label: 'Sale', type: 'ref', refEntity: 'Sale', column: false },
        { key: 'reference_id', label: 'Source record', type: 'text', column: false },
        { key: 'description', label: 'Notes', type: 'longtext', column: false },
      ],
    }),
  ],
});
