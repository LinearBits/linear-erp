import { Suspense, useState } from 'react';
import { LayoutTemplateIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { RecordTemplateSave } from './lazyTemplates';
import { useCreatableEntitySurface } from './registryContext';

/** "Save as template" on a record's own page, for someone who may add records like it. */
export function RecordTemplateButton({
  entity,
  record,
}: {
  readonly entity: string;
  readonly record: ErpRecord;
}) {
  const surface = useCreatableEntitySurface(entity)?.surface;
  const [open, setOpen] = useState(false);
  if (!surface) return null;
  return (
    <>
      <Btn
        variant="ghost"
        icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
        aria-label="Save as template"
        title="Save as template"
        onClick={() => setOpen(true)}
      />
      {open && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading template saver…
            </span>
          }
        >
          <RecordTemplateSave surface={surface} record={record} onClose={() => setOpen(false)} />
        </Suspense>
      )}
    </>
  );
}
