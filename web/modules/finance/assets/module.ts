import { Building2Icon, LayoutDashboardIcon } from 'lucide-react';
import { callForRecord } from '@erp/components/entityActions';
import { ASSET_CATEGORIES } from '@erp/kit/assetCategories';
import { defineEntitySurface } from '@erp/kit/entity';
import { withFieldLink } from '@erp/kit/fieldLinks';
import { erpModulePath } from '@erp/erpPaths';
import { defineModule } from '@linearbits/sdk';
import { callErpFunction } from '@erp-platform/api/client';
import { USEFUL_LIFE_OPTIONS } from './lib/formChoices';
import { SELL_ASSET } from './lib/disposal';
import { DEPRECIATION_METHODS } from './lib/options';

const UNCAPITALISED = ['draft', 'pending'];
const DRAFT_ONLY = ['draft'];

const METHODS = DEPRECIATION_METHODS;
const METHODS_OR_NONE = [...METHODS, { value: 'none', label: 'Not depreciated' }];

/**
 * Fixed assets (linear-erp `/finance/assets` and `domains/assets`). A draft
 * asset is capitalised at cost, depreciated by posting its schedule, and
 * written off; book values are the server's.
 */
export default defineModule({
  id: 'assets',
  suite: 'finance',
  title: 'Fixed assets',
  description:
    'The asset register, asset categories, depreciation schedules, and the depreciation they posted.',
  icon: Building2Icon,
  category: 'Finance',
  order: 40,
  backendModules: ['assets'],
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'fixedasset:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/AssetsHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'register',
      entity: 'FixedAsset',
      title: 'Asset register',
      noun: 'Fixed asset',
      description: 'What the company owns for the long term, at cost and at book value.',
      resource: 'fixedasset',
      titleField: 'name',
      defaultSort: '-purchase_date',
      searchFields: ['asset_code', 'name'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      statusTabs: ['draft', 'active', 'disposed'],
      initialStatus: '',
      loadPresets: () => import('./lib/assetPresets').then((m) => m.FIXED_ASSET_PRESETS),
      actions: [
        {
          id: 'acquire',
          label: 'Capitalize (paid)',
          from: ['draft', 'pending'],
          confirm:
            'Books the asset at its purchase cost, paid from the bank, and puts it in use. Bought on credit? Enter the supplier’s bill instead, and book its line to this asset.',
          run: (record) =>
            callErpFunction('acquireAsset', { id: record.id, payment_method: 'bank' }),
          done: 'Asset capitalized',
        },
        {
          id: 'write-off',
          label: 'Write off',
          from: ['active'],
          danger: true,
          confirm:
            'Takes the asset off the books today with no sale proceeds; its remaining book value is a loss.',
          reason: { label: 'Why is it written off?' },
          run: (record, input) =>
            callErpFunction('disposeAsset', {
              id: record.id,
              proceeds: 0,
              ...(input.reason ? { reason: input.reason } : {}),
            }),
          done: 'Asset written off',
        },
        SELL_ASSET,
      ],
      fields: [
        {
          key: 'asset_code',
          label: 'Code',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'FA-0012',
        },
        {
          key: 'name',
          label: 'Asset',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Delivery van',
        },
        {
          key: 'category',
          label: 'Type',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'equipment',
          options: ASSET_CATEGORIES,
        },
        {
          key: 'purchase_date',
          label: 'Bought',
          type: 'date',
          column: false,
          defaultFrom: 'today',
          editableIn: UNCAPITALISED,
        },
        {
          key: 'purchase_cost',
          label: 'Cost',
          type: 'money',
          column: true,
          editableIn: UNCAPITALISED,
          placeholder: '18000',
        },
        { key: 'current_value', label: 'Book value', type: 'money', column: true, readOnly: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Draft' },
            { value: 'pending', label: 'Pending', tone: 'warn', selectable: false },
            { value: 'active', label: 'In use', tone: 'good', selectable: false },
            { value: 'disposed', label: 'Disposed', tone: 'bad', selectable: false },
          ],
        },
        {
          key: 'cost_center_id',
          label: 'Cost center',
          type: 'ref',
          refEntity: 'CostCenter',
          refFilter: { status: 'active' },
          column: false,
          hint: 'Its depreciation is booked to this branch, department or project.',
        },
        {
          key: 'useful_life_months',
          label: 'Useful life (months)',
          type: 'integer',
          required: true,
          column: false,
          defaultValue: 60,
          suggestions: USEFUL_LIFE_OPTIONS,
        },
        {
          key: 'depreciation_method',
          label: 'Depreciation',
          type: 'enum',
          column: false,
          defaultValue: 'straight_line',
          options: METHODS_OR_NONE,
        },
        withFieldLink(
          {
            key: 'source_invoice_id',
            label: 'Bought on bill',
            type: 'text',
            column: false,
            readOnly: true,
          },
          (record) =>
            typeof record['source_invoice_id'] === 'string' && record['source_invoice_id']
              ? {
                  to: `${erpModulePath('finance', 'bills')}?record=${encodeURIComponent(record['source_invoice_id'])}`,
                  label: 'Open the supplier bill',
                }
              : null,
        ),
        {
          // disposeAsset stores the disposal date (midnight UTC): as a time it
          // would read as the day before west of UTC.
          key: 'disposed_at',
          label: 'Disposed on',
          type: 'date',
          column: false,
          readOnly: true,
        },
        {
          key: 'disposal_proceeds',
          label: 'Disposal proceeds',
          type: 'money',
          column: false,
          readOnly: true,
        },
        {
          key: 'dispose_reason',
          label: 'Disposal reason',
          type: 'text',
          column: false,
          readOnly: true,
        },
      ],
    }),
    defineEntitySurface({
      id: 'categories',
      entity: 'AssetCategory',
      title: 'Asset categories',
      noun: 'Asset category',
      description: 'Groups of assets with their default depreciation method and useful life.',
      resource: 'assetcategories',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'category_code'],
      statusTabs: ['active', 'inactive', 'archived'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      loadStarterTemplates: () =>
        import('./lib/assetPresets').then((m) => m.ASSET_CATEGORY_STARTERS),
      fields: [
        {
          key: 'name',
          label: 'Category',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Vehicles',
        },
        {
          key: 'category_code',
          label: 'Code',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'VEH',
        },
        {
          key: 'depreciation_method',
          label: 'Depreciation',
          type: 'enum',
          column: true,
          defaultValue: 'straight_line',
          options: METHODS_OR_NONE,
        },
        {
          key: 'useful_life_months',
          label: 'Useful life (months)',
          type: 'integer',
          column: true,
          defaultValue: 60,
          suggestions: USEFUL_LIFE_OPTIONS,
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
            { value: 'inactive', label: 'Inactive' },
            { value: 'archived', label: 'Archived' },
          ],
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'Vans, trucks, cars and scooters.',
        },
      ],
    }),
    defineEntitySurface({
      id: 'schedules',
      entity: 'DepreciationSchedule',
      title: 'Depreciation schedules',
      noun: 'Depreciation schedule',
      description:
        'How each asset depreciates. Activating and posting a schedule are asset actions.',
      resource: 'depreciationschedules',
      titleField: 'name',
      defaultSort: '-created_at',
      searchFields: ['name'],
      allowCreate: true,
      allowEdit: true,
      statusTabs: ['draft', 'active', 'posted'],
      initialStatus: '',
      actions: [
        {
          id: 'activate',
          label: 'Activate',
          from: ['draft'],
          run: callForRecord('activateDepreciationSchedule'),
          done: 'Schedule activated',
        },
        {
          id: 'post',
          label: 'Post next period',
          from: ['active'],
          confirm:
            'Posts the next period of depreciation with its journal and lowers the asset’s book value.',
          run: callForRecord('postDepreciationEntry'),
          done: 'Depreciation posted',
        },
      ],
      loadPresets: () => import('./lib/assetPresets').then((m) => m.DEPRECIATION_SCHEDULE_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Schedule',
          type: 'text',
          required: true,
          column: true,
          placeholder: '5 years',
        },
        {
          key: 'asset_id',
          label: 'Asset',
          type: 'ref',
          refEntity: 'FixedAsset',
          required: true,
          column: true,
          editableIn: DRAFT_ONLY,
        },
        {
          key: 'method',
          label: 'Method',
          type: 'enum',
          column: true,
          defaultValue: 'straight_line',
          options: METHODS,
          editableIn: DRAFT_ONLY,
        },
        {
          key: 'useful_life_months',
          label: 'Life (months)',
          type: 'integer',
          required: true,
          column: true,
          defaultValue: 60,
          editableIn: DRAFT_ONLY,
          suggestions: USEFUL_LIFE_OPTIONS,
        },
        {
          key: 'salvage_value',
          label: 'Salvage value',
          type: 'money',
          column: true,
          defaultValue: 0,
          editableIn: DRAFT_ONLY,
          placeholder: '2000',
        },
        {
          key: 'start_date',
          label: 'Starts',
          type: 'date',
          column: true,
          defaultFrom: 'today',
          editableIn: DRAFT_ONLY,
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: [
            { value: 'draft', label: 'Draft' },
            { value: 'active', label: 'Active', tone: 'good', selectable: false },
            { value: 'posted', label: 'Fully posted', tone: 'accent', selectable: false },
          ],
        },
        { key: 'currency', label: 'Currency', type: 'text', column: false, readOnly: true },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'Why this life and method were chosen.',
        },
      ],
    }),
    defineEntitySurface({
      id: 'depreciation',
      entity: 'DepreciationEntry',
      title: 'Depreciation entries',
      noun: 'Depreciation entry',
      description: 'Each month of depreciation a schedule posted, with its journal.',
      resource: 'depreciationentries',
      titleField: 'period_label',
      defaultSort: '-entry_date',
      searchFields: ['period_label', 'description'],
      fields: [
        { key: 'asset_id', label: 'Asset', type: 'ref', refEntity: 'FixedAsset', column: true },
        {
          key: 'schedule_id',
          label: 'Schedule',
          type: 'ref',
          refEntity: 'DepreciationSchedule',
          column: true,
        },
        { key: 'entry_date', label: 'Date', type: 'date', column: true },
        { key: 'period_label', label: 'Period', type: 'text', column: true },
        { key: 'amount', label: 'Amount', type: 'money', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          options: [{ value: 'posted', label: 'Posted', tone: 'good' }],
        },
        { key: 'currency', label: 'Currency', type: 'text', column: false },
        { key: 'description', label: 'Description', type: 'text', column: false },
      ],
    }),
  ],
});
