import { Code2Icon } from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';

/**
 * Edge functions (`backend/erp/internal/modules/edge_functions`): custom
 * serverless handlers managed via `ServerlessFunction` and invoked through
 * `edgeFunctionsInvoke`.
 */
export default defineModule({
  id: 'edge-functions',
  suite: 'automation',
  title: 'Edge functions',
  description: 'Custom serverless handlers and live test invocation inside the ERP runtime.',
  icon: Code2Icon,
  category: 'Automation',
  order: 20,
  backendModules: ['edge_functions'],
  pages: [
    {
      path: '',
      title: 'Functions studio',
      permission: 'serverlessfunction:view',
      icon: Code2Icon,
      load: () => import('./pages/EdgeFunctionsPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'functions',
      entity: 'ServerlessFunction',
      title: 'Serverless functions',
      noun: 'Function',
      description: 'Registered edge functions in this workspace.',
      resource: 'serverlessfunction',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name'],
      allowCreate: true,
      allowEdit: true,
      allowDelete: true,
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true, column: true },
        { key: 'description', label: 'Description', type: 'text', column: true },
        { key: 'active', label: 'Active', type: 'boolean', column: true, defaultValue: true },
        {
          key: 'script_body',
          label: 'Script body',
          type: 'longtext',
          required: true,
          column: false,
          placeholder: 'function handle(input) {\n  return { ok: true, input };\n}',
        },
        { key: 'created_at', label: 'Created', type: 'datetime', column: true, readOnly: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true, readOnly: true },
      ],
    }),
  ],
});
