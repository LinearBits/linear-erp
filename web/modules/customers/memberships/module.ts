import { BadgeCheck, LayoutDashboard } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { MEMBER_ACTIONS } from './actions';
import { BENEFIT_ROWS } from './lib/benefitRows';

/**
 * Memberships (backend module `memberships`; linear-erp `Members` and
 * `MembershipTiers`). A member is created active; `activateMembership` and
 * `suspendMembership` move it, so its status is never a plain save.
 */
export default defineModule({
  id: 'memberships',
  suite: 'crm-ops',
  title: 'Memberships',
  description: 'Customers enrolled in a membership tier, and the tiers with their discounts.',
  icon: BadgeCheck,
  category: 'Customers',
  order: 35,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'members:view',
      icon: LayoutDashboard,
      load: () => import('./pages/MembershipsHubPage'),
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
          column: true,
        },
        { key: 'joined_at', label: 'Joined', type: 'date', column: true },
        {
          key: 'expires_at',
          label: 'Expires',
          type: 'date',
          column: true,
          hint: 'On or after the join date; blank never expires.',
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
