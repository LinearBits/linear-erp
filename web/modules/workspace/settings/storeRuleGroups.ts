import type { RuleGroup } from './storeRuleTypes';

/** The till, stock and purchasing rules, with the backend's defaults and bounds. */
export const RULE_GROUPS: readonly RuleGroup[] = [
  {
    category: 'pos',
    title: 'Till',
    description: 'What the till accepts, when a cashier needs a manager, and the returns policy.',
    backendModules: ['pos'],
    sections: [
      {
        title: 'Payments',
        rules: [
          { key: 'accept_cash', label: 'Take cash', type: 'boolean', defaultValue: true },
          { key: 'accept_card', label: 'Take cards', type: 'boolean', defaultValue: true },
          {
            key: 'accept_store_credit',
            label: 'Take store credit',
            type: 'boolean',
            defaultValue: true,
          },
          {
            key: 'accept_account_credit',
            label: 'Sell on account',
            type: 'boolean',
            defaultValue: true,
          },
        ],
      },
      {
        title: 'Closing the till',
        rules: [
          {
            key: 'blind_close',
            label: 'Blind close',
            type: 'boolean',
            defaultValue: false,
            hint: 'The closer counts the drawer without seeing the expected cash.',
          },
          {
            key: 'variance_reason_threshold',
            label: 'Difference that needs a note',
            type: 'number',
            defaultValue: 5,
            min: 0,
            hint: 'A counted difference above this asks the closer why.',
          },
          {
            key: 'variance_approval_threshold',
            label: 'Difference that needs approval',
            type: 'number',
            defaultValue: 20,
            min: 0,
            hint: 'Above this a supervisor approves the close.',
          },
          {
            key: 'cash_out_approval_threshold',
            label: 'Cash drops that need a supervisor',
            type: 'number',
            defaultValue: 0,
            min: 0,
            hint: 'Counted over all of a session’s drops: once they pass this, each further drop needs a supervisor. 0 means no limit.',
          },
          {
            key: 'opening_float_approval_above',
            label: 'Opening float that needs a supervisor',
            type: 'number',
            defaultValue: 0,
            min: 0,
            hint: '0 means never.',
          },
        ],
      },
      {
        title: 'Discounts',
        rules: [
          {
            key: 'max_discount_pct_cashier',
            label: 'Cashier discount cap (%)',
            type: 'number',
            defaultValue: 10,
            min: 0,
            max: 100,
            hint: 'The largest manual discount a cashier gives without approval.',
          },
          {
            key: 'max_discount_pct_supervisor',
            label: 'Supervisor discount cap (%)',
            type: 'number',
            defaultValue: 25,
            min: 0,
            max: 100,
          },
          {
            key: 'max_discount_pct_manager',
            label: 'Manager discount cap (%)',
            type: 'number',
            defaultValue: 50,
            min: 0,
            max: 100,
          },
        ],
      },
      {
        title: 'Voids and price changes',
        rules: [
          {
            key: 'void_pin_above_cashier',
            label: 'Cashier void that needs a manager PIN',
            type: 'number',
            defaultValue: 500,
            min: 0,
          },
          {
            key: 'void_pin_above_supervisor',
            label: 'Supervisor void that needs a manager PIN',
            type: 'number',
            defaultValue: 2000,
            min: 0,
          },
          {
            key: 'price_override_pin_above',
            label: 'Price cut that needs a manager PIN',
            type: 'number',
            defaultValue: 100,
            min: 0,
          },
        ],
      },
      {
        title: 'Returns',
        rules: [
          {
            key: 'return_window_days',
            label: 'Return window (days)',
            type: 'integer',
            defaultValue: 60,
            min: 1,
            max: 3650,
            hint: 'Older sales cannot be returned.',
          },
          {
            key: 'return_fee_free_days',
            label: 'Free returns for (days)',
            type: 'integer',
            defaultValue: 14,
            min: 0,
            max: 3650,
          },
          {
            key: 'return_change_of_mind_fee_pct',
            label: 'Change-of-mind fee (%)',
            type: 'number',
            defaultValue: 15,
            min: 0,
            max: 100,
            hint: 'Charged on change-of-mind returns after the free days.',
          },
        ],
      },
    ],
  },
  {
    category: 'inventory',
    title: 'Stock',
    description: 'How stock moves at the till and in counts, and how in-store barcodes start.',
    backendModules: ['inventory'],
    sections: [
      {
        title: 'Selling',
        rules: [
          {
            key: 'negative_stock',
            label: 'Sell below zero stock',
            type: 'boolean',
            defaultValue: true,
            hint: 'A product can still opt out on its own page.',
          },
          {
            key: 'reservation_minutes',
            label: 'Till cart holds stock for (minutes)',
            type: 'integer',
            defaultValue: 15,
            min: 1,
            max: 1440,
          },
          {
            key: 'low_stock_threshold',
            label: 'Default low-stock level',
            type: 'number',
            defaultValue: 0,
            min: 0,
            max: 1_000_000,
            hint: 'For items without their own level. 0 turns it off.',
          },
        ],
      },
      {
        title: 'Counts and adjustments',
        rules: [
          {
            key: 'blind_counts',
            label: 'Blind stock counts',
            type: 'boolean',
            defaultValue: false,
            hint: 'Counters do not see the expected quantity.',
          },
          {
            key: 'adjustment_approval_qty',
            label: 'Adjustment that needs approval',
            type: 'integer',
            defaultValue: 0,
            unsetValue: 0,
            min: 1,
            max: 1_000_000,
            hint: 'Blank keeps each role’s own limit.',
          },
        ],
      },
      {
        title: 'Barcodes',
        rules: [
          {
            key: 'barcode_prefix',
            label: 'In-store barcode prefix',
            type: 'digits',
            defaultValue: '',
            maxLength: 8,
            hint: 'Up to 8 digits.',
          },
          {
            key: 'weighted_barcode_prefix',
            label: 'Weighed item barcode prefix',
            type: 'digits',
            defaultValue: '2',
            maxLength: 2,
            hint: '1 or 2 digits.',
          },
        ],
      },
    ],
  },
  {
    category: 'purchasing',
    title: 'Purchasing',
    description: 'What a goods receipt leaves behind and how much it may take.',
    backendModules: ['purchasing', 'receiving'],
    sections: [
      {
        title: 'Receiving',
        rules: [
          {
            key: 'auto_bill_on_receipt',
            label: 'Draft a supplier bill on every receipt',
            type: 'boolean',
            defaultValue: true,
          },
          {
            key: 'over_receipt_pct',
            label: 'Over-receipt allowed (%)',
            type: 'number',
            defaultValue: 0,
            min: 0,
            max: 100,
            hint: 'For goods sold by weight. 0 refuses any extra.',
          },
        ],
      },
    ],
  },
];
