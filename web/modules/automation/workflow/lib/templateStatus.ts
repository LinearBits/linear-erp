import type { ErpFieldOption } from '@erp/kit/entity';

export const TENANT_TEMPLATE_STATUS_OPTIONS: readonly ErpFieldOption[] = [
  { value: 'published', label: 'Published' },
  { value: 'draft', label: 'Draft' },
  { value: 'archived', label: 'Archived' },
];
