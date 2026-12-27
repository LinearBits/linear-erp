import { useMemo } from 'react';
import type { TemplateDefinition } from '@linearbits/shared/templates';
import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import type { ErpEntitySurface, ErpFormPreset } from '@erp/kit/entity';
import { useSurfacePresets } from '@erp/hooks/useSurfaceTemplates';
import { recordTemplateSurface, type RecordValues } from '@erp/kit/recordTemplates';

export type RecordTemplate = TemplateDefinition<RecordValues>;

function fromPreset(preset: ErpFormPreset): RecordTemplate {
  return {
    id: preset.id,
    title: preset.label,
    description: preset.description,
    category: preset.category,
    payload: preset.values,
  };
}

/** A surface's templates: its presets and the ones the person saved, most useful first. */
export function useRecordTemplates(surface: ErpEntitySurface) {
  const { items: presets, loading } = useSurfacePresets(surface);
  const builtIn = useMemo(() => presets.map(fromPreset), [presets]);
  const view = useTemplateLibrary<RecordValues>('erp', recordTemplateSurface(surface), builtIn);
  const gallery = useTemplateGalleryActions(view);
  const ranked = useMemo(() => {
    const order = [...view.stars, ...view.recent, ...view.saved.map((item) => item.id)];
    const rank = new Map<string, number>();
    for (const id of order) if (!rank.has(id)) rank.set(id, rank.size);
    return [...view.templates].sort(
      (a, b) => (rank.get(a.id) ?? order.length) - (rank.get(b.id) ?? order.length),
    );
  }, [view]);
  return { view, gallery, ranked, loading };
}
