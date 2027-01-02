import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, ScrollTextIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { Monogram } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import {
  actionLabel,
  actorName,
  auditDiff,
  auditText as text,
  formatAuditValue,
  permissionChanges,
  recordLink,
  recordTypeLabel,
  type AuditDiff,
} from '../lib/auditLog';
import { ActionChip, ResultChip } from '../components/AuditParts';
import { useQueryPatch } from '../hooks/useReportParams';

function DetailSection({
  title,
  children,
}: {
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
        {title}
      </h3>
      {children}
    </section>
  );
}

function ChangesTable({
  changes,
}: {
  readonly changes: Extract<AuditDiff, { kind: 'diff' }>['changes'];
}) {
  return (
    <div className="overflow-x-auto rounded-[var(--radius)] border border-edge">
      <table className="w-full border-collapse">
        <caption className="sr-only">Fields changed, before and after</caption>
        <thead className="bg-panel2">
          <tr>
            {['Field', 'Before', 'After'].map((h) => (
              <th
                key={h}
                scope="col"
                className={cn(chromeText.xs, 'px-2.5 py-1.5 text-start font-semibold text-ink2')}
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {changes.map((c) => (
            <tr key={c.field} className="border-t border-edge align-top">
              <th
                scope="row"
                className={cn(chromeText.sm, 'px-2.5 py-1.5 text-start font-medium text-ink')}
              >
                {c.label}
              </th>
              <td className="px-2.5 py-1.5">
                <span
                  className={cn(
                    chromeText.sm,
                    'rounded-sm bg-badbg px-1 break-all text-bad line-through decoration-1',
                  )}
                >
                  <span className="sr-only">Before: </span>
                  {c.before}
                </span>
              </td>
              <td className="px-2.5 py-1.5">
                <span
                  className={cn(chromeText.sm, 'rounded-sm bg-goodbg px-1 break-all text-good')}
                >
                  <span className="sr-only">After: </span>
                  {c.after}
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function EntryDetail({ entry }: { readonly entry: ErpRecord }) {
  const [, update] = useQueryPatch();
  const user = text(entry['user_id']);
  const entity = text(entry['entity_type']);
  const item = text(entry['entity_id']);
  const follow = (filters: { user?: string; entity?: string; item?: string; q?: string }) =>
    update(
      {
        view: null,
        q: null,
        user: null,
        entity: null,
        item: null,
        page: null,
        record: null,
        ...filters,
      },
      { push: true },
    );
  const diff = auditDiff(entry);
  const perms = permissionChanges(entry['permission_changes']);
  const name = actorName(entry);
  const email = text(entry['user_email']);
  const link = recordLink(entry['entity_type'], entry['entity_id']);
  const error = text(entry['error_message']);
  const facts: [string, string][] = [
    ['When', formatDateTime(entry['created_at'], { seconds: true })],
    ['Role', text(entry['role_type'])],
    ['Impersonated by', text(entry['impersonator_id'])],
    [
      'Permission',
      [text(entry['resource']), text(entry['resource_action'])].filter(Boolean).join(':'),
    ],
    ['IP address', text(entry['ip_address'])],
    ['Device', text(entry['user_agent'])],
    ['Record ID', text(entry['entity_id'])],
    ['Request', text(entry['request_id'])],
  ];
  return (
    <ErpStack>
      <DetailSection title="Who">
        <div className="flex min-w-0 items-center gap-2">
          <Monogram name={name} size="sm" />
          <span className="min-w-0">
            <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>{name}</span>
            {email && email !== name && (
              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{email}</span>
            )}
          </span>
        </div>
      </DetailSection>

      <DetailSection title="What">
        <div className="flex flex-wrap items-center gap-1.5">
          <ActionChip action={entry['action']} />
          <span className={cn(chromeText.sm, 'text-ink')}>
            {recordTypeLabel(entry['entity_type'])}
            {text(entry['entity_name']) && ` · ${text(entry['entity_name'])}`}
          </span>
          <ResultChip status={entry['status']} />
        </div>
        {link && (
          <Link
            to={link}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex w-fit items-center gap-1 rounded-sm font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            Open the {recordTypeLabel(entry['entity_type']).toLowerCase()}
            <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          </Link>
        )}
      </DetailSection>

      {(user || email || entity) && (
        <DetailSection title="Related activity">
          <div className="flex flex-wrap gap-1">
            {user && (
              <Btn variant="quiet" onClick={() => follow({ user })}>
                Same user
              </Btn>
            )}
            {!user && email && (
              <Btn variant="quiet" onClick={() => follow({ q: email })}>
                Search by email
              </Btn>
            )}
            {entity && (
              <Btn variant="quiet" onClick={() => follow({ entity })}>
                Same record type
              </Btn>
            )}
            {entity && item && (
              <Btn variant="quiet" onClick={() => follow({ entity, item })}>
                Same record
              </Btn>
            )}
          </div>
        </DetailSection>
      )}

      {error && (
        <DetailSection title="Error">
          <p
            className={cn(chromeText.sm, 'rounded-[var(--radius)] bg-badbg px-2.5 py-1.5 text-bad')}
          >
            {error}
          </p>
        </DetailSection>
      )}

      <DetailSection title={diff.kind === 'values' ? 'Values recorded' : 'Changes'}>
        {diff.kind === 'diff' ? (
          <ChangesTable changes={diff.changes} />
        ) : diff.kind === 'values' ? (
          <dl className="m-0 grid grid-cols-[minmax(0,10rem)_minmax(0,1fr)] gap-x-3 gap-y-1">
            {diff.values.map((v) => (
              <div key={v.field} className="contents">
                <dt className={cn(chromeText.xs, 'truncate text-ink3')}>{v.label}</dt>
                <dd className={cn(chromeText.sm, 'm-0 break-all text-ink')}>{v.value}</dd>
              </div>
            ))}
          </dl>
        ) : (
          <p className={cn(chromeText.sm, 'text-ink3')}>
            No field changes were recorded for this entry.
          </p>
        )}
      </DetailSection>

      {(perms.added.length > 0 || perms.removed.length > 0) && (
        <DetailSection title="Permissions">
          <ul className="flex flex-col gap-1">
            {perms.added.map((p) => (
              <li key={`+${p.resource}`} className={cn(chromeText.sm, 'text-good')}>
                <span className="font-medium">+ {p.resource}</span> {p.actions}
              </li>
            ))}
            {perms.removed.map((p) => (
              <li key={`-${p.resource}`} className={cn(chromeText.sm, 'text-bad')}>
                <span className="font-medium">− {p.resource}</span> {p.actions}
              </li>
            ))}
          </ul>
        </DetailSection>
      )}

      <DetailSection title="Details">
        <dl className="m-0 grid grid-cols-[minmax(0,8rem)_minmax(0,1fr)] gap-x-3 gap-y-1">
          {facts
            .filter(([, value]) => value)
            .map(([label, value]) => (
              <div key={label} className="contents">
                <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                <dd className={cn(chromeText.xs, 'm-0 break-all text-ink2')}>
                  {formatAuditValue(value, 240)}
                </dd>
              </div>
            ))}
        </dl>
      </DetailSection>
    </ErpStack>
  );
}

function useAuditEntry(id: string | null): ErpResource<ErpRecord> {
  return useErpResource(id ? `reports:audit:entry:${id}` : null, (signal) =>
    getEntity('AuditLog', id ?? '', signal),
  );
}

const entryTitle = (entry: ErpRecord) =>
  `${actionLabel(entry['action'])} ${recordTypeLabel(entry['entity_type']).toLowerCase()}`;

/** The entry once read, a retry when it failed, placeholders meanwhile. */
function EntryState({
  resource,
  bare = false,
}: {
  readonly resource: ErpResource<ErpRecord>;
  readonly bare?: boolean;
}) {
  if (resource.data) return <EntryDetail entry={resource.data} />;
  if (resource.error) {
    return (
      <LoadFailed
        title="This entry could not load"
        error={resource.error}
        onRetry={resource.reload}
        bare={bare}
      />
    );
  }
  return (
    <ErpStack tight role="status" aria-label="Loading the entry">
      <Skeleton className="h-10" />
      <Skeleton className="h-24" />
      <Skeleton className="h-32" />
    </ErpStack>
  );
}

/** One audit entry in full, opened from the log by `?record=` on narrow screens. */
export function EntrySheet({
  id,
  onClose,
}: {
  readonly id: string | null;
  readonly onClose: () => void;
}) {
  const resource = useAuditEntry(id);
  const entry = resource.data;
  return (
    <Sheet
      open={id !== null}
      size="lg"
      onClose={onClose}
      title={entry ? entryTitle(entry) : 'Audit entry'}
      subtitle={entry ? formatDateTime(entry['created_at'], { seconds: true }) : undefined}
    >
      <PanelBoundary what="this entry" resetKeys={[id]}>
        <EntryState resource={resource} />
      </PanelBoundary>
    </Sheet>
  );
}

/** The entry opened by `?record=`, beside the log on wide screens; a prompt while none is open. */
export function EntryInspector({ id }: { readonly id: string | null }) {
  const resource = useAuditEntry(id);
  const entry = resource.data;
  if (id === null) {
    return (
      <EmptyState
        className="py-8"
        icon={<ScrollTextIcon />}
        title="No entry open"
        hint="Pick an entry in the log to see who did it and each field before and after."
      />
    );
  }
  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      {entry && (
        <p className="m-0 min-w-0">
          <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
            {entryTitle(entry)}
          </span>
          <Timestamp
            value={entry['created_at']}
            seconds
            className={cn(chromeText.xs, 'block text-ink3')}
          />
        </p>
      )}
      <EntryState resource={resource} bare />
    </ErpStack>
  );
}
