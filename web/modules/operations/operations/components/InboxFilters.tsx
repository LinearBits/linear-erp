import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ErpToolbar } from '@erp/components/PageKit';
import type { InboxBox, RequestOrder } from '../lib/approvalInbox';

export function InboxFilters({
  box,
  canDecide,
  query,
  setQuery,
  scope,
  setScope,
  order,
  setOrder,
  listed,
  shown,
}: {
  readonly box: InboxBox;
  readonly canDecide: boolean;
  readonly query: string;
  readonly setQuery: (value: string) => void;
  readonly scope: string;
  readonly setScope: (value: string) => void;
  readonly order: RequestOrder;
  readonly setOrder: (value: RequestOrder) => void;
  readonly listed: number;
  readonly shown: number;
}) {
  return (
    <ErpToolbar
      label="Filter requests"
      start={
        <>
          <SearchField
            label="Search requests"
            placeholder="Reference, message or workflow"
            value={query}
            onChange={setQuery}
            onClear={() => setQuery('')}
            className="w-full max-w-xs"
            slashFocus
          />
          <select
            className={cn(INPUT_CLS, 'erp-select w-auto')}
            aria-label={box === 'waiting' ? 'Request stage' : 'Request status'}
            value={scope}
            onChange={(event) => setScope(event.target.value)}
          >
            <option value="">{box === 'waiting' ? 'All stages' : 'All statuses'}</option>
            {box === 'waiting' ? (
              <>
                <option value="escalated">Escalated</option>
                {canDecide && <option value="stand-in">Stand-in requests</option>}
              </>
            ) : (
              <>
                {box === 'mine' && <option value="pending">Waiting</option>}
                <option value="approved">Approved</option>
                <option value="rejected">Rejected</option>
                <option value="cancelled">Withdrawn</option>
              </>
            )}
          </select>
          <select
            className={cn(INPUT_CLS, 'erp-select w-auto')}
            aria-label="Order requests"
            value={order}
            onChange={(event) => setOrder(event.target.value as RequestOrder)}
          >
            <option value="">{box === 'decided' ? 'Last updated' : 'Newest first'}</option>
            <option value="oldest">Oldest first</option>
            {box === 'waiting' && <option value="deadline">Earliest deadline</option>}
          </select>
          <span className={cn(chromeText.sm, 'text-ink3')}>
            {shown} of {listed} listed
          </span>
        </>
      }
    />
  );
}
