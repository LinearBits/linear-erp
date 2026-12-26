import { useMemo, useRef, useState, type ReactNode } from 'react';
import { LayoutGridIcon, ListIcon, PuzzleIcon, Settings2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { countApps, groupApps, type TenantApp } from '../lib/apps';
import { errorText } from '../lib/common';
import { ReadOnlyNote } from '../components/SettingsParts';
import { useAppCatalogue } from '../lib/data';

const APP_STATES = ['all', 'enabled', 'available', 'excluded'] as const;
type AppState = (typeof APP_STATES)[number];
const STATE_NAMES: Record<AppState, string> = {
  all: 'All',
  enabled: 'Installed',
  available: 'Available',
  excluded: 'Outside plan',
};

type AppsLayout = 'list' | 'grid';
const LAYOUTS = ['list', 'grid'] as const satisfies readonly AppsLayout[];
const LAYOUT_OPTIONS = [
  { value: 'list', label: 'List', icon: ListIcon },
  { value: 'grid', label: 'Cards', icon: LayoutGridIcon },
] as const;

function AppRow({
  app,
  layout,
  path,
  canManage,
  pending,
  disabled,
  onToggle,
}: {
  readonly app: TenantApp;
  readonly layout: AppsLayout;
  readonly path?: string | undefined;
  readonly canManage: boolean;
  readonly pending: boolean;
  readonly disabled: boolean;
  readonly onToggle: (app: TenantApp) => void;
}) {
  const canToggle = canManage && app.role === 'optional' && (app.enabled || app.canEnable);
  const action = app.enabled ? 'Deactivate' : 'Activate';
  return (
    <li
      className={cn(
        'flex min-w-0 flex-col gap-3 p-[var(--erp-panel-pad,0.75rem)]',
        layout === 'grid'
          ? 'h-full rounded-[var(--radius)] border border-edge bg-panel'
          : 'sm:flex-row sm:items-center sm:justify-between',
      )}
    >
      <div className="min-w-0 flex-1 space-y-1">
        <h3 className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 font-medium text-ink')}>
          <span className="break-words">{app.title}</span>
          {app.beta && (
            <Chip tone="accent" icon={null}>
              Beta
            </Chip>
          )}
          {app.role === 'essential' && (
            <Chip tone="muted" icon={null}>
              Built in
            </Chip>
          )}
        </h3>
        {app.description && (
          <p className={cn(chromeText.xs, 'text-ink3 [overflow-wrap:anywhere]')}>
            {app.description}
          </p>
        )}
      </div>
      {(path || canToggle) && (
        <div
          className={cn(
            'flex flex-wrap items-center gap-1.5',
            layout === 'list' && 'sm:justify-end',
          )}
          data-print="hide"
        >
          {path && (
            <ButtonLink
              to={path}
              aria-label={`Configure ${app.title}`}
              icon={<Settings2Icon aria-hidden="true" className="size-3.5" />}
            >
              Configure
            </ButtonLink>
          )}
          {canToggle && (
            <Btn
              variant={app.enabled ? 'quiet' : 'ghost'}
              aria-label={`${action} ${app.title}`}
              loading={pending}
              disabled={disabled}
              onClick={() => onToggle(app)}
            >
              {action}
            </Btn>
          )}
        </div>
      )}
    </li>
  );
}

function AppSection({
  title,
  hint,
  count,
  layout,
  search,
  children,
}: {
  readonly title: string;
  readonly hint?: string | undefined;
  readonly count: number;
  readonly layout: AppsLayout;
  readonly search: string;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      description={hint}
      count={count}
      padded={layout === 'grid'}
      resetKeys={[search]}
    >
      {layout === 'grid' ? (
        <ErpGrid as="ul" min="17rem" label={title}>
          {children}
        </ErpGrid>
      ) : (
        <ul aria-label={title} className="m-0 list-none divide-y divide-edge p-0">
          {children}
        </ul>
      )}
    </ErpSection>
  );
}

export default function AppsPage() {
  const toast = useToast();
  const can = useErpCan();
  const { appPath } = useErpConfiguration();
  const scope = useErpCompany()?.name ?? 'this workspace';
  const canManage = can('platform:manage');
  const [search, setSearch] = useQueryText('q');
  const [state, setState] = useQueryParam<AppState>('state', 'all', {
    allowed: APP_STATES,
  });
  const [layout, setLayout] = useViewMode<AppsLayout>(LAYOUTS, 'grid');
  const searchRef = useRef<HTMLInputElement>(null);
  const [pendingId, setPendingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [turningOff, setTurningOff] = useState<TenantApp | null>(null);
  const depImpact = useErpResource(
    turningOff ? `workflow:dependencies:module:${turningOff.id}` : '',
    async (signal) => {
      if (!turningOff) return [];
      const sel = currentSelection();
      if (!sel) return [];
      const res = unwrapData<{
        workflows?: { name?: string; inPublished?: boolean; enabled?: boolean }[];
      }>(
        await erpRequest(
          `/api/v1/workflow/tenants/${encodeURIComponent(sel.tenantId)}/dependencies`,
          { query: { kind: 'module', id: turningOff.id }, signal },
        ),
      );
      return res.workflows ?? [];
    },
  );
  const affectedWorkflows = (depImpact.data ?? []).filter((w) => w.name);

  const catalogue = useAppCatalogue(true);
  const changing = pendingId !== null || catalogue.loading || catalogue.error !== null;
  const apps = useMemo(() => catalogue.data ?? [], [catalogue.data]);
  const matches = useMemo(() => groupApps(apps, search), [apps, search]);
  const { on, available } = countApps(matches);
  const counts = {
    all: on + available + matches.notInPlan.length,
    enabled: on,
    available,
    excluded: matches.notInPlan.length,
  };
  const groups = [
    {
      state: 'enabled',
      hint: canManage ? 'Configure installed apps and deactivate optional apps.' : undefined,
      apps: [...matches.alwaysOn, ...matches.switchable.filter((app) => app.enabled)].sort(
        (left, right) => left.title.localeCompare(right.title),
      ),
    },
    {
      state: 'available',
      hint: 'Activate optional apps included in your plan.',
      apps: matches.switchable.filter((app) => !app.enabled),
    },
    {
      state: 'excluded',
      hint: 'These apps require a different plan.',
      apps: matches.notInPlan,
    },
  ] as const;
  const visibleGroups = groups.filter(
    (group) => group.apps.length > 0 && (state === 'all' || state === group.state),
  );

  const toggle = async (app: TenantApp) => {
    if (!canManage || changing) return;
    const enabled = !app.enabled;
    setPendingId(app.id);
    setError(null);
    try {
      await erpRequest(`/api/v1/plugins/toggle/${encodeURIComponent(app.id)}`, {
        method: 'POST',
        body: { enabled },
      });
      invalidateErpResources('settings:apps');
      invalidateErpResources('bootstrap');
      invalidateErpResources('workflow:automation-catalog');
      invalidateErpResources('workflow:logic:catalog');
      if (typeof BroadcastChannel !== 'undefined') {
        try {
          const ch = new BroadcastChannel('linear-automation-changes');
          ch.postMessage({ kind: 'module', tenantId: currentSelection()?.tenantId, id: app.id });
          ch.close();
        } catch {
          // Best-effort cross-tab notification.
        }
      }
      toast.push(`${app.title} ${enabled ? 'activated' : 'deactivated'}`, 'success');
      if (enabled) searchRef.current?.focus();
    } catch (err) {
      setError(errorText(err, `${app.title} could not be changed. Try again.`));
    } finally {
      setPendingId(null);
      setTurningOff(null);
    }
  };

  return (
    <ErpPage
      size="small"
      icon={PuzzleIcon}
      eyebrow="Settings"
      title="Apps"
      description={`Manage app availability and open configuration for ${scope}.`}
      actions={
        <div className="flex items-center gap-2">
          <ButtonLink to="/erp/templates/packs" variant="ghost">
            Industry packs
          </ButtonLink>
          <RefreshButton
            loading={catalogue.loading}
            onClick={catalogue.reload}
            updatedAt={catalogue.updatedAt}
          />
        </div>
      }
    >
      <ErpStack className={cn(layout === 'list' && 'max-w-5xl')}>
        {!canManage && (
          <ReadOnlyNote>Only an owner or admin can activate or deactivate apps.</ReadOnlyNote>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        {catalogue.error && catalogue.data && (
          <LoadFailed
            title="Could not refresh app availability"
            error={catalogue.error}
            onRetry={catalogue.reload}
            quiet
          />
        )}
        <ErpToolbar
          label="Find and arrange apps"
          sticky
          start={
            <SearchField
              value={search}
              onChange={setSearch}
              onClear={() => setSearch('')}
              label="Search apps"
              className="w-full max-w-sm"
              inputRef={searchRef}
              slashFocus
            />
          }
          end={
            <ViewToggle
              label="Layout"
              options={LAYOUT_OPTIONS}
              value={layout}
              onChange={setLayout}
            />
          }
        />

        {catalogue.data && (
          <div
            role="group"
            aria-label="App status"
            className="flex flex-wrap gap-1 border-b border-edge pb-2"
            data-print="hide"
          >
            {APP_STATES.map((key) => (
              <button
                tabIndex={0}
                key={key}
                type="button"
                aria-pressed={state === key}
                className={cn(
                  chromeText.xs,
                  'inline-flex min-h-8 items-center gap-1.5 rounded-md border px-2.5 font-medium pointer-coarse:min-h-11',
                  state === key
                    ? 'border-edge bg-panel2 text-ink'
                    : 'border-transparent text-ink2 hover:bg-panel2',
                )}
                onClick={() => setState(key === 'all' ? null : key)}
              >
                {STATE_NAMES[key]}{' '}
                <span className="font-mono tabular-nums text-ink3">{counts[key]}</span>
              </button>
            ))}
          </div>
        )}
        {catalogue.error && !catalogue.data ? (
          <LoadFailed
            title="Could not load the apps"
            error={catalogue.error}
            onRetry={catalogue.reload}
          />
        ) : !catalogue.data ? (
          <ErpSection padded>
            <ErpStack tight role="status" aria-label="Loading apps">
              {[0, 1, 2, 3].map((row) => (
                <Skeleton key={row} className="h-8 w-full" />
              ))}
            </ErpStack>
          </ErpSection>
        ) : visibleGroups.length === 0 && state !== 'all' && (counts.all > 0 || !search.trim()) ? (
          <NoMatches
            title={`No apps in “${STATE_NAMES[state]}”`}
            hint={
              search.trim()
                ? 'Other groups match your search.'
                : 'Choose a different app status to see more.'
            }
            onClear={() => setState(null)}
            clearLabel="Show all statuses"
          />
        ) : visibleGroups.length === 0 && search.trim() ? (
          <NoMatches
            title={`No app matches “${search.trim()}”`}
            hint="Try part of an app’s name, or a word for what it does."
            onClear={() => setSearch('')}
            clearLabel="Clear search"
          />
        ) : visibleGroups.length === 0 ? (
          <ErpSection>
            <EmptyState
              icon={<PuzzleIcon />}
              title="No apps to show"
              hint="Refresh to read the catalogue again."
              action={
                <Btn variant="ghost" onClick={catalogue.reload}>
                  Refresh
                </Btn>
              }
            />
          </ErpSection>
        ) : (
          visibleGroups.map((group) => (
            <AppSection
              key={group.state}
              title={STATE_NAMES[group.state]}
              hint={group.hint}
              count={group.apps.length}
              layout={layout}
              search={search}
            >
              {group.apps.map((app) => (
                <AppRow
                  key={app.id}
                  app={app}
                  layout={layout}
                  path={app.enabled ? appPath(app.id) : undefined}
                  canManage={canManage}
                  pending={pendingId === app.id}
                  disabled={changing}
                  onToggle={(selected) => {
                    if (selected.enabled) setTurningOff(selected);
                    else void toggle(selected);
                  }}
                />
              ))}
            </AppSection>
          ))
        )}
      </ErpStack>

      <ConfirmDialog
        open={turningOff !== null}
        title={`Deactivate ${turningOff?.title ?? 'this app'}?`}
        body={`This removes ${turningOff?.title ?? 'the app'} from the menu for everyone in ${scope}. Its data is kept.${
          depImpact.error
            ? ' Warning: could not verify whether any workflows depend on this module before deactivating.'
            : affectedWorkflows.length > 0
              ? ` Warning: ${affectedWorkflows.length} ${affectedWorkflows.length === 1 ? 'workflow references' : 'workflows reference'} this module (${affectedWorkflows.map((w) => w.name).join(', ')}). Live runs touching it will fail and publishing changes will be blocked until it is re-enabled or those steps are removed.`
              : ''
        }${
          turningOff && !turningOff.canEnable
            ? ' A plan that includes this app is required to activate it again.'
            : ''
        }`}
        confirmLabel="Deactivate"
        busyLabel="Deactivating…"
        restoreFocusTo={searchRef}
        busy={pendingId !== null}
        onConfirm={() => turningOff && void toggle(turningOff)}
        onClose={() => setTurningOff(null)}
      />
    </ErpPage>
  );
}
