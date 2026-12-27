import { loadProjectSource, loadTaskSource, type TemplateSource } from '../../lib/templateSources';
import type { ProjectTemplatePayload, TaskTemplatePayload } from '../../lib/templatePayloads';
import { PROJECT_CODEC, TASK_CODEC } from '../../lib/templateText';
import { WorkTemplateEditor } from './WorkTemplateEditor';

export type ReadRecord =
  | { readonly kind: 'task'; readonly source: TemplateSource<TaskTemplatePayload> }
  | { readonly kind: 'project'; readonly source: TemplateSource<ProjectTemplatePayload> };

/** The task or the project with everything under it, as the start of a template. */
export async function readRecord(kind: ReadRecord['kind'], id: string): Promise<ReadRecord> {
  return kind === 'task'
    ? { kind, source: await loadTaskSource(id) }
    : { kind, source: await loadProjectSource(id) };
}

export function SaveTemplateDialog({
  record,
  onClose,
}: {
  readonly record: ReadRecord;
  readonly onClose: () => void;
}) {
  return record.kind === 'task' ? (
    <WorkTemplateEditor
      codec={TASK_CODEC}
      seed={record.source.initial}
      known={record.source.known}
      onClose={onClose}
    />
  ) : (
    <WorkTemplateEditor
      codec={PROJECT_CODEC}
      seed={record.source.initial}
      known={record.source.known}
      onClose={onClose}
    />
  );
}
