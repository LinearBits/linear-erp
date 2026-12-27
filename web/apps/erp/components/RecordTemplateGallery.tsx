import { useMemo } from 'react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { recordFacts, type RecordValues } from '@erp/kit/recordTemplates';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { RecordTemplateFacts } from './RecordTemplateFacts';
import type { RecordTemplate, useRecordTemplates } from './useRecordTemplates';

const NO_ROWS: readonly RecordValues[] = [];

/** Every template of one kind of record, each card showing what it fills in. */
export function RecordTemplateGallery({
  surface,
  gallery,
  activeId,
  onPick,
  onEdit,
  gridClassName,
}: {
  readonly surface: ErpEntitySurface;
  readonly gallery: ReturnType<typeof useRecordTemplates>['gallery'];
  readonly activeId?: string | null | undefined;
  readonly onPick: (template: RecordTemplate) => void;
  readonly onEdit: (template: RecordTemplate) => void;
  readonly gridClassName?: string | undefined;
}) {
  const fallbackCurrency = useErpCompany()?.currency;
  const { templates } = gallery;
  const payloads = useMemo(() => templates.map((item) => item.payload), [templates]);
  const refLabels = useRefLabels(surface.fields, payloads.length ? payloads : NO_ROWS);
  const facts = useMemo(
    () =>
      new Map(
        templates.map((item) => [
          item.id,
          recordFacts(surface, item.payload, { refLabels, fallbackCurrency }),
        ]),
      ),
    [fallbackCurrency, refLabels, surface, templates],
  );
  const categories = useMemo(
    () =>
      [...new Set(templates.flatMap((item) => item.category ?? []))].map((label) => ({
        id: label,
        label,
      })),
    [templates],
  );
  return (
    <TemplateGallery
      {...gallery}
      activeId={activeId}
      categories={categories}
      onPick={onPick}
      onEdit={onEdit}
      gridClassName={gridClassName}
      renderPreview={(template) => <RecordTemplateFacts facts={facts.get(template.id) ?? []} />}
    />
  );
}
