import { useState, type FormEvent } from 'react';
import { ArchiveRestoreIcon, PauseCircleIcon, PlayCircleIcon } from 'lucide-react';
import { Btn, Chip, cn, Field, focusRing, Sheet, TextInput, useToast } from '@linearbits/sdk/ui';
import {
  fetchPlatformDeletedWorkspaceContents,
  fetchPlatformDeletedWorkspaces,
  holdPlatformWorkspaceErasure,
  restorePlatformTenant,
  type PlatformDeletedWorkspace,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { PlatformReadNotice, PlatformResults } from './PlatformResults';
import { ErpPanel } from './ui';
import { formatDate } from '@erp/kit/format';
import { usePlatformRead } from './usePlatformRead';

const KEY = 'platform:deleted-workspaces';

function day(value?: string): string {
  return formatDate(value) || '—';
}

function state(
  row: PlatformDeletedWorkspace,
  erasureEnabled: boolean,
): { readonly label: string; readonly tone: 'good' | 'warn' | 'bad' | 'muted' } {
  if (row.status === 'erased') return { label: `Erased ${day(row.erased_at)}`, tone: 'muted' };
  if (row.on_hold) return { label: 'On hold', tone: 'warn' };
  if (row.error) return { label: 'Erasing failed', tone: 'bad' };
  if (row.status === 'erasing') return { label: 'Being erased', tone: 'bad' };
  if (!row.erasable) return { label: 'Kept', tone: 'muted' };
  if (new Date(row.erase_after).getTime() > Date.now()) {
    return { label: `Owner can restore until ${day(row.erase_after)}`, tone: 'good' };
  }
  return erasureEnabled
    ? { label: 'Erased tonight', tone: 'bad' }
    : { label: 'Kept, erasing is off', tone: 'muted' };
}

const plural = (n: number, one: string) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`;
const total = (rows: Readonly<Record<string, number>>) =>
  Object.values(rows).reduce((sum, n) => sum + n, 0);

function Contents({ row }: { readonly row: PlatformDeletedWorkspace }) {
  const erased = row.status === 'erased';
  const read = usePlatformRead(erased ? null : `${KEY}:${row.tenant_id}`, (signal) =>
    fetchPlatformDeletedWorkspaceContents(row.tenant_id, signal),
  );
  const contents = erased
    ? { rows: row.removed ?? {}, total: total(row.removed ?? {}), files: row.files_removed }
    : read.data;
  if (!contents) return <PlatformReadNotice read={read} label="what the workspace holds" />;
  const tables = Object.entries(contents.rows).sort((a, b) => b[1] - a[1]);
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-medium text-ink">
        {erased ? 'What was erased' : 'What erasing would remove'}
      </h3>
      <p className="text-sm text-ink2">
        {`${plural(contents.total, 'record')} and ${plural(contents.files, 'file')}`}
      </p>
      {tables.length > 0 && (
        <ul className="max-h-64 divide-y divide-edge overflow-y-auto rounded-[var(--radius)] border border-edge text-xs">
          {tables.map(([name, rows]) => (
            <li key={name} className="flex justify-between gap-3 px-3 py-1.5">
              <span className="min-w-0 truncate text-ink2">{name.replaceAll('_', ' ')}</span>
              <span className="tabular-nums text-ink">{rows.toLocaleString()}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function DetailsSheet({
  row,
  onClose,
}: {
  readonly row: PlatformDeletedWorkspace;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState<'restore' | 'hold' | null>(null);
  const control = (extra = false) =>
    canManage
      ? ownerControl(isOwner, busy !== null || extra)
      : manageControl(canManage, busy !== null || extra);

  const run = async (kind: 'restore' | 'hold', action: () => Promise<string>) => {
    if (busy || !canManage || !isOwner) return;
    setBusy(kind);
    try {
      toast.push(await action(), 'success');
      invalidateErpResources(KEY);
      if (kind === 'restore') invalidateErpResources('platform:tenants');
      onClose();
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'That did not work', 'error');
    } finally {
      setBusy(null);
    }
  };
  const restore = () =>
    run('restore', async () => {
      const restored = await restorePlatformTenant(row.tenant_id);
      return restored.lost_host
        ? `${row.name} is back without its web address "${restored.lost_host}", which another workspace uses now`
        : `${row.name} is back`;
    });
  const hold = (on: boolean) =>
    run('hold', async () => {
      await holdPlatformWorkspaceErasure(row.tenant_id, on, reason.trim());
      return on ? `The data of ${row.name} is kept` : `The hold on ${row.name} is lifted`;
    });

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={reason.trim() !== ''}
      discardBody="The workspace has not been put on hold."
      busy={busy !== null}
      title={row.name}
      subtitle={row.tenant_id}
    >
      <div className="erp-platform-details space-y-5">
        <p className="text-sm text-ink2">
          {`Deleted ${day(row.deleted_at)}${row.deleted_by ? ` by ${row.deleted_by}` : ''}.`}
        </p>
        {row.error && (
          <p role="alert" className="text-sm text-bad [overflow-wrap:anywhere]">
            {row.error}
          </p>
        )}
        <Contents row={row} />
        {row.status === 'deleted' && (
          <Btn
            icon={<ArchiveRestoreIcon className="size-3.5" />}
            loading={busy === 'restore'}
            {...control()}
            onClick={() => void restore()}
          >
            Restore workspace
          </Btn>
        )}
        {row.status !== 'erased' && row.erasable && (
          <section className="space-y-2">
            <h3 className="text-sm font-medium text-ink">Keep the data longer</h3>
            {row.on_hold ? (
              <>
                <p className="text-sm text-ink2">{`On hold: ${row.hold_reason ?? ''}`}</p>
                <Btn
                  variant="quiet"
                  icon={<PlayCircleIcon className="size-3.5" />}
                  loading={busy === 'hold'}
                  {...control()}
                  onClick={() => void hold(false)}
                >
                  Lift the hold
                </Btn>
              </>
            ) : (
              <form
                className="space-y-2"
                onSubmit={(event: FormEvent) => {
                  event.preventDefault();
                  void hold(true);
                }}
              >
                <Field label="Reason" hint="For example a dispute, or a request from an authority.">
                  <TextInput
                    value={reason}
                    maxLength={500}
                    required
                    onChange={(event) => setReason(event.target.value)}
                    {...control()}
                  />
                </Field>
                <Btn
                  type="submit"
                  variant="quiet"
                  icon={<PauseCircleIcon className="size-3.5" />}
                  loading={busy === 'hold'}
                  {...control(!reason.trim())}
                >
                  Put on hold
                </Btn>
              </form>
            )}
          </section>
        )}
      </div>
    </Sheet>
  );
}

/** Deleted workspaces: until when each can be restored, and what erasing it removes. */
export function PlatformDeletedWorkspaces() {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const read = usePlatformRead(KEY, fetchPlatformDeletedWorkspaces);
  const rows = read.data?.workspaces ?? [];
  const selected = rows.find((row) => row.id === selectedId) ?? null;
  const erasureEnabled = read.data?.erasure_enabled ?? false;
  return (
    <ErpPanel title="Deleted workspaces">
      {read.data && (
        <p className="border-b border-edge px-3 py-2 text-xs text-ink3">
          {`An owner can restore a workspace for ${read.data.grace_days} days. `}
          {erasureEnabled
            ? 'After that its data is erased for good the next night.'
            : 'After that its data stays, because erasing is off on this server (WORKSPACE_ERASURE_ENABLED).'}
        </p>
      )}
      <PlatformResults
        rows={rows}
        read={read}
        label="deleted workspaces"
        empty="No deleted workspaces"
      >
        {(visible) => (
          <ul className="divide-y divide-edge">
            {visible.map((row) => {
              const { label, tone } = state(row, erasureEnabled);
              return (
                <li key={row.id} className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
                  <button
                    type="button"
                    tabIndex={0}
                    aria-haspopup="dialog"
                    className={cn(focusRing, 'erp-directory-trigger font-medium text-ink')}
                    onClick={() => setSelectedId(row.id)}
                  >
                    {row.name}
                  </button>
                  <span className="text-xs text-ink3">{`Deleted ${day(row.deleted_at)}`}</span>
                  <Chip tone={tone}>{label}</Chip>
                </li>
              );
            })}
          </ul>
        )}
      </PlatformResults>
      {selected && (
        <DetailsSheet key={selected.id} row={selected} onClose={() => setSelectedId(null)} />
      )}
    </ErpPanel>
  );
}
