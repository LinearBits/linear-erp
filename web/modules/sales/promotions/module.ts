import { BadgePercentIcon, LayoutDashboardIcon, SlidersHorizontalIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { LIFECYCLE } from './lib/actions';
import { SPEND_TIER_ROWS } from './lib/tierRows';
import { PROMOTION_STATUSES, PROMOTION_TYPES } from './lib/statuses';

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
      loadPresets: () => import('./lib/promotionPresets').then((m) => m.PROMOTION_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Name',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Summer sale',
        },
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
          placeholder: '10',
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
          placeholder: '2',
        },
        {
          key: 'get_quantity',
          label: 'Get quantity',
          type: 'integer',
          column: false,
          hint: 'Buy X, get Y only.',
          placeholder: '1',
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
        {
          key: 'min_order_amount',
          label: 'Minimum order',
          type: 'money',
          column: false,
          placeholder: '100',
        },
        {
          key: 'max_discount_amount',
          label: 'Discount cap',
          type: 'money',
          column: false,
          hint: '0 means no cap.',
          placeholder: '50',
        },
        {
          key: 'requires_coupon_code',
          label: 'Needs a coupon code',
          type: 'boolean',
          column: false,
        },
        {
          key: 'coupon_code',
          label: 'Coupon code',
          type: 'text',
          column: false,
          placeholder: 'SUMMER10',
        },
        {
          key: 'max_uses',
          label: 'Total uses allowed',
          type: 'integer',
          column: false,
          placeholder: '500',
        },
        {
          key: 'max_uses_per_customer',
          label: 'Uses per customer',
          type: 'integer',
          column: false,
          placeholder: '1',
        },
        {
          key: 'stackable',
          label: 'Combines with other promotions',
          type: 'boolean',
          column: false,
        },
        {
          key: 'priority',
          label: 'Priority',
          type: 'integer',
          column: false,
          defaultValue: 0,
          placeholder: '10',
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'Runs in all shops. Not valid together with staff prices.',
        },
      ],
    }),
  ],
});
