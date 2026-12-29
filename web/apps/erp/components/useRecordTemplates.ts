import { useCallback, useEffect, useMemo, useState } from 'react';
import type { SavedTemplate, TemplateDefinition } from '@linearbits/shared/templates';
import { useRankedTemplates, useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import type { ErpEntitySurface, ErpFormPreset } from '@erp/kit/entity';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useSurfacePresets } from '@erp/hooks/useSurfaceTemplates';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  readSavedValues,
  savedValues,
  scrubPrivateValues,
  type RecordValues,
} from '@erp/kit/savedTemplates';
import { recordTemplateSurface } from '@erp/kit/templateLinks';
import {
  deleteServerSavedTemplate,
  importServerSavedTemplates,
  listServerSavedTemplates,
  saveServerSavedTemplate,
  type SavedTemplateVisibility,
  type ServerSavedTemplate,
} from '@erp/platform/savedTemplatesApi';

export interface RecordTemplate extends TemplateDefinition<RecordValues> {
  /** Fields it was saved with that name another company's records. */
  readonly leftOut?: readonly string[] | undefined;
  /** Visibility when stored in the workspace template table. */
  readonly visibility?: SavedTemplateVisibility | undefined;
  /** Server template id (when stored in erp.saved_templates). */
  readonly serverId?: string | undefined;
  /** Server optimistic version (when stored in erp.saved_templates). */
  readonly serverVersion?: number | undefined;
}

interface SavedRecordTemplate extends SavedTemplate<RecordValues>, RecordTemplate {}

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
  const surfaceKey = recordTemplateSurface(surface);
  const builtIn = useMemo(() => presets.map(fromPreset), [presets]);
  const stored = useTemplateLibrary<RecordValues>('erp', surfaceKey, builtIn, {
    partial: true,
  });
  const serverQuery = useErpResource<readonly ServerSavedTemplate[]>(
    companyId ? `saved-templates:${surfaceKey}` : null,
    (signal) => listServerSavedTemplates(surfaceKey, signal),
  );
  const serverRows = useMemo(() => serverQuery.data ?? [], [serverQuery.data]);
  const [sharing, setSharing] = useState(false);

  const refreshServer = useCallback(() => {
    serverQuery.reload();
  }, [serverQuery]);

  useEffect(() => {
    for (const item of stored.saved) {
      const cleaned = scrubPrivateValues(surface, item.payload);
      if (cleaned) stored.library.save({ ...item, payload: cleaned });
    }
  }, [stored.library, stored.saved, surface]);

  const serverTemplates = useMemo<SavedRecordTemplate[]>(
    () =>
      serverRows.map((row) => {
        const { values, leftOut } = readSavedValues(surface, row.payload, companyId);
        return {
          id: `shared:${row.id}`,
          serverId: row.id,
          serverVersion: row.version,
          visibility: row.visibility,
          surface: surfaceKey,
          createdAt: row.created_at,
          updatedAt: row.updated_at,
          title: row.title,
          description: row.description || undefined,
          category: row.category || undefined,
          payload: values,
          leftOut: leftOut.map((field) => field.label),
        };
      }),
    [companyId, serverRows, surface, surfaceKey],
  );

  const localTemplates = useMemo<SavedRecordTemplate[]>(
    () =>
      stored.saved.map((item) => {
        const { values, leftOut } = readSavedValues(surface, item.payload, companyId);
        return {
          ...item,
          visibility: 'private' as const,
          payload: values,
          leftOut: leftOut.map((field) => field.label),
        };
      }),
    [companyId, stored.saved, surface],
  );

  const view = useMemo(() => {
    const combinedSaved = [...serverTemplates, ...localTemplates];
    return { ...stored, saved: combinedSaved, templates: [...combinedSaved, ...builtIn] };
  }, [builtIn, localTemplates, serverTemplates, stored]);

  const shareToCompany = useCallback(
    async (template: RecordTemplate) => {
      if (!companyId) return false;
      setSharing(true);
      try {
        const existing = template.serverId
          ? serverRows.find((r) => r.id === template.serverId)
          : undefined;
        await saveServerSavedTemplate({
          ...(existing ? { id: existing.id, expected_version: existing.version } : {}),
          surface_key: surfaceKey,
          title: template.title,
          description: template.description ?? '',
          category: template.category ?? '',
          payload: { ...savedValues(surface, template.payload, companyId) },
          visibility: 'company',
        });
        refreshServer();
        return true;
      } finally {
        setSharing(false);
      }
    },
    [companyId, refreshServer, serverRows, surface, surfaceKey],
  );

  const importPersonalToCompany = useCallback(async () => {
    if (!companyId || stored.saved.length === 0) return 0;
    setSharing(true);
    try {
      const imported = await importServerSavedTemplates(
        stored.saved.map((item) => ({
          surface_key: surfaceKey,
          title: item.title,
          description: item.description ?? '',
          category: item.category ?? '',
          payload: { ...savedValues(surface, item.payload, companyId, item.payload) },
          visibility: 'company' as const,
        })),
      );
      refreshServer();
      return imported.length;
    } finally {
      setSharing(false);
    }
  }, [companyId, refreshServer, stored.saved, surface, surfaceKey]);

  const removeServerTemplate = useCallback(
    async (serverId: string) => {
      await deleteServerSavedTemplate(serverId);
      refreshServer();
    },
    [refreshServer],
  );

  const updateServerTemplate = useCallback(
    async (template: RecordTemplate, nextTitle: string, nextPayload: Record<string, unknown>) => {
      if (!companyId || !template.serverId) return false;
      setSharing(true);
      try {
        await saveServerSavedTemplate({
          id: template.serverId,
          ...(template.serverVersion !== undefined
            ? { expected_version: template.serverVersion }
            : {}),
          surface_key: surfaceKey,
          title: nextTitle,
          description: template.description ?? '',
          category: template.category ?? '',
          payload: { ...savedValues(surface, nextPayload, companyId) },
          visibility: template.visibility ?? 'company',
        });
        refreshServer();
        return true;
      } finally {
        setSharing(false);
      }
    },
    [companyId, refreshServer, surface, surfaceKey],
  );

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
  return {
    view,
    gallery,
    ranked,
    loading,
    sharing,
    personalCount: stored.saved.length,
    sharedCount: serverRows.filter((row) => row.visibility === 'company').length,
    personalTemplates: localTemplates,
    sharedTemplates: serverTemplates.filter((item) => item.visibility === 'company'),
    shareToCompany,
    importPersonalToCompany,
    removeServerTemplate,
    updateServerTemplate,
  };
}
