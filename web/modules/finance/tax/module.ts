import { LayoutDashboardIcon, PercentIcon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { COUNTRY_CODE_OPTIONS } from '@erp/kit/formDefaults';
import { defineModule } from '@linearbits/sdk';
import { TAX_CATEGORY_OPTIONS } from './lib/formChoices';

/**
 * Tax (linear-erp `domains/tax`). Prices are tax-exclusive: the rates of the
 * company's default zone are levied on each line's net, a compound rate also
 * on the tax of the rates before it.
 */
export default defineModule({
  id: 'tax',
  suite: 'finance',
  title: 'Tax',
  description: 'Tax rates and the zones they apply in.',
  icon: PercentIcon,
  category: 'Finance',
  order: 50,
  backendModules: ['tax'],
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'taxrule:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/TaxHubPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'rates',
      entity: 'TaxRule',
      title: 'Tax rates',
      noun: 'Tax rate',
      description: 'The rates levied on sales, in the order of their priority.',
      resource: 'taxrule',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'product_category'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      loadPresets: () => import('./lib/taxPresets').then((m) => m.TAX_RATE_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Rate',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'VAT 14%',
        },
        {
          key: 'rate',
          label: 'Rate (%)',
          type: 'percent',
          required: true,
          column: true,
          defaultValue: 0,
          placeholder: '14',
        },
        {
          key: 'tax_zone_id',
          label: 'Zone',
          type: 'ref',
          refEntity: 'TaxZone',
          autoSelect: 'default',
          required: true,
          column: true,
        },
        {
          key: 'priority',
          label: 'Priority',
          type: 'integer',
          column: true,
          defaultValue: 0,
          placeholder: '1',
        },
        {
          key: 'is_compound',
          label: 'Compound',
          type: 'boolean',
          column: true,
          defaultValue: false,
        },
        { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
        {
          key: 'product_category',
          label: 'Tax category',
          type: 'text',
          column: false,
          hint: 'Optional: only products of this tax category are taxed at this rate.',
          placeholder: 'food',
          suggestions: TAX_CATEGORY_OPTIONS,
        },
      ],
    }),
    defineEntitySurface({
      id: 'zones',
      entity: 'TaxZone',
      title: 'Tax zones',
      noun: 'Tax zone',
      description:
        'Where each set of rates applies. The default zone taxes the company’s own sales.',
      resource: 'taxzones',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'country_code', 'city'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      loadStarterTemplates: () => import('./lib/taxPresets').then((m) => m.TAX_ZONE_STARTERS),
      loadPresets: () => import('./lib/taxPresets').then((m) => m.TAX_ZONE_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Zone',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'Domestic',
        },
        {
          key: 'country_code',
          label: 'Country',
          type: 'text',
          column: true,
          suggestions: COUNTRY_CODE_OPTIONS,
          placeholder: 'EG',
        },
        { key: 'state_code', label: 'State', type: 'text', column: true, placeholder: 'CA' },
        { key: 'city', label: 'City', type: 'text', column: true, placeholder: 'Springfield' },
        {
          key: 'is_default',
          label: 'Default zone',
          type: 'boolean',
          column: true,
          defaultValue: false,
        },
        {
          key: 'postal_code',
          label: 'Postal code',
          type: 'text',
          column: false,
          placeholder: '10001',
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          placeholder: 'Which sales belong to this zone.',
        },
      ],
    }),
  ],
});
