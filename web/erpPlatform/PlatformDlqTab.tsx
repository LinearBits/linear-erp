import { PlayIcon, Trash2Icon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import type { ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import {
  deletePlatformDlqEntry,
  fetchPlatformDlq,
  replayPlatformDlqEntry,
} from './api/platformApi';
import { PlatformCollection } from './PlatformCollection';
import { usePlatformRead } from './usePlatformRead';

export interface PlatformMutationSpec {
  readonly resource: 'platform:dlq' | 'platform:announcements' | 'platform:demos';
  readonly id: string | null;
  readonly execute: () => Promise<unknown>;
  readonly success: string;
  readonly failure: string;
}

export function PlatformDlqTab({
  canManage,
  pendingFor,
  onMutate,
  onConfirmRemoval,
}: {
  readonly canManage: boolean;
  readonly pendingFor: (resource: PlatformMutationSpec['resource'], id: string | null) => boolean;
  readonly onMutate: (spec: PlatformMutationSpec) => Promise<void>;
  readonly onConfirmRemoval: (
    question: ConfirmOptions,
    spec: PlatformMutationSpec,
  ) => Promise<void>;
}) {
  const dlq = usePlatformRead('platform:dlq', fetchPlatformDlq);
  return (
    <PlatformCollection
      title="Outbox Dead-Letter Queue"
      label="queued events"
      empty="Dead-letter queue is empty"
      read={dlq}
      terms={(row) => [row.topic, row.tenant_id, row.error, row.id]}
    >
      {(visible) => (
        <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
          {visible.map((entry) => (
            <li
              key={entry.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
            >
              <div className="min-w-0 flex-1">
                <div className="font-medium text-ink">{entry.topic || entry.id}</div>
                <p className="text-xs text-ink3">
                  {[
                    entry.tenant_id,
                    entry.attempts != null ? `Attempts · ${entry.attempts}` : null,
                    entry.created_at && formatDateTime(entry.created_at),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
                <div className="text-xs text-bad">{entry.error || 'Unknown failure'}</div>
              </div>
              <div className="flex items-center gap-2">
                <Btn
                  size="xs"
                  variant="primary"
                  disabled={!canManage || pendingFor('platform:dlq', entry.id)}
                  icon={<PlayIcon className="size-3" />}
                  onClick={() =>
                    void onMutate({
                      resource: 'platform:dlq',
                      id: entry.id,
                      execute: () => replayPlatformDlqEntry(entry.id),
                      success: 'Message queued for replay',
                      failure: 'Could not replay the event',
                    })
                  }
                >
                  Replay
                </Btn>
                <Btn
                  size="xs"
                  variant="ghost"
                  disabled={!canManage || pendingFor('platform:dlq', entry.id)}
                  icon={<Trash2Icon className="size-3" />}
                  onClick={() =>
                    void onConfirmRemoval(
                      {
                        title: `Delete ${entry.topic || 'this event'}?`,
                        body: 'It leaves the queue and can never be replayed.',
                        confirmLabel: 'Delete event',
                      },
                      {
                        resource: 'platform:dlq',
                        id: entry.id,
                        execute: () => deletePlatformDlqEntry(entry.id),
                        success: 'Event deleted',
                        failure: 'Could not delete the event',
                      },
                    )
                  }
                >
                  Delete
                </Btn>
              </div>
            </li>
          ))}
        </ul>
      )}
    </PlatformCollection>
  );
}
