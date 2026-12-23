import {
  Building2Icon,
  GiftIcon,
  LandmarkIcon,
  PackageIcon,
  ReceiptIcon,
  ShoppingBagIcon,
  ShoppingCartIcon,
  WalletIcon,
} from 'lucide-react';
import type { PublicModuleDefinition } from './moduleTypes';

export const COMMERCE_PUBLIC_MODULES: PublicModuleDefinition[] = [
  {
    id: 'pos',
    slug: 'pos',
    pageName: 'PublicPos',
    label: 'Point of Sale',
    icon: ShoppingCartIcon,
    category: 'sell',
    tagline: 'Take payments and balance the till',
    description:
      'Check out customers even when the connection drops. At the end of the shift, compare cash counts, tips, and sales with the register totals.',
    screen: 'pos',
    relatedModuleIds: ['sales', 'loyalty', 'b2b'],
    highlights: ['Offline checkout', 'Drawer reconciliation', 'Returns and refunds'],
    featured: true,
    sections: [
      {
        title: 'Checkout and payments',
        description:
          'Split a sale across payment methods, accept partial payments, or redeem a gift card.',
        bullets: ['Split & partial payments', 'Tip capture at close', 'Gift card redemption'],
      },
      {
        title: 'Cash drawer and shift reports',
        description:
          'Count cash at the start and end of each shift and review differences by cashier.',
        bullets: ['Opening and closing counts', 'Variance flagging', 'Per-cashier shift reports'],
      },
    ],
  },
  {
    id: 'sales',
    slug: 'sales',
    pageName: 'PublicSales',
    label: 'Sales',
    icon: ReceiptIcon,
    category: 'sell',
    tagline: 'Turn quotes into orders and invoices',
    description:
      "Use the customer's price list to prepare a quote, then carry the agreed prices through to the invoice. Customers open their own papers from a link, without an account.",
    screen: 'sales',
    relatedModuleIds: ['pos', 'loyalty', 'b2b'],
    highlights: ['Quotes to orders', 'Tiered price lists', 'Links for customers'],
    sections: [
      {
        title: 'Quotes and orders',
        description: 'Let the customer accept a quote online, then make its order and invoice.',
        bullets: ['Quotes accepted online', 'One-click orders', 'Order-to-invoice tracking'],
      },
      {
        title: 'Customer pricing',
        description: 'Apply agreed prices, volume discounts, and approved pricing rules.',
        bullets: ['Customer price lists', 'Volume & tier pricing', 'Approved discount rules'],
      },
    ],
  },
  {
    id: 'b2b',
    slug: 'b2b',
    pageName: 'PublicB2B',
    label: 'B2B & Subscriptions',
    icon: Building2Icon,
    category: 'sell',
    tagline: 'Wholesale contracts and recurring billing',
    description:
      'Set prices and minimum orders for wholesale customers. For subscriptions, schedule monthly, quarterly, or annual invoices.',
    screen: 'b2b',
    relatedModuleIds: ['pos', 'sales', 'loyalty'],
    highlights: ['B2B contracts', 'Tier pricing', 'Subscription billing (beta)'],
    sections: [
      {
        title: 'B2B contracts',
        description: 'Set the terms for each wholesale account.',
        bullets: [
          'Contracts per customer',
          'Volume discounts on sales orders',
          'Minimum order amounts',
        ],
      },
      {
        title: 'Subscriptions (beta)',
        description: 'Set a billing schedule and track renewals and overdue payments.',
        bullets: [
          'Renewal invoices on schedule',
          'Grace period and overdue tracking',
          'Pause, resume, and cancel',
        ],
      },
    ],
  },
  {
    id: 'loyalty',
    slug: 'loyalty',
    pageName: 'PublicLoyalty',
    label: 'Loyalty & Gift Cards',
    icon: GiftIcon,
    category: 'sell',
    tagline: 'Reward repeat purchases',
    description:
      'Track points and membership tiers for each customer. Issue gift cards and check the remaining balance at checkout.',
    screen: 'loyalty',
    relatedModuleIds: ['pos', 'sales', 'b2b'],
    highlights: ['Points balances', 'Membership tiers', 'Gift card balances'],
    sections: [
      {
        title: 'Loyalty program',
        description: 'Set rules for earning points and let customers redeem them at checkout.',
        bullets: ['Point accrual rules', 'Tiered membership', 'Redemption at checkout'],
      },
      {
        title: 'Gift cards',
        description: 'Track each card from issue through redemption.',
        bullets: ['Card issuance', 'Cross-channel redemption', 'Balance & ledger audit'],
      },
    ],
  },
  {
    id: 'inventory',
    slug: 'inventory',
    pageName: 'PublicInventory',
    label: 'Inventory',
    icon: PackageIcon,
    category: 'operate',
    tagline: 'Track stock across warehouses',
    description:
      'See how much stock each location holds. Record transfers, count inventory, and trace items by barcode, serial number, or batch.',
    screen: 'products',
    relatedModuleIds: ['purchasing', 'sales', 'analytics'],
    highlights: ['Serial and batch tracking', 'Landed cost valuation', 'Transfers & adjustments'],
    featured: true,
    sections: [
      {
        title: 'Stock counts and transfers',
        description:
          'Compare physical counts with recorded quantities and review stock adjustments.',
        bullets: [
          'Cycle and full stock counts',
          'Adjustments with audit trail',
          'Inter-location stock transfers',
        ],
      },
      {
        title: 'Item tracking and valuation',
        description:
          'Trace items from receipt to sale and include freight and other costs in their value.',
        bullets: [
          'Barcode, serial & batch IDs',
          'Unit-of-measure conversions',
          'Landed cost per unit',
        ],
      },
    ],
  },
  {
    id: 'purchasing',
    slug: 'purchasing',
    pageName: 'PublicPurchasing',
    label: 'Purchasing',
    icon: ShoppingBagIcon,
    category: 'operate',
    tagline: 'Compare quotes and track deliveries',
    description:
      'Request supplier quotes, approve purchase orders, and check deliveries against the quantities ordered.',
    screen: 'purchasing',
    relatedModuleIds: ['inventory', 'finance', 'analytics'],
    highlights: ['Supplier quotes', 'Goods receipts', 'Vendor contracts'],
    sections: [
      {
        title: 'Supplier quotes',
        description: 'Compare prices and contract terms before placing an order.',
        bullets: [
          'Requests for quotes from multiple suppliers',
          'Side-by-side quote comparison',
          'Supplier contract terms',
        ],
      },
      {
        title: 'Goods receipts',
        description: 'Record full or partial deliveries against the original purchase order.',
        bullets: ['Goods receipt matching', 'Partial-receipt handling', 'Supplier records'],
      },
    ],
  },
  {
    id: 'finance',
    slug: 'finance',
    pageName: 'PublicFinance',
    label: 'Finance',
    icon: WalletIcon,
    category: 'finance',
    tagline: 'Reconcile accounts and close the books',
    description:
      'Post journal entries, match bank transactions, and review the trial balance. Generate income statements, balance sheets, and cash flow statements from the ledger.',
    screen: 'finance',
    relatedModuleIds: ['tax', 'assets', 'analytics'],
    highlights: ['General ledger', 'Bank reconciliation', 'Financial statements'],
    featured: true,
    sections: [
      {
        title: 'General ledger and period close',
        description: 'Check the trial balance and lock the period when the accounts are ready.',
        bullets: [
          'Chart of accounts & journals',
          'Fiscal period locking',
          'Trial balance on demand',
        ],
      },
      {
        title: 'Receivables and payables',
        description: 'See which customer and supplier invoices are overdue and by how long.',
        bullets: ['Aging reports', 'Payment allocation', 'Bank reconciliation'],
      },
    ],
  },
  {
    id: 'tax',
    slug: 'tax',
    pageName: 'PublicTax',
    label: 'Tax',
    icon: LandmarkIcon,
    category: 'finance',
    tagline: 'Set tax rates by location',
    description:
      'Configure rates for sales, purchases, and invoices. Compare the tax collected with the amount payable for each reporting period.',
    screen: 'tax',
    relatedModuleIds: ['finance', 'assets', 'analytics'],
    highlights: ['Tax rates & zones', 'Automatic application', 'Period reports'],
    sections: [
      {
        title: 'Tax rates and zones',
        description: 'Set rules by location and transaction type.',
        bullets: ['Zone-based rate rules', 'Multiple tax rates', 'Inclusive & exclusive pricing'],
      },
      {
        title: 'Tax reporting',
        description: 'Review period totals and export tax records for filing.',
        bullets: ['Tax collected and tax payable', 'Period tax summaries', 'Tax data exports'],
      },
    ],
  },
  {
    id: 'assets',
    slug: 'assets',
    pageName: 'PublicAssets',
    label: 'Fixed Assets',
    icon: Building2Icon,
    category: 'finance',
    tagline: 'Track purchases, depreciation, and disposals',
    description:
      'Register assets, schedule depreciation, and review each asset’s book value and transaction history.',
    screen: 'assets',
    relatedModuleIds: ['finance', 'tax', 'analytics'],
    highlights: ['Fixed asset register', 'Depreciation schedules', 'Asset disposal'],
    sections: [
      {
        title: 'Asset accounting',
        description: 'Post scheduled depreciation to the ledger.',
        bullets: [
          'Fixed asset register',
          'Depreciation schedules',
          'Automatic depreciation entries',
        ],
      },
      {
        title: 'Asset disposal',
        description: 'Record a disposal and post the resulting gain or loss.',
        bullets: ['Asset acquisition', 'Asset categories', 'Disposal with gain/loss posting'],
      },
    ],
  },
];
