import { useMemo, useState, type ReactNode } from 'react';
import { LayoutGrid, List, Lock, Puzzle } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { countApps, groupApps, type TenantApp } from '../apps';
import { errorText } from '../lib/common';
import { ReadOnlyNote } from '../components/SettingsParts';
import { useAppCatalogue } from '../data';

const APP_STATES = ['all', 'enabled', 'available', 'excluded'] as const;
type AppState = (typeof APP_STATES)[number];
const STATE_NAMES: Record<AppState, string> = {
  all: 'All',
  enabled: 'Enabled',
  available: 'Available',
  excluded: 'Outside plan',
};

type AppsLayout = 'list' | 'grid';
const LAYOUTS = ['list', 'grid'] as const satisfies readonly AppsLayout[];
const LAYOUT_OPTIONS = [
  { value: 'list', label: 'List', icon: List },
  { value: 'grid', label: 'Cards', icon: LayoutGrid },
] as const;

function rowClass(layout: AppsLayout): string {
  return layout === 'grid'
    ? 'h-full rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]'
    : 'px-[var(--erp-panel-pad,0.75rem)] py-2.5';
}

function AppTitle({ app }: { readonly app: TenantApp }) {
  return (
    <span className="flex min-w-0 items-center gap-2 font-medium text-ink">
      <span className="truncate">{app.title}</span>
      {app.beta && (
        <Chip tone="accent" icon={null}>
          Beta
        </Chip>
      )}
    </span>
  );
}

function AppDescription({ app, layout }: { readonly app: TenantApp; readonly layout: AppsLayout }) {
  return (
    <span
      className={cn(
        'block',
        layout === 'grid' ? 'line-clamp-3 [overflow-wrap:anywhere]' : '[overflow-wrap:anywhere]',
      )}
      title={app.description}
    >
      {app.description}
    </span>
  );
}

/** An app the company may switch: its name and description label the switch. */
function AppSwitchRow({
  app,
  layout,
  pending,
  disabled,
  onToggle,
}: {
  readonly app: TenantApp;
  readonly layout: AppsLayout;
  readonly pending: boolean;
  readonly disabled: boolean;
  readonly onToggle: (app: TenantApp) => void;
}) {
  return (
    <li className={rowClass(layout)}>
      <ErpSwitch
        label={<AppTitle app={app} />}
        hint={app.description ? <AppDescription app={app} layout={layout} /> : undefined}
        accessibleLabel={app.title}
        checked={app.enabled}
        busy={pending}
        disabled={disabled}
        onChange={() => onToggle(app)}
      />
    </li>
  );
}

/** An app the company cannot switch here, with a chip saying why. */
function AppRow({
  app,
  layout,
  children,
}: {
  readonly app: TenantApp;
  readonly layout: AppsLayout;
  readonly children: ReactNode;
}) {
  return (
    <li className={cn('flex items-center gap-3', rowClass(layout))}>
      <div className="min-w-0 flex-1">
        <p className={cn(chromeText.sm, 'flex')}>
          <AppTitle app={app} />
        </p>
        {app.description && (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            <AppDescription app={app} layout={layout} />
          </p>
        )}
      </div>
      {children}
    </li>
  );
}

function AppSection({
  title,
  hint,
  count,
  layout,
  search,
  landmark = false,
  children,
}: {
  readonly title: string;
  readonly hint?: string | undefined;
  readonly count: number;
  readonly layout: AppsLayout;
  readonly search: string;
  readonly landmark?: boolean | undefined;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      description={hint}
      count={count}
      landmark={landmark}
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

/**
 * Settings → Apps: the company's optional apps with on/off switches. A switch
 * calls `POST /plugins/toggle/{id}` (platform:manage), then the bootstrap is
 * read again so the rail follows at once.
 */
export default function AppsPage() {
  const toast = useToast();
  const can = useErpCan();
  const companyName = useErpCompany()?.name ?? 'this company';
  const canManage = can('platform:manage');
  const [search, setSearch] = useQueryText('q');
  const [state, setState] = useQueryParam<AppState>('state', 'all', { allowed: APP_STATES });
  const [layout, setLayout] = useViewMode<AppsLayout>(LAYOUTS, 'list');
  const [pendingId, setPendingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [turningOff, setTurningOff] = useState<TenantApp | null>(null);

  const catalogue = useAppCatalogue(true);
  const apps = useMemo(() => catalogue.data ?? [], [catalogue.data]);
  const matches = useMemo(() => groupApps(apps, search), [apps, search]);
  const { on, available } = countApps(matches);
  const counts = {
    all: on + available + matches.notInPlan.length,
    enabled: on,
    available,
    excluded: matches.notInPlan.length,
  };
  const groups = {
    alwaysOn: state === 'all' || state === 'enabled' ? matches.alwaysOn : [],
    notInPlan: state === 'all' || state === 'excluded' ? matches.notInPlan : [],
    switchable: matches.switchable.filter(
      (app) => state === 'all' || state === (app.enabled ? 'enabled' : 'available'),
    ),
  };
  const total = groups.switchable.length + groups.notInPlan.length + groups.alwaysOn.length;

  const toggle = async (app: TenantApp) => {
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
      toast.push(`${app.title} is ${enabled ? 'on' : 'off'}`, 'success');
    } catch (err) {
      setError(errorText(err, `${app.title} could not be changed. Try again.`));
    } finally {
      setPendingId(null);
      setTurningOff(null);
    }
  };

  const request = (app: TenantApp) => {
    if (app.enabled) setTurningOff(app);
    else void toggle(app);
  };

  return (
    <ErpPage
      icon={Puzzle}
      eyebrow="Settings"
      title="Apps"
      description={`Turn apps on or off for ${companyName}. A change applies at once for everyone in the company, and turning an app off keeps its data.`}
      actions={
        <RefreshButton
          loading={catalogue.loading}
          onClick={catalogue.reload}
          updatedAt={catalogue.updatedAt}
        />
      }
    >
      <ErpStack className={cn(layout === 'list' && 'max-w-3xl')}>
        {!canManage && <ReadOnlyNote>Only an owner or admin can turn apps on or off.</ReadOnlyNote>}
        {error && <ErpFormError>{error}</ErpFormError>}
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
        ) : total === 0 && state !== 'all' && (counts.all > 0 || !search.trim()) ? (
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
        ) : total === 0 && search.trim() ? (
          <NoMatches
            title={`No app matches “${search.trim()}”`}
            hint="Try part of an app’s name, or a word for what it does."
            onClear={() => setSearch('')}
            clearLabel="Clear search"
          />
        ) : total === 0 ? (
          <ErpSection>
            <EmptyState
              icon={<Puzzle />}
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
          <>
            {groups.switchable.length > 0 && (
              <AppSection
                title="Apps"
                hint="Switch on what the company uses."
                count={groups.switchable.length}
                layout={layout}
                search={search}
                landmark
              >
                {groups.switchable.map((app) => (
                  <AppSwitchRow
                    key={app.id}
                    app={app}
                    layout={layout}
                    pending={pendingId === app.id}
                    disabled={
                      !canManage ||
                      (pendingId !== null && pendingId !== app.id) ||
                      (!app.enabled && !app.canEnable)
                    }
                    onToggle={request}
                  />
                ))}
              </AppSection>
            )}
            {groups.notInPlan.length > 0 && (
              <AppSection
                title="Not in your plan"
                hint="Your plan does not include these apps, so they cannot be turned on here."
                count={groups.notInPlan.length}
                layout={layout}
                search={search}
              >
                {groups.notInPlan.map((app) => (
                  <AppRow key={app.id} app={app} layout={layout}>
                    <Chip tone="muted" icon={<Lock className="size-3" />}>
                      Not in plan
                    </Chip>
                  </AppRow>
                ))}
              </AppSection>
            )}
            {groups.alwaysOn.length > 0 && (
              <AppSection
                title="Always on"
                hint="The core of every workspace."
                count={groups.alwaysOn.length}
                layout={layout}
                search={search}
              >
                {groups.alwaysOn.map((app) => (
                  <AppRow key={app.id} app={app} layout={layout}>
                    <Chip tone="good" icon={null}>
                      On
                    </Chip>
                  </AppRow>
                ))}
              </AppSection>
            )}
          </>
        )}
      </ErpStack>

      <ConfirmDialog
        open={turningOff !== null}
        title={`Turn off ${turningOff?.title ?? 'this app'}?`}
        body={`${turningOff?.title ?? 'The app'} leaves the menu for everyone in ${companyName}. Nothing is deleted${
          turningOff && !turningOff.canEnable
            ? ', but it is not in your plan: once it is off, you cannot turn it back on yourself.'
            : ': turn it back on any time and everything is still there.'
        }`}
        confirmLabel="Turn off"
        busy={pendingId !== null}
        onConfirm={() => turningOff && void toggle(turningOff)}
        onClose={() => setTurningOff(null)}
      />
    </ErpPage>
  );
}
