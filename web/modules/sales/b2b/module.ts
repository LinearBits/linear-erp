import { Building2Icon, LayoutDashboardIcon } from 'lucide-react';
import { defineEntitySurface, type ErpEntityAction } from '@erp/kit/entity';
import { ISO_CURRENCY_OPTIONS } from '@erp/kit/formDefaults';
import { callForRecord } from '@erp/components/entityActions';
import { defineModule } from '@linearbits/sdk';
import { CONTRACT_STATUSES } from './lib/statuses';

const CONTRACT_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'activate',
    label: 'Activate',
    from: ['draft'],
    run: callForRecord('activateContract'),
    done: 'Contract activated',
  },
  {
    id: 'terminate',
    label: 'Terminate',
    from: ['active'],
    danger: true,
    reason: { label: 'Reason for termination', required: true },
    run: callForRecord('terminateContract'),
    done: 'Contract terminated',
  },
];

/**
 * B2B (linear-erp `domains/b2b`). A contract's status changes only through
 * the activate / terminate row actions; the form leaves it out.
 */
export default defineModule({
  id: 'b2b',
  suite: 'commerce',
  title: 'B2B',
  description: 'Trade customers on contract terms, priced by their B2B tier.',
  icon: Building2Icon,
  category: 'Sales',
  order: 30,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'b2bcontract:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/B2bHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'contracts',
      entity: 'B2bContract',
      title: 'B2B contracts',
      noun: 'Contract',
      description: 'Agreements with trade customers: their tier, term, and value.',
      resource: 'b2bcontract',
      titleField: 'contract_number',
      defaultSort: '-created_at',
      searchFields: ['contract_number'],
      statusTabs: ['draft', 'active', 'terminated'],
      initialStatus: '',
      actions: CONTRACT_ACTIONS,
      allowCreate: true,
      allowEdit: true,
      fields: [
        { key: 'contract_number', label: 'Contract #', type: 'text', required: true, column: true },
        {
          key: 'customer_id',
          label: 'Customer',
          type: 'ref',
          refEntity: 'Customer',
          required: true,
          column: true,
        },
        {
          key: 'tier_id',
          label: 'B2B tier',
          type: 'ref',
          refEntity: 'B2bTier',
          autoSelect: 'sole',
          column: true,
        },
        { key: 'start_date', label: 'Starts', type: 'date', column: true },
        { key: 'end_date', label: 'Ends', type: 'date', column: true },
        { key: 'contract_value', label: 'Value', type: 'money', column: true, defaultValue: 0 },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: CONTRACT_STATUSES,
        },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          column: false,
          defaultFrom: 'companyCurrency',
          suggestions: ISO_CURRENCY_OPTIONS,
          hint: 'Blank uses the company currency.',
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
        {
          key: 'activated_at',
          label: 'Activated',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
        {
          key: 'terminated_at',
          label: 'Terminated',
          type: 'datetime',
          column: false,
          readOnly: true,
        },
        {
          key: 'termination_reason',
          label: 'Termination reason',
          type: 'text',
          column: false,
          readOnly: true,
        },
      ],
    }),
    defineEntitySurface({
      id: 'tiers',
      entity: 'B2bTier',
      title: 'B2B tiers',
      noun: 'B2B tier',
      description: 'Trade price levels: the discount each tier earns and its minimum order.',
      resource: 'b2btier',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['tier_code', 'name'],
      statusTabs: ['active', 'inactive'],
      allowCreate: true,
      allowEdit: true,
      fields: [
        {
          key: 'tier_code',
          label: 'Code',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'GOLD',
        },
        { key: 'name', label: 'Name', type: 'text', required: true, column: true },
        {
          key: 'discount_percent',
          label: 'Discount',
          type: 'percent',
          column: true,
          defaultValue: 0,
        },
        {
          key: 'min_order_amount',
          label: 'Minimum order',
          type: 'money',
          column: true,
          defaultValue: 0,
        },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          column: true,
          defaultFrom: 'companyCurrency',
          suggestions: ISO_CURRENCY_OPTIONS,
          hint: 'Blank uses the company currency.',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'active',
          options: [
            { value: 'active', label: 'Active', tone: 'good' },
            { value: 'inactive', label: 'Inactive', tone: 'neutral' },
          ],
        },
        { key: 'description', label: 'Description', type: 'longtext', column: false },
      ],
    }),
  ],
});
