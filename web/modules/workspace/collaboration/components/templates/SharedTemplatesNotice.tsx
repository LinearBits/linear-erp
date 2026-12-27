import { LoadFailed } from '@erp/components/CommerceBlocks';
import type { TaskTemplates } from './useWorkTemplates';

/** The ready templates work without the company's own; say so only when those could not load. */
export function SharedTemplatesNotice({ templates }: { readonly templates: TaskTemplates }) {
  const { rows } = templates;
  if (!rows.error) return null;
  return (
    <LoadFailed
      quiet
      what="the templates your company shares"
      error={rows.error}
      onRetry={rows.reload}
    />
  );
}
