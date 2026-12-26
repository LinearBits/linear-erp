import { BadgePercentIcon, LayoutDashboardIcon, SlidersHorizontalIcon } from 'lucide-react';
import { defineEntitySurface, type ErpFormPreset } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { LIFECYCLE } from './lib/actions';
import { SPEND_TIER_ROWS } from './lib/tierRows';
import { PROMOTION_STATUSES, PROMOTION_TYPES } from './lib/statuses';

const PROMOTION_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'storewide-10',
    label: '10% Off Storewide',
    description: 'Automatic 10% basket discount across all products.',
    values: {
      name: '10% Off Storewide',
      promotion_type: 'percentage',
      discount_value: 10,
      applies_to: 'all',
      requires_coupon_code: false,
      priority: 0,
    },
  },
  {
    id: 'bogo-2-1',
    label: 'Buy 2 Get 1 Free',
    description: 'Buy 2 items and receive 1 item at 100% off.',
    values: {
      name: 'Buy 2 Get 1 Free',
      promotion_type: 'buy_x_get_y',
      buy_quantity: 2,
      get_quantity: 1,
      discount_value: 100,
      applies_to: 'all',
      requires_coupon_code: false,
      priority: 0,
    },
  },
  {
    id: 'vip-coupon-15',
    label: 'VIP Coupon 15% Off',
    description: '15% discount unlocked at checkout with code VIP15.',
    values: {
      name: 'VIP 15% Off',
      promotion_type: 'percentage',
      discount_value: 15,
      applies_to: 'all',
      requires_coupon_code: true,
      coupon_code: 'VIP15',
      priority: 10,
    },
  },
];

/**
 * Promotions (linear-erp `domains/promotions`). Status and uses are
 * server-owned: a promotion moves only through launch / pause / resume /
 * expire / cancel row actions.
 */
export default defineModule({
  id: 'promotions',
  suite: 'commerce',
  title: 'Promotions',
  description:
    'Automatic discounts at checkout: percentage, amount off, buy X get Y, and spend tiers.',
  icon: BadgePercentIcon,
  category: 'Sales',
  order: 20,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'promotions:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/PromotionsHubPage'),
    },
    {
      path: 'rules',
      title: 'Rules and targeting',
      permission: 'promotions:view',
      icon: SlidersHorizontalIcon,
      nav: false,
      load: () => import('./pages/PromotionRulesPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'all',
      entity: 'Promotion',
      title: 'Promotions',
      noun: 'Promotion',
      recordPage: 'rules',
      description: 'Every promotion, its rule, its window, and how often it has been used.',
      resource: 'promotions',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name', 'coupon_code'],
      statusTabs: ['draft', 'active', 'paused', 'expired'],
      initialStatus: '',
      actions: LIFECYCLE,
      allowCreate: true,
      allowEdit: true,
      presets: PROMOTION_PRESETS,
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true, column: true },
        {
          key: 'promotion_type',
          label: 'Type',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'percentage',
          options: PROMOTION_TYPES,
        },
        {
          key: 'discount_value',
          label: 'Discount',
          type: 'number',
          column: true,
          hint: 'Percent for percentage off, an amount for amount off.',
        },
        { key: 'starts_at', label: 'Starts', type: 'date', column: true },
        { key: 'ends_at', label: 'Ends', type: 'date', column: true },
        { key: 'current_uses', label: 'Uses', type: 'integer', column: true, readOnly: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: PROMOTION_STATUSES,
        },
        {
          key: 'buy_quantity',
          label: 'Buy quantity',
          type: 'integer',
          column: false,
          hint: 'Buy X, get Y only.',
        },
        {
          key: 'get_quantity',
          label: 'Get quantity',
          type: 'integer',
          column: false,
          hint: 'Buy X, get Y only.',
        },
        {
          key: 'tiers',
          label: 'Spend tiers',
          type: 'json',
          rows: SPEND_TIER_ROWS,
          column: false,
          hint: 'Tiered discount only. A basket gets the highest tier it reaches.',
        },
        {
          key: 'applies_to',
          label: 'Applies to',
          type: 'enum',
          column: false,
          defaultValue: 'all',
          hint: 'Choose the products or categories under the promotion’s rules.',
          options: [
            { value: 'all', label: 'All products' },
            { value: 'products', label: 'Selected products', selectable: false },
            { value: 'categories', label: 'Selected categories', selectable: false },
          ],
        },
        { key: 'min_order_amount', label: 'Minimum order', type: 'money', column: false },
        {
          key: 'max_discount_amount',
          label: 'Discount cap',
          type: 'money',
          column: false,
          hint: '0 means no cap.',
        },
        {
          key: 'requires_coupon_code',
          label: 'Needs a coupon code',
          type: 'boolean',
          column: false,
        },
        { key: 'coupon_code', label: 'Coupon code', type: 'text', column: false },
        { key: 'max_uses', label: 'Total uses allowed', type: 'integer', column: false },
        {
          key: 'max_uses_per_customer',
          label: 'Uses per customer',
          type: 'integer',
          column: false,
        },
        {
          key: 'stackable',
          label: 'Combines with other promotions',
          type: 'boolean',
          column: false,
        },
        { key: 'priority', label: 'Priority', type: 'integer', column: false, defaultValue: 0 },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
      ],
    }),
  ],
});
