import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayLongLabel, localDayOf } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { historyLines, type CollectionHistory as History } from '../lib/collections';
import { PanelSkeleton } from './ReportParts';

/** The reminders sent to a late payer and what they said (`getCollectionHistory`). */
export function CollectionHistory({ customerId }: { readonly customerId: string }) {
  const resource = useErpResource(`fn:getCollectionHistory:${customerId}`, (signal) =>
    callErpFunction<History>('getCollectionHistory', { customer_id: customerId }, signal),
  );
  const lines = resource.data ? historyLines(resource.data, dayLongLabel) : [];
  return (
    <section aria-label="Reminders and contacts" className="flex flex-col gap-2">
      <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Reminders and contacts</h3>
      {resource.error !== null && !resource.data ? (
        <LoadFailed
          title="Could not load what was sent"
          error={resource.error}
          onRetry={resource.reload}
        />
      ) : !resource.data ? (
        <PanelSkeleton label="Loading what was sent" />
      ) : lines.length === 0 ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          Nothing was sent or logged about their late payments yet.
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {lines.map((line) => (
            <li key={line.key} className="flex flex-col border-b border-line pb-2 last:border-b-0">
              <span className="flex flex-wrap justify-between gap-x-3">
                <span className={cn(chromeText.sm, line.problem ? 'text-bad' : 'text-ink')}>
                  {line.title}
                </span>
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {dayLongLabel(localDayOf(line.at) ?? '')}
                </span>
              </span>
              {line.detail && (
                <span className={cn(chromeText.xs, 'break-words text-ink3')}>{line.detail}</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
