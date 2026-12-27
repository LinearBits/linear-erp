import { useEffect, useMemo } from 'react';
import type { TemplateDefinition } from '@linearbits/shared/templates';
import { useRankedTemplates, useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import type { ErpEntitySurface, ErpFormPreset } from '@erp/kit/entity';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useSurfacePresets } from '@erp/hooks/useSurfaceTemplates';
import {
  readSavedValues,
  savedValues,
  scrubPrivateValues,
  type RecordValues,
} from '@erp/kit/savedTemplates';
import { recordTemplateSurface } from '@erp/kit/templateLinks';

export interface RecordTemplate extends TemplateDefinition<RecordValues> {
  /** Fields it was saved with that name another company's records. */
  readonly leftOut?: readonly string[] | undefined;
}

function fromPreset(preset: ErpFormPreset): RecordTemplate {
  return {
    id: preset.id,
    title: preset.label,
    description: preset.description,
    category: preset.category,
    payload: preset.values,
  };
}

/**
 * A surface's templates: its presets and the ones the person saved, most useful
 * first. A saved one holds only what the open company can use.
 */
export function useRecordTemplates(surface: ErpEntitySurface) {
  const { items: presets, loading } = useSurfacePresets(surface);
  const companyId = useErpCompany()?.id;
  const builtIn = useMemo(() => presets.map(fromPreset), [presets]);
  const stored = useTemplateLibrary<RecordValues>('erp', recordTemplateSurface(surface), builtIn, {
    partial: true,
  });
  useEffect(() => {
    for (const item of stored.saved) {
      const cleaned = scrubPrivateValues(surface, item.payload);
      if (cleaned) stored.library.save({ ...item, payload: cleaned });
    }
  }, [stored.library, stored.saved, surface]);
  const view = useMemo(() => {
    const saved = stored.saved.map((item) => {
      const { values, leftOut } = readSavedValues(surface, item.payload, companyId);
      return { ...item, payload: values, leftOut: leftOut.map((field) => field.label) };
    });
    return { ...stored, saved, templates: [...saved, ...builtIn] };
  }, [builtIn, companyId, stored, surface]);
  const actions = useTemplateGalleryActions(view);
  const gallery = useMemo(
    () => ({
      ...actions,
      onDuplicate: (template: RecordTemplate) =>
        actions.onDuplicate({
          ...template,
          payload: savedValues(
            surface,
            template.payload,
            companyId,
            stored.saved.find((item) => item.id === template.id)?.payload,
          ),
        }),
    }),
    [actions, companyId, stored.saved, surface],
  );
  const ranked: readonly RecordTemplate[] = useRankedTemplates(view);
  return { view, gallery, ranked, loading };
}
