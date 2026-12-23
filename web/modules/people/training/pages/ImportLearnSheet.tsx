import { useRef, useState } from 'react';
import { BookOpenIcon, DownloadIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { countLabel } from '@/lib/utils/plural';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpSession } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import {
  fetchLearnCatalogForTraining,
  importLearnCourses,
  type LearnCatalogTrainingCourse,
} from '../lib/learnCatalogBridge';
import { hoursText } from '../lib/trainingHub';
import { LearnLink } from './LearnLink';

const CATALOG_KEY = 'learn:training-import-catalog';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** Linear Learn's course catalog, each course importable into the Training catalog. */
export function ImportLearnSheet({
  open,
  onClose,
  existingCodes,
  onImported,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  /** Course codes already in the catalog, upper-cased. */
  readonly existingCodes: ReadonlySet<string>;
  readonly onImported: () => void;
}) {
  const toast = useToast();
  const session = useErpSession();
  const company = useErpCompany();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const catalog = useErpResource(open ? CATALOG_KEY : null, fetchLearnCatalogForTraining, {
    unscoped: true,
  });
  const [importError, setImportError] = useState<string | null>(null);
  const [importingCode, setImportingCode] = useState<string | null>(null);
  const listRef = useRef<HTMLElement>(null);
  useFocusRescue(listRef);

  const close = () => {
    setImportError(null);
    onClose();
  };

  const importCourse = async (item: LearnCatalogTrainingCourse) => {
    setImportingCode(item.code);
    setImportError(null);
    try {
      if (!tenantId || !company?.id) throw new Error('Open a company to import courses into.');
      await importLearnCourses(tenantId, company.id, [item.id]);
      invalidateErpResources('entity:TrainingCourse:');
      onImported();
      toast.push(`Imported “${item.title}” from Linear Learn`, 'success');
    } catch (err: unknown) {
      setImportError(errorText(err, 'Could not import course into Training.'));
    } finally {
      setImportingCode(null);
    }
  };

  const importing = importingCode !== null;
  const courses = catalog.data;
  return (
    <Sheet
      open={open}
      onClose={importing ? () => undefined : close}
      title="Import from Linear Learn Catalog"
      subtitle="Import official Linear Learn courses (public.courses) into your workspace’s Training catalog so employees can be enrolled and launch the interactive course directly."
      footer={
        <Btn variant="quiet" disabled={importing} onClick={close}>
          Close
        </Btn>
      }
    >
      <PanelBoundary what="the Linear Learn courses" bare>
        <ErpStack tight>
          {importError && <ErpFormError>{importError}</ErpFormError>}
          {catalog.loading && !courses ? (
            <ErpStack tight role="status" aria-label="Loading Linear Learn courses">
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </ErpStack>
          ) : catalog.error && !courses ? (
            <LoadFailed
              title="Linear Learn courses could not load"
              error={catalog.error}
              onRetry={catalog.reload}
            />
          ) : !courses || courses.length === 0 ? (
            <EmptyState
              icon={<BookOpenIcon />}
              title="No Linear Learn courses available"
              hint="Seed the Pad course catalog to import courses into ERP Training."
            />
          ) : (
            <ErpStack as="ul" tight ref={listRef} aria-label="Linear Learn courses">
              {courses.map((item) => (
                <li
                  key={item.id}
                  data-row-key={item.id}
                  className="flex flex-wrap items-start justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel p-2.5"
                >
                  <div className="min-w-0 flex-[1_1_14rem]">
                    <div className="flex min-w-0 items-center gap-2">
                      <p className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
                        {item.title}
                      </p>
                      <span className={cn(chromeText.xs, 'shrink-0 font-mono text-ink3')}>
                        {item.code}
                      </span>
                    </div>
                    {item.summary && (
                      <p className={cn(chromeText.xs, 'm-0 mt-0.5 line-clamp-2 text-ink2')}>
                        {item.summary}
                      </p>
                    )}
                    <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink3')}>
                      {[
                        countLabel(item.topicCount, 'topic'),
                        countLabel(item.itemCount, 'item'),
                        hoursText(item.estimatedHours),
                      ].join(' · ')}
                    </p>
                  </div>
                  <div className="ms-auto flex shrink-0 items-center gap-1.5">
                    <LearnLink
                      href={item.learnHref}
                      className={cn(chromeText.xs, 'px-2 py-1 font-medium')}
                    >
                      Preview
                    </LearnLink>
                    {existingCodes.has(item.code.toUpperCase()) ? (
                      <Chip tone="good" icon={null}>
                        Imported
                      </Chip>
                    ) : (
                      <Btn
                        size="xs"
                        variant="primary"
                        disabled={importing && importingCode !== item.code}
                        loading={importingCode === item.code}
                        icon={<DownloadIcon className="size-3.5" />}
                        onClick={() => void importCourse(item)}
                      >
                        {importingCode === item.code ? 'Importing…' : 'Import'}
                      </Btn>
                    )}
                  </div>
                </li>
              ))}
            </ErpStack>
          )}
        </ErpStack>
      </PanelBoundary>
    </Sheet>
  );
}
