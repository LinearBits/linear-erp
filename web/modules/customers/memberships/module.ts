import { BadgeCheckIcon, LayoutDashboardIcon } from 'lucide-react';
import { defineEntitySurface, type ErpFormPreset } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { MEMBER_ACTIONS } from './lib/actions';
import { BENEFIT_ROWS } from './lib/benefitRows';

const TIER_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'silver',
    label: 'Silver',
    description: 'Entry loyalty tier with 5% discount at 500 points.',
    values: {
      name: 'Silver',
      tier_code: 'SILVER',
      points_required: 500,
      discount_percent: 5,
      period_months: 12,
      status: 'active',
      benefits: ['5% member discount', 'Birthday reward'],
    },
  },
  {
    id: 'gold',
    label: 'Gold',
    description: 'Mid-tier membership with 10% discount at 2,000 points.',
    values: {
      name: 'Gold',
      tier_code: 'GOLD',
      points_required: 2000,
      discount_percent: 10,
      period_months: 12,
      status: 'active',
      benefits: ['10% member discount', 'Priority support', 'Early sale access'],
    },
  },
  {
    id: 'platinum',
    label: 'Platinum',
    description: 'Top VIP membership with 15% discount at 5,000 points.',
    values: {
      name: 'Platinum',
      tier_code: 'PLATINUM',
      points_required: 5000,
      discount_percent: 15,
      period_months: 12,
      status: 'active',
      benefits: ['15% VIP discount', 'Complimentary delivery', 'Dedicated account concierge'],
    },
  },
];

/**
 * Memberships (backend module `memberships`; linear-erp `Members` and
 * `MembershipTiers`). A member is created active; `activateMembership` and
 * `suspendMembership` move it, so its status is never a plain save. Selling and
 * renewing raise an invoice and set the end date (`MembershipSaleSheet`).
 */
export default defineModule({
  id: 'memberships',
  suite: 'crm-ops',
  title: 'Memberships',
  description: 'Customers enrolled in a membership tier, and the tiers with their discounts.',
  icon: BadgeCheckIcon,
  category: 'Customers',
  order: 35,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'members:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/MembershipsHubPage'),
    },
  ],
  recordExtensions: [
    {
      id: 'sell',
      slot: 'action',
      entity: 'Customer',
      title: 'Sell a membership',
      icon: BadgeCheckIcon,
      permission: 'members:create',
      load: () => import('./components/CustomerMembershipSale'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'members',
      entity: 'Member',
      title: 'Members',
      noun: 'Member',
      description:
        'Each customer’s membership: the tier, when it began, and when it ends. Activate or suspend from a member’s row.',
      resource: 'members',
      titleField: 'member_number',
      defaultSort: '-created_at',
      searchFields: ['member_number', 'name', 'email', 'phone'],
      statusTabs: ['active', 'suspended', 'pending', 'inactive'],
      initialStatus: '',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      actions: MEMBER_ACTIONS,
      fields: [
        {
          key: 'member_number',
          label: 'Member #',
          type: 'text',
          column: true,
          placeholder: 'M-1001',
        },
        {
          key: 'customer_id',
          label: 'Customer',
          type: 'ref',
          refEntity: 'Customer',
          required: true,
          column: true,
        },
        {
          key: 'membership_tier_id',
          label: 'Tier',
          type: 'ref',
          refEntity: 'MembershipTier',
          autoSelect: 'sole',
          column: true,
        },
        { key: 'joined_at', label: 'Joined', type: 'date', column: true },
        {
          key: 'expires_at',
          label: 'Expires',
          type: 'date',
          column: true,
          hint: 'On or after the join date; blank never expires. Renewing sets it, so change it by hand only to correct it.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'active', label: 'Active', tone: 'good' },
            { value: 'pending', label: 'Pending', tone: 'warn' },
            { value: 'inactive', label: 'Inactive', tone: 'neutral' },
            { value: 'suspended', label: 'Suspended', tone: 'bad' },
          ],
        },
        {
          key: 'suspension_reason',
          label: 'Suspended because',
          type: 'text',
          column: false,
          readOnly: true,
        },
        { key: 'name', label: 'Name on the card', type: 'text', column: false },
        { key: 'email', label: 'Email', type: 'email', column: false },
        { key: 'phone', label: 'Phone', type: 'phone', column: false },
        { key: 'description', label: 'Notes', type: 'longtext', column: false },
      ],
    }),
    defineEntitySurface({
      id: 'tiers',
      entity: 'MembershipTier',
      title: 'Membership tiers',
      noun: 'Tier',
      description:
        'The levels a member can hold: the points that reach each and the discount it gives.',
      resource: 'membership_tiers',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'tier_code'],
      statusTabs: ['active', 'inactive'],
      initialStatus: '',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      presets: TIER_PRESETS,
      fields: [
        {
          key: 'name',
          label: 'Tier',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Gold',
        },
        { key: 'tier_code', label: 'Code', type: 'text', column: true, placeholder: 'GOLD' },
        {
          key: 'points_required',
          label: 'Points to reach',
          type: 'number',
          column: true,
          defaultValue: 0,
          hint: 'Points a customer earned in all. They move a member up when that is on in Settings, Memberships.',
        },
        {
          key: 'discount_percent',
          label: 'Discount',
          type: 'percent',
          column: true,
          defaultValue: 0,
          hint: '0 to 100.',
        },
        {
          key: 'price',
          label: 'Price',
          type: 'money',
          column: true,
          hint: 'What one period costs, before tax. Empty or 0 is free.',
        },
        {
          key: 'period_months',
          label: 'Months it pays for',
          type: 'number',
          column: false,
          hint: '1 to 120. Without it this tier is not sold or renewed, only given by hand.',
        },
        {
          key: 'product_id',
          label: 'Sold as',
          type: 'ref',
          refEntity: 'Product',
          column: false,
          hint: 'Optional: a service product, so the invoice uses its tax and income account.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          defaultValue: 'active',
          options: [
            { value: 'active', label: 'Active', tone: 'good' },
            { value: 'inactive', label: 'Inactive', tone: 'neutral' },
          ],
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
        {
          key: 'benefits',
          label: 'Benefits',
          type: 'json',
          rows: BENEFIT_ROWS,
          column: false,
          hint: 'What members of this tier get, one per row.',
        },
      ],
    }),
  ],
});
