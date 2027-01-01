import {
  FileCode2Icon,
  LayoutTemplateIcon,
  LibraryIcon,
  PackageIcon,
  ScrollTextIcon,
  SparklesIcon,
} from 'lucide-react';
import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { updateEntity } from '@erp-platform/api/client';

function makeDefault(record: ErpRecord) {
  const id = typeof record.id === 'string' ? record.id.trim() : '';
  if (!id) throw new Error('This template has no id.');
  return updateEntity('Template', id, { is_default: true });
}

/**
 * Template studio (linear-erp `domains/templates-studio`, backend module
 * `templates`): visual Handlebars document designer & live preview, template
 * catalog, partials, the standard layout, and industry packs.
 */
export default defineModule({
  id: 'templates',
  suite: 'automation',
  title: 'Templates',
  description: 'Layouts for printed documents, and letters to staff, customers and suppliers.',
  icon: LayoutTemplateIcon,
  category: 'Workspace',
  order: 30,
  backendModules: ['templates'],
  entities: [
    defineEntitySurface({
      id: 'documents',
      entity: 'Template',
      title: 'Document templates',
      noun: 'Template',
      description:
        'One layout per document type is the default; documents without a template print with the standard layout.',
      resource: 'templates',
      titleField: 'name',
      defaultSort: '-updated_at',
      searchFields: ['name', 'description'],
      statusField: 'is_default',
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      invalidates: ['templates:'],
      loadPresets: () =>
        import('./lib/starterDocumentTemplates').then((m) => m.DOCUMENT_TEMPLATE_PRESETS),
      loadStarterTemplates: () =>
        import('./lib/starterDocumentTemplates').then((m) => m.DOCUMENT_STARTER_TEMPLATES),
      fields: [
        { key: 'name', label: 'Template', type: 'text', required: true, column: true },
        {
          key: 'category',
          label: 'Document',
          type: 'enum',
          required: true,
          column: true,
          defaultValue: 'invoice',
          options: [
            { value: 'invoice', label: 'Invoice' },
            { value: 'quotation', label: 'Quotation' },
            { value: 'sales_order', label: 'Sales order' },
            { value: 'purchase_order', label: 'Purchase order' },
          ],
        },
        {
          key: 'is_default',
          label: 'Default',
          type: 'boolean',
          column: true,
          hint: 'Making this the default clears the default from the type’s other templates.',
        },
        { key: 'is_active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true, readOnly: true },
        { key: 'description', label: 'Description', type: 'text', column: false },
        {
          key: 'content',
          label: 'Markup',
          type: 'longtext',
          required: true,
          column: false,
          detail: false,
          hint: 'Handlebars markup the server renders. Copy the standard layout to start a new one.',
        },
      ],
      actions: [
        {
          id: 'default',
          label: 'Make default',
          from: ['false', ''],
          run: makeDefault,
          done: 'Template is now the default',
        },
      ],
    }),
    defineEntitySurface({
      id: 'partials',
      entity: 'TemplatePartial',
      title: 'Template partials',
      noun: 'Partial',
      description:
        'Shared header, footer, and tax-table Handlebars fragments reused across templates.',
      resource: 'templates',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'description'],
      allowCreate: false,
      allowEdit: false,
      allowDelete: false,
      fields: [
        { key: 'name', label: 'Partial name', type: 'text', column: true },
        { key: 'description', label: 'Description', type: 'text', column: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true },
        { key: 'content', label: 'Handlebars markup', type: 'longtext', column: false },
      ],
    }),
  ],
  pages: [
    {
      path: 'start',
      title: 'Start from a template',
      icon: SparklesIcon,
      load: () => import('./pages/StartFromTemplatePage'),
    },
    {
      path: 'designer',
      title: 'Designer',
      permission: 'templates:view',
      icon: FileCode2Icon,
      load: () => import('./pages/DocumentDesignerPage'),
    },
    {
      path: 'catalog',
      title: 'Catalog',
      permission: 'templates:view',
      icon: LibraryIcon,
      load: () => import('./pages/TemplateCatalogPage'),
    },
    {
      path: 'letters',
      title: 'Letters',
      permission: 'templates:view',
      icon: ScrollTextIcon,
      load: () => import('./pages/LettersPage'),
    },
    {
      path: 'packs',
      title: 'Industry packs',
      permission: 'platform:manage',
      icon: PackageIcon,
      load: () => import('./pages/IndustryPacksPage'),
    },
    {
      path: 'standard',
      title: 'Standard layout',
      permission: 'templates:view',
      icon: FileCode2Icon,
      load: () => import('./pages/StandardLayoutPage'),
    },
  ],
});
