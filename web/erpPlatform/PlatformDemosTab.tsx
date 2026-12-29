import { Btn } from '@linearbits/sdk/ui';
import { Timestamp } from '@erp/components/Timestamp';
import { fetchPlatformDemoRequests, setDemoRequestHandled } from './api/platformApi';
import type { PlatformMutationSpec } from './PlatformDlqTab';
import { PlatformCollection } from './PlatformCollection';
import { usePlatformRead } from './usePlatformRead';

export function PlatformDemosTab({
  canManage,
  pendingFor,
  onMutate,
}: {
  readonly canManage: boolean;
  readonly pendingFor: (resource: PlatformMutationSpec['resource'], id: string | null) => boolean;
  readonly onMutate: (spec: PlatformMutationSpec) => Promise<void>;
}) {
  const demos = usePlatformRead('platform:demos', fetchPlatformDemoRequests);
  return (
    <PlatformCollection
      title="Demo requests"
      label="demo requests"
      empty="No demo requests"
      read={demos}
      terms={(row) => [row.name, row.email, row.company, row.message]}
      filters={[
        { label: 'Open', matches: (row) => !row.handled },
        { label: 'Handled', matches: (row) => !!row.handled },
      ]}
    >
      {(visible) => (
        <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
          {visible.map((item) => (
            <li
              key={item.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
            >
              <div className="min-w-0">
                <div className="font-medium text-ink">
                  {item.name || item.email} {item.company ? `· ${item.company}` : ''}
                </div>
                <div className="text-xs text-ink2">{item.email}</div>
                {item.created_at && (
                  <Timestamp value={item.created_at} className="text-xs text-ink3" />
                )}
                {item.message && <p className="mt-1 text-xs text-ink3">{item.message}</p>}
              </div>
              <Btn
                size="xs"
                variant={item.handled ? 'ghost' : 'primary'}
                disabled={!canManage || pendingFor('platform:demos', item.id)}
                onClick={() =>
                  void onMutate({
                    resource: 'platform:demos',
                    id: item.id,
                    execute: () => setDemoRequestHandled(item.id, !item.handled),
                    success: item.handled
                      ? 'Demo request reopened'
                      : 'Demo request marked handled',
                    failure: 'Could not update demo request',
                  })
                }
              >
                {item.handled ? 'Handled (reopen)' : 'Mark handled'}
              </Btn>
            </li>
          ))}
        </ul>
      )}
    </PlatformCollection>
  );
}
