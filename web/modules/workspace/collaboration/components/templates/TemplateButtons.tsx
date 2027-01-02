import { lazy, Suspense, useState } from 'react';
import { BookmarkPlusIcon, LayoutTemplateIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { errorText } from '../../lib/records';
import type { ReadRecord } from './SaveTemplateFlow';

/** Small enough for every page; the templates and their editor load when asked for. */

const saveFlow = () => import('./SaveTemplateFlow');
const LazySaveDialog = lazy(() =>
  saveFlow().then((module) => ({ default: module.SaveTemplateDialog })),
);
const LazyTaskSheet = lazy(() =>
  import('./TaskTemplateSheet').then((module) => ({ default: module.TaskTemplateSheet })),
);

export function SaveAsTemplateButton({
  kind,
  id,
}: {
  readonly kind: ReadRecord['kind'];
  readonly id: string;
}) {
  const toast = useToast();
  const [reading, setReading] = useState(false);
  const [record, setRecord] = useState<ReadRecord | null>(null);
  const read = async () => {
    setReading(true);
    try {
      const { readRecord } = await saveFlow();
      const next = await readRecord(kind, id);
      setRecord(next);
      if (next.source.note) toast.push(next.source.note, 'info');
    } catch (error) {
      toast.push(errorText(error, `The ${kind} could not be read. Try again.`), 'error');
    } finally {
      setReading(false);
    }
  };
  return (
    <>
      <Btn
        variant="ghost"
        loading={reading}
        icon={<BookmarkPlusIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => void read()}
      >
        Save as template
      </Btn>
      {record && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading template dialog…
            </span>
          }
        >
          <LazySaveDialog record={record} onClose={() => setRecord(null)} />
        </Suspense>
      )}
    </>
  );
}

export function TaskFromTemplateButton({
  project,
}: {
  /** The new task goes on this project. */
  readonly project?: ErpRecord | undefined;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Btn
        variant="ghost"
        icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => setOpen(true)}
      >
        Task from template
      </Btn>
      {open && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading template picker…
            </span>
          }
        >
          <LazyTaskSheet project={project} onClose={() => setOpen(false)} />
        </Suspense>
      )}
    </>
  );
}
