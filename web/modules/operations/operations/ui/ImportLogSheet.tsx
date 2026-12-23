import { useMemo } from 'react';
import { CheckCircle2Icon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { parseErrorLog, recordText } from '../lib/importMonitor';

/** The rows an import left out, read from its `error_log` when the sheet opens. */
export function ImportLogSheet({
  record,
  onClose,
}: {
  readonly record: ErpRecord | null;
  readonly onClose: () => void;
}) {
  const id = record?.id;
  const log = useErpResource(
    id ? `entity:ImportHistory:log:${id}` : null,
    async (signal) =>
      (
        await listEntities('ImportHistory', {
          size: 1,
          filter: { id },
          fields: ['id', 'error_log'],
          signal,
        })
      ).items[0] ?? null,
  );
  const errors = useMemo(() => parseErrorLog(log.data?.['error_log']), [log.data]);

  return (
    <Sheet
      open={record !== null}
      onClose={onClose}
      title={record ? `Rows left out of ${recordText(record, 'file_name') || 'the import'}` : ''}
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
        <LoadFailed what="the log" error={log.error} onRetry={log.reload} />
      ) : log.loading && !log.data ? (
        <ErpStack tight role="status" aria-label="Loading the log">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-4 w-full" />
          ))}
        </ErpStack>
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
