import { useMemo, useState } from 'react';
import { CheckIcon, SearchIcon, ShieldIcon, XIcon } from 'lucide-react';
import { Chip, chromeText, cn, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import {
  buildRoleAccessResources,
  filterRoleAccess,
  formatRoleToken,
  groupRoleAccess,
  sessionRoleNames,
  summarizeRoleAccess,
  type RoleAccessMode,
} from '@erp/kit/roleAccess';
import { useErpBootstrap, useErpCompany } from '@erp/hooks/useErpSession';
import { useRegisteredModules } from './ErpRegistry';
import { ErpDialog } from './ErpDialog';
import { Segments } from './Segments';

function ActionChip({ action, allowed }: { readonly action: string; readonly allowed: boolean }) {
  const Icon = allowed ? CheckIcon : XIcon;
  return (
    <span
      className={cn(
        chromeText.xs,
        'inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 font-medium',
        allowed
          ? 'border-good/30 bg-goodbg text-good'
          : 'border-edge bg-panel2/60 text-ink3 line-through decoration-ink3/50',
      )}
    >
      <Icon aria-hidden="true" className="size-3 shrink-0" />
      <span>{formatRoleToken(action)}</span>
    </span>
  );
}

function RoleAccessBody() {
  const bootstrap = useErpBootstrap();
  const roleNames = sessionRoleNames(bootstrap.data?.roles, bootstrap.data?.role);
  const company = useErpCompany();
  const modules = useRegisteredModules();
  const [mode, setMode] = useState<RoleAccessMode>('all');
  const [query, setQuery] = useState('');

  const resources = useMemo(
    () => buildRoleAccessResources(modules, bootstrap.data?.permissions ?? null),
    [modules, bootstrap.data?.permissions],
  );
  const summary = useMemo(() => summarizeRoleAccess(resources), [resources]);
  const filtered = useMemo(
    () => filterRoleAccess(resources, mode, query),
    [resources, mode, query],
  );
  const groups = useMemo(() => groupRoleAccess(filtered), [filtered]);

  if (bootstrap.loading && !bootstrap.data) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-24 w-full" />
        <Skeleton className="h-24 w-full" />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2">
            <span className="erp-chip size-8 shrink-0" aria-hidden="true">
              <ShieldIcon className="size-4" />
            </span>
            <div className="min-w-0">
              <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                {roleNames.join(', ') || 'Workspace member'}
              </p>
              {company?.name && (
                <p className={cn(chromeText.xs, 'truncate text-ink3')}>{company.name}</p>
              )}
            </div>
          </div>
          {summary.unrestricted ? (
            <Chip tone="good">Full workspace access</Chip>
          ) : (
            <Chip tone="default">
              {summary.allowedAreas} / {summary.totalAreas} areas
            </Chip>
          )}
        </div>
        <div className={cn(chromeText.xs, 'mt-2 flex flex-wrap gap-x-4 gap-y-1 text-ink3')}>
          <span>Allowed: {summary.allowedAreas}</span>
          <span>Partial: {summary.partialAreas}</span>
          <span>Restricted: {summary.blockedAreas}</span>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-0 flex-1">
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
          />
          <input
            type="search"
            aria-label="Filter permissions"
            placeholder="Filter areas or actions…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className={cn(INPUT_CLS, 'ps-8')}
          />
        </div>
        <Segments<RoleAccessMode>
          label="Permission visibility"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'all', label: 'All', count: resources.length },
            { value: 'allowed', label: 'Allowed', count: summary.allowedAreas },
            {
              value: 'denied',
              label: 'Restricted',
              count: summary.blockedAreas + summary.partialAreas,
            },
          ]}
        />
      </div>

      {groups.length === 0 ? (
        <p role="status" className={cn(chromeText.sm, 'py-6 text-center text-ink3')}>
          {query.trim()
            ? `No permission areas match “${query.trim()}”.`
            : mode === 'denied'
              ? 'No restricted areas for your roles.'
              : 'No permission records loaded for this workspace yet.'}
        </p>
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
          {groups.map((group) => (
            <section key={group.category} aria-label={group.category} className="min-w-0">
              <h3 className={cn(chromeText.xs, 'mb-1.5 font-semibold text-foreground-light')}>
                {group.category}
              </h3>
              <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel">
                {group.items.map((item) => (
                  <li key={item.key} className="flex flex-col gap-1.5 px-3 py-2">
                    <div className="flex items-baseline justify-between gap-2">
                      <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                        {item.label}
                      </span>
                      <span className={cn(chromeText.xs, 'font-mono text-ink3')}>{item.key}</span>
                    </div>
                    <div className="flex flex-wrap gap-1">
                      {(mode === 'all' || mode === 'allowed') &&
                        item.allowed.map((action) => (
                          <ActionChip key={`allow:${action}`} action={action} allowed />
                        ))}
                      {(mode === 'all' || mode === 'denied') &&
                        item.denied.map((action) => (
                          <ActionChip key={`deny:${action}`} action={action} allowed={false} />
                        ))}
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * Searchable, two-column inspector of the signed-in member's effective ERP role
 * and resource permissions.
 */
export function RoleAccessSheet({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  return (
    <ErpDialog
      open={open}
      size="xlarge"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <ShieldIcon className="size-4" aria-hidden="true" />
        </span>
      }
      className="md:max-w-[min(68rem,calc(100vw-2rem))]"
      onClose={onClose}
      title="My roles & permissions"
      subtitle="Effective access in this workspace"
    >
      {open && <RoleAccessBody />}
    </ErpDialog>
  );
}
