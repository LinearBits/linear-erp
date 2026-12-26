import { useMemo } from 'react';
import { CheckCircle2Icon, FileQuestionIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { parseErrorLog, recordText, runsOnServer } from '../lib/importMonitor';
import { ImportOutcome } from './ImportOutcome';

/**
 * One import: how it went, the rows it left out, and the way to undo it. One
 * the browser ran, before the server did, only has the rows left out in its
 * `error_log`.
 */
export function ImportLogSheet({
  id,
  onClose,
}: {
  readonly id: string;
  readonly onClose: () => void;
}) {
  const log = useErpResource(
    id ? `entity:ImportHistory:log:${id}` : null,
    async (signal) =>
      (
        await listEntities('ImportHistory', {
          size: 1,
          filter: { id },
          fields: [
            'id',
            'file_name',
            'entity_label',
            'entity',
            'successful_records',
            'failed_records',
            'error_log',
          ],
          signal,
        })
      ).items[0] ?? null,
  );
  const record: ErpRecord | null = log.data ?? null;
  const errors = useMemo(() => parseErrorLog(log.data?.['error_log']), [log.data]);

  return (
    <Sheet
      open={id !== ''}
      onClose={onClose}
      title={(record && recordText(record, 'file_name')) || 'Import'}
      subtitle={record ? recordText(record, 'entity_label') : undefined}
      footer={
        id ? (
          <ButtonLink
            to={`${erpModulePath('operations', 'imports')}?record=${encodeURIComponent(id)}`}
          >
            Open the import record
          </ButtonLink>
        ) : null
      }
    >
      {log.error && !log.data ? (
        <LoadFailed what="the import" error={log.error} onRetry={log.reload} />
      ) : log.data === undefined ? (
        <ErpStack tight role="status" aria-label="Loading the import">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-4 w-full" />
          ))}
        </ErpStack>
      ) : record === null ? (
        <EmptyState
          icon={<FileQuestionIcon />}
          title="This import is not there"
          hint="It may have been deleted."
        />
      ) : runsOnServer(record) ? (
        <ImportOutcome id={id} record={record} />
      ) : errors.length === 0 ? (
        <EmptyState
          icon={<CheckCircle2Icon />}
          title="No log kept"
          hint="This import saved no rows left out."
        />
      ) : (
        <ol className="flex flex-col divide-y divide-edge" aria-label="Rows left out">
          {errors.map((e, i) => (
            <li
              key={`${e.line}-${i}`}
              className={cn(chromeText.sm, 'grid grid-cols-[5rem_1fr] gap-2 py-1.5')}
            >
              <span className="text-ink3 tabular-nums">{e.line ? `Line ${e.line}` : '—'}</span>
              <span className="min-w-0 break-words text-ink">{e.message}</span>
            </li>
          ))}
        </ol>
      )}
    </Sheet>
  );
}
