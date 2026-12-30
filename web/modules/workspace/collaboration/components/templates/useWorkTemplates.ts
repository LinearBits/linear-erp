import { useMemo, useSyncExternalStore } from 'react';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { collectPages } from '@erp/kit/collectPages';
import {
  useTemplateGalleryActions,
  useTemplateLibrary,
  type TemplateLibraryView,
} from '@/lib/templates';
import { PROJECT_TEMPLATES } from '../../lib/projectTemplates';
import { companyTemplateIds, sharedTaskTemplates } from '../../lib/taskTemplateRows';
import {
  readProjectPayload,
  readTaskPayload,
  type ProjectTemplatePayload,
  type TaskTemplatePayload,
} from '../../lib/templatePayloads';
import type { RunState, TemplateRun } from '../../lib/templateRun';

const NO_ROWS: readonly never[] = [];

/** Saved templates may come from an older version: read each before a screen uses it. */
function useReadView<TPayload>(
  view: TemplateLibraryView<TPayload>,
  read: (value: unknown) => TPayload,
): TemplateLibraryView<TPayload> {
  return useMemo(() => {
    const saved = view.saved.map((item) => ({ ...item, payload: read(item.payload) }));
    return { ...view, saved, templates: [...saved, ...view.templates.slice(saved.length)] };
  }, [read, view]);
}

/** The person's own task templates, the company's shared ones and the ready ones. */
export function useTaskTemplates() {
  const can = useErpCan();
  const rows = useReviewResource(
    can('tasks:view') ? 'entity:TaskTemplate:library' : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('TaskTemplate', {
          page,
          size,
          sort: 'name',
          filter: { is_active: true },
          fields: [
            'id',
            'name',
            'category',
            'description',
            'title_template',
            'description_template',
            'default_priority',
            'default_checklist',
            'estimated_hours',
            'is_active',
          ],
          signal,
        }),
      ),
  );
  const items = rows.error || rows.lastError ? NO_ROWS : (rows.data?.items ?? NO_ROWS);
  const shared = useMemo(() => sharedTaskTemplates(items), [items]);
  const companyIds = useMemo(() => companyTemplateIds(shared), [shared]);
  const rowIds = useMemo(
    () => new Set(items.filter((row) => row['is_active'] !== false).map((row) => String(row.id))),
    [items],
  );
  const view = useReadView(
    useTemplateLibrary<TaskTemplatePayload>('erp', 'tasks', shared),
    readTaskPayload,
  );
  return { view, gallery: useTemplateGalleryActions(view), companyIds, rowIds, rows };
}

export type TaskTemplates = ReturnType<typeof useTaskTemplates>;

export function useProjectTemplates() {
  const view = useReadView(
    useTemplateLibrary<ProjectTemplatePayload>('erp', 'projects', PROJECT_TEMPLATES),
    readProjectPayload,
  );
  return { view, gallery: useTemplateGalleryActions(view) };
}

export type ProjectTemplates = ReturnType<typeof useProjectTemplates>;

const NO_RUN = null;
const idle = () => () => undefined;

/** Where a run is, or null before one starts. */
export function useRunState(run: TemplateRun | null): RunState | null {
  return useSyncExternalStore(run ? run.subscribe : idle, run ? run.getState : () => NO_RUN);
}
