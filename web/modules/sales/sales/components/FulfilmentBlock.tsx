import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import {
  deliveryPath,
  deliveryStatus,
  lineProgress,
  type SalesFulfilment,
} from '../lib/deliveries';
import { shortDay } from '../lib/format';
import { Block } from './DocumentInspector';

/** How far a sales order's goods have got, line by line, and the deliveries that carried them. */
export function FulfilmentBlock({ read }: { readonly read: ErpResource<SalesFulfilment> }) {
  const data = read.data;
  if (data && data.lines.length === 0 && data.deliveries.length === 0) return null;
  return (
    <Block
      title="Delivery"
      actions={
        data?.has_backorder ? (
          <StatusChip option={{ value: 'waiting', label: 'Waiting for stock', tone: 'warn' }} />
        ) : undefined
      }
    >
      {!data ? (
        read.error ? (
          <LoadFailed
            quiet
            title="Could not load what was delivered."
            error={read.error}
            onRetry={read.reload}
          />
        ) : (
          <Skeleton className="h-14 w-full" ariaLabel="Loading what was delivered" />
        )
      ) : (
        <>
          <ul aria-label="Goods on this order" className="m-0 flex list-none flex-col gap-1.5 p-0">
            {data.lines.map((line) => (
              <li key={line.line}>
                <p className={cn(chromeText.sm, 'break-words text-ink')}>{line.name}</p>
                <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {lineProgress(line) || 'Nothing to deliver'}
                </p>
              </li>
            ))}
          </ul>
          {data.deliveries.length > 0 && (
            <ul aria-label="Deliveries" className="m-0 flex list-none flex-col gap-1 p-0">
              {data.deliveries.map((delivery) => (
                <li key={delivery.id} className="flex items-center justify-between gap-2">
                  <Link
                    to={deliveryPath(delivery.id)}
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      'min-w-0 truncate rounded font-medium text-[var(--eh-ink)] hover:underline',
                    )}
                  >
                    {[delivery.delivery_number, shortDay(delivery.dispatched_at)]
                      .filter(Boolean)
                      .join(' · ')}
                  </Link>
                  <StatusChip option={deliveryStatus(delivery.status)} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </Block>
  );
}
