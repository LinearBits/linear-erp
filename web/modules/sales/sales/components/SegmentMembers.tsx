import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { UsersIcon } from 'lucide-react';
import { chromeText, cn, Pager } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { text } from '../lib/documents';
import { mediumDay } from '../lib/format';
import { fetchSegmentMembers, type SegmentMember } from '../lib/segmentRules';

const PAGE = 25;

/** Who is in the segment, the biggest spenders first. */
export function SegmentMembers({ segmentId }: { readonly segmentId: string }) {
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const [page, setPage] = useState(0);
  const members = useErpResource(`customers:segment-members:${segmentId}:${page}`, (signal) =>
    fetchSegmentMembers(segmentId, page * PAGE, PAGE, signal),
  );
  const total = members.data?.total ?? 0;
  const lastPage = Math.max(0, Math.ceil(total / PAGE) - 1);
  useEffect(() => {
    if (members.data && page > lastPage) setPage(lastPage);
  }, [lastPage, members.data, page]);
  const columns = useMemo<DataTableColumn<SegmentMember>[]>(
    () => [
      {
        key: 'name',
        header: 'Customer',
        render: ({ customer }) => (
          <span className="flex flex-col">
            <span className="font-medium text-ink">
              {text(customer['full_name']) || 'Customer'}
            </span>
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {text(customer['phone']) || text(customer['email'])}
            </span>
          </span>
        ),
      },
      {
        key: 'orders',
        header: 'Purchases',
        align: 'right',
        render: (m) => <span className="erp-num">{formatCount(m.orders)}</span>,
      },
      {
        key: 'spent',
        header: 'Spent',
        align: 'right',
        render: (m) => <span className="erp-num">{formatMoney(m.spent, currency)}</span>,
      },
      {
        key: 'last',
        header: 'Last purchase',
        render: (m) => mediumDay(m.last_purchase_on) || 'Never',
      },
    ],
    [currency],
  );
  return (
    <ErpSection
      title="Who is in it"
      icon={UsersIcon}
      count={members.data ? total : undefined}
      description="As of the last time it was worked out, with all they ever bought."
      bodyClassName="p-2"
    >
      {members.error && !members.data ? (
        <LoadFailed
          title="Could not load the members."
          error={members.error}
          onRetry={members.reload}
          bare
        />
      ) : (
        <>
          <DataTable
            label="Members of the segment"
            columns={columns}
            rows={members.data?.members ?? []}
            rowKey={(m, i) => String(m.customer.id ?? i)}
            loading={
              (members.loading && !members.data) || (members.data !== undefined && page > lastPage)
            }
            failed={members.error !== null}
            onRowActivate={(m) =>
              void navigate(
                `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(String(m.customer.id))}`,
              )
            }
            empty={{
              icon: <UsersIcon />,
              title: 'Nobody is in it yet',
              hint: 'Set the rules, or loosen them if you have some.',
            }}
          />
          {total > PAGE && page <= lastPage && (
            <Pager
              className="border-t border-edge py-2"
              label="Pages of members"
              page={page}
              pageCount={Math.ceil(total / PAGE)}
              onPageChange={setPage}
            />
          )}
        </>
      )}
    </ErpSection>
  );
}
