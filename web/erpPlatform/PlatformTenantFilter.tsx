import { useRef, useState } from 'react';
import { Building2Icon, CheckIcon, ChevronsUpDownIcon } from 'lucide-react';
import { Btn, cn, EmptyState, focusRing, Sheet, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { fetchPlatformTenantSummaries } from './api/platformApi';
import { useErpResource } from './api/useErpResource';

export interface TenantFilter {
  readonly id: string;
  readonly name: string;
}

export function PlatformTenantFilter({
  value,
  onChange,
}: {
  value: TenantFilter | null;
  onChange: (next: TenantFilter | null) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const search = useRef<HTMLInputElement>(null);
  const tenants = useErpResource(open ? 'platform:tenants' : null, fetchPlatformTenantSummaries, {
    unscoped: true,
  });
  const close = () => {
    setOpen(false);
    setQuery('');
  };
  const choose = (next: TenantFilter | null) => {
    onChange(next);
    close();
  };
  const filter = query.trim().toLowerCase();
  const matches = (tenants.data ?? []).filter((tenant) =>
    [tenant.name, tenant.id, tenant.slug, tenant.host, tenant.code].some((field) =>
      field?.toLowerCase().includes(filter),
    ),
  );
  const rowClass = cn(
    focusRing,
    'flex min-h-11 w-full items-center gap-3 px-3 py-2 text-start text-sm hover:bg-panel2',
  );
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      <button
        tabIndex={0}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={`Filter by tenant, ${value?.name ?? 'All tenants'}`}
        className={cn(
          focusRing,
          'flex min-h-9 max-w-full items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 text-sm text-ink hover:bg-panel2 pointer-coarse:min-h-11',
        )}
        onClick={() => setOpen(true)}
      >
        <Building2Icon className="size-4 shrink-0 text-ink3" aria-hidden="true" />
        <span className="max-w-64 truncate">{value?.name ?? 'All tenants'}</span>
        <ChevronsUpDownIcon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
      </button>
      {value && (
        <Btn size="sm" variant="ghost" onClick={() => onChange(null)}>
          Clear tenant filter
        </Btn>
      )}
      <Sheet
        open={open}
        onClose={close}
        title="Filter by tenant"
        subtitle="Applies to Users, Tenant Modules and Logs Console."
      >
        <TextInput
          ref={search}
          type="search"
          aria-label="Search tenants"
          placeholder="Name, domain or tenant ID"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <div className="mt-3 divide-y divide-edge rounded-[var(--radius)] border border-edge">
          <button
            tabIndex={0}
            type="button"
            aria-pressed={!value}
            className={rowClass}
            onClick={() => choose(null)}
          >
            <span className="flex-1">All tenants</span>
            {!value && <CheckIcon aria-hidden="true" className="size-4 text-accent" />}
          </button>
          {tenants.error || tenants.lastError ? (
            <div className="space-y-2 p-3">
              <p role="alert" className="text-sm text-bad">
                {tenants.error ?? tenants.lastError}
              </p>
              <Btn variant="quiet" size="sm" loading={tenants.loading} onClick={tenants.reload}>
                Try again
              </Btn>
            </div>
          ) : !tenants.data ? (
            <div role="status" aria-label="Loading tenants" className="space-y-2 p-3">
              <Skeleton className="h-7 w-2/3" />
              <Skeleton className="h-7 w-1/2" />
            </div>
          ) : !matches.length ? (
            <EmptyState
              title={filter ? 'No matching tenants' : 'No tenants available'}
              action={
                filter ? (
                  <Btn
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setQuery('');
                      search.current?.focus();
                    }}
                  >
                    Clear search
                  </Btn>
                ) : undefined
              }
            />
          ) : (
            matches.map(({ id, name, host, slug }) => (
              <button
                tabIndex={0}
                key={id}
                type="button"
                aria-pressed={value?.id === id}
                className={rowClass}
                onClick={() => choose({ id, name })}
              >
                <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                  <span className="block font-medium text-ink">{name}</span>
                  <span className="text-xs text-ink3">{host || slug || id}</span>
                </span>
                {value?.id === id && (
                  <CheckIcon className="size-4 text-accent" aria-hidden="true" />
                )}
              </button>
            ))
          )}
        </div>
      </Sheet>
    </div>
  );
}
