import { useEffect, useMemo, useState } from 'react';
import { Pause, Play, RefreshCw, Terminal } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { fetchPlatformAuditLogs, type PlatformAuditLogRow } from './api/platformApi';
import { useErpResource } from './api/useErpResource';
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';

type WindowOption = '15m' | '1h' | '24h' | 'all';

function sinceIso(win: WindowOption): string | undefined {
  const now = Date.now();
  if (win === '15m') return new Date(now - 15 * 60_000).toISOString();
  if (win === '1h') return new Date(now - 60 * 60_000).toISOString();
  if (win === '24h') return new Date(now - 24 * 60 * 60_000).toISOString();
  return undefined;
}

export function PlatformLogsTab({ tenantId }: { tenantId?: string | undefined } = {}) {
  const [windowOpt, setWindowOpt] = useState<WindowOption>('24h');
  const [query, setQuery] = useState('');
  const [live, setLive] = useState(false);
  const [selected, setSelected] = useState<PlatformAuditLogRow | null>(null);

  const logs = useErpResource(
    `platform:logs-console:${windowOpt}`,
    (signal) => fetchPlatformAuditLogs({ limit: 200, since: sinceIso(windowOpt) }, signal),
    { unscoped: true },
  );

  // `logs` is a new object every render; its `reload` is stable, so typing in
  // the filter does not keep restarting (and postponing) the poll.
  const reloadLogs = logs.reload;
  useEffect(() => {
    if (!live) return;
    const id = window.setInterval(reloadLogs, 5000);
    return () => window.clearInterval(id);
  }, [live, reloadLogs]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = (logs.data ?? []).filter((row) => !tenantId || row.tenant_id === tenantId);
    if (!q) return list;
    return list.filter((row) =>
      [
        row.action,
        row.entity_name,
        row.entity_id,
        row.actor_email,
        row.tenant_id,
        row.user_id,
      ].some((v) =>
        String(v ?? '')
          .toLowerCase()
          .includes(q),
      ),
    );
  }, [logs.data, query, tenantId]);

  return (
    <div className="space-y-4">
      <ErpPanel
        title="Live Platform Logs Console"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments
              label="Log window"
              value={windowOpt}
              onChange={setWindowOpt}
              options={[
                { value: '15m', label: '15m' },
                { value: '1h', label: '1h' },
                { value: '24h', label: '24h' },
                { value: 'all', label: 'All' },
              ]}
            />
            <TextInput
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter action, entity, actor…"
              className="h-8 w-52"
            />
            <Btn
              size="xs"
              variant={live ? 'primary' : 'quiet'}
              icon={live ? <Pause className="size-3" /> : <Play className="size-3" />}
              onClick={() => setLive((v) => !v)}
            >
              {live ? 'Live (5s)' : 'Auto-tail'}
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              icon={<RefreshCw className="size-3" />}
              onClick={logs.reload}
            >
              Refresh
            </Btn>
          </div>
        }
      >
        {logs.loading && !logs.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-7 w-full" />
            <Skeleton className="h-7 w-full" />
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState icon={<Terminal />} title="No matching log events" />
        ) : (
          <div
            className="max-h-[34rem] overflow-auto"
            tabIndex={0}
            role="region"
            aria-label="Platform logs stream"
          >
            <table className="w-full text-left font-mono text-xs">
              <thead className="sticky top-0 border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  <th scope="col" className="px-3 py-2">
                    Timestamp
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Action
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Entity
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Actor
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Tenant
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {filtered.map((row) => {
                  const action = String(row.action ?? 'event');
                  const tone =
                    action.includes('delete') || action.includes('fail')
                      ? 'bad'
                      : action.includes('create') || action.includes('approve')
                        ? 'good'
                        : 'default';
                  return (
                    <tr
                      key={row.id}
                      onClick={() => setSelected(row)}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-1.5 whitespace-nowrap text-ink3">
                        {row.created_at ? new Date(row.created_at).toLocaleString() : '—'}
                      </td>
                      <td className="px-3 py-1.5">
                        <Chip tone={tone}>{action}</Chip>
                      </td>
                      <td className="px-3 py-1.5 text-ink">
                        {row.entity_name || '—'}
                        {row.entity_id ? `:${row.entity_id.slice(0, 8)}` : ''}
                      </td>
                      <td className="px-3 py-1.5 text-ink2">
                        {row.actor_email || row.user_id || 'system'}
                      </td>
                      <td className="px-3 py-1.5 text-ink3">{row.tenant_id || 'platform'}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>

      <Sheet
        open={selected !== null}
        onClose={() => setSelected(null)}
        title={selected?.action || 'Log entry'}
        subtitle={selected?.created_at ? new Date(selected.created_at).toLocaleString() : undefined}
      >
        {selected && (
          <div className="space-y-3">
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Actor: {selected.actor_email || selected.user_id || 'system'} · Tenant:{' '}
              {selected.tenant_id || 'platform'}
            </p>
            <pre className="max-h-[30rem] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-xs text-ink">
              {JSON.stringify(selected, null, 2)}
            </pre>
          </div>
        )}
      </Sheet>
    </div>
  );
}
