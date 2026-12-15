import { Link } from 'react-router-dom';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { monthLabel } from '@erp/kit/format';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { num } from '../lib/depreciation';
import { entryMonth, fieldText } from '../lib/format';
import { RowsSkeleton } from './ListParts';

/** The last months of depreciation posted, each linking to its entry. */
export function LatestDepreciation({
  latest,
  assetById,
  money,
}: {
  readonly latest: ErpResource<EntityPage>;
  readonly assetById: ReadonlyMap<string, ErpRecord>;
  readonly money: (value: number) => string;
}) {
  const items = latest.data?.items ?? [];

  return (
    <ErpSection title="Latest depreciation" level={3} flush landmark collapsible={false}>
      {latest.error && !latest.data ? (
        <LoadFailed
          title="Could not load the entries"
          error={latest.error}
          onRetry={latest.reload}
          bare
        />
      ) : latest.loading && !latest.data ? (
        <RowsSkeleton
          label="Loading the latest depreciation"
          className="p-[var(--erp-panel-pad,0.75rem)]"
        />
      ) : items.length === 0 ? (
        <EmptyState
          className="py-4"
          title="No depreciation posted yet"
          hint="Each month a schedule posts shows here, newest first."
        />
      ) : (
        <ul className="m-0 flex list-none flex-col p-0 pb-1">
          {items.map((e) => (
            <li key={String(e.id)} className="border-b border-edge last:border-0">
              <Link
                to={`${erpModulePath('assets', 'depreciation')}?record=${encodeURIComponent(String(e.id))}`}
                className={cn(
                  focusRing,
                  chromeText.sm,
                  'flex min-h-8 items-center gap-2 px-[var(--erp-panel-pad,0.75rem)] py-1.5 hover:bg-panel2',
                )}
              >
                <span className="min-w-0 flex-1 truncate text-ink">
                  {fieldText(assetById.get(fieldText(e, 'asset_id')), 'name') || 'Asset'}
                </span>
                <span className="shrink-0 text-ink3">
                  {monthLabel(entryMonth(e)) || entryMonth(e)}
                </span>
                <span className="erp-num w-24 shrink-0 text-ink">{money(num(e['amount']))}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
