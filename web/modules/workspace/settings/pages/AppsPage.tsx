import { useRef, useState, type ReactNode } from 'react';
import { LayoutGridIcon, ListIcon, PuzzleIcon, Settings2Icon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { erpModulePath } from '@erp/erpPaths';
import {
  AUTOMATION_CATALOG_KEY,
  broadcastAutomationChange,
  dependenciesKey,
  fetchDependencies,
  LOGIC_CATALOG_KEY,
} from '@erp/hooks/automationSync';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { countApps, groupApps, stoppedWorkflows, type TenantApp } from '../lib/apps';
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
  onReview,
}: {
  readonly app: TenantApp;
  readonly layout: AppsLayout;
  readonly path?: string | undefined;
  readonly canManage: boolean;
  readonly pending: boolean;
  readonly disabled: boolean;
  readonly onToggle: (app: TenantApp) => void;
  readonly onReview?: (() => void) | undefined;
}) {
  const canToggle = canManage && app.role === 'optional' && (app.enabled || app.canEnable);
  const action = app.enabled ? 'Deactivate' : 'Activate';
  return (
    <li
      className={cn(
        'flex min-w-0 flex-col gap-2.5 p-[var(--erp-panel-pad,0.75rem)]',
        layout === 'grid'
          ? 'erp-card h-full border p-3.5'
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
          {app.role === 'optional' && !app.canEnable && (
            <Chip tone="warn" icon={null}>
              {app.enabled ? 'Cannot reactivate on this plan' : 'Outside plan'}
            </Chip>
          )}
        </h3>
        {app.description && (
          <p className={cn(chromeText.xs, 'line-clamp-2 text-ink3 [overflow-wrap:anywhere]')}>
            {app.description}
          </p>
        )}
      </div>
      {(path || canToggle || onReview) && (
        <div
          className={cn(
            'flex flex-wrap items-center gap-1.5',
            layout === 'grid' && 'mt-auto pt-1',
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
          {onReview && (
            <Btn
              variant="quiet"
              disabled={disabled}
              aria-label={`Review workflows for ${app.title}`}
              onClick={onReview}
            >
              Workflows
            </Btn>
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
  const { appPath, canOpen } = useErpConfiguration();
  const scope = useErpCompany()?.name ?? 'this workspace';
  const canManage = can('platform:manage');
  const [search, setSearch] = useQueryText('q');
  const [state, setState] = useQueryParam<AppState>('state', 'all', {
    allowed: APP_STATES,
  });
  const [kind, setKind] = useQueryParam('kind', '', { allowed: ['optional', 'beta', 'configure'] });
  const [layout, setLayout] = useViewMode<AppsLayout>(LAYOUTS, 'grid');
  const searchRef = useRef<HTMLInputElement>(null);
  const [pendingId, setPendingId] = useState<string | null>(null);
  const writing = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [turningOff, setTurningOff] = useState<TenantApp | null>(null);
  const [review, setReview] = useState<TenantApp | null>(null);
  const seesWorkflows = useAutomationAccess().workflows;
  const leavingId = seesWorkflows ? (turningOff ?? review)?.id : undefined;
  const impact = useReviewResource(
    leavingId ? dependenciesKey('module', leavingId) : null,
    (signal) => fetchDependencies('module', leavingId ?? '', signal),
  );
  const impactError = impact.lastError || impact.error;
  const stopped =
    impact.data && !impactError
      ? stoppedWorkflows(impact.data.workflows)
      : impactError
        ? 'Which workflows use it could not be checked.'
        : leavingId && 'Checking which workflows use it…';

  const catalogue = useAppCatalogue(true);
  const catalogueError = catalogue.lastError || catalogue.error;
  const refused = [401, 403, 404, 410].includes(
    catalogue.lastErrorStatus ?? catalogue.errorStatus ?? 0,
  );
  const data = refused ? undefined : catalogue.data;
  const changing = pendingId !== null || catalogue.loading || Boolean(catalogueError);
  const configPath = (app: TenantApp) => {
    const path = app.enabled ? appPath(app.id) : undefined;
    return path && canOpen?.(path) !== false ? path : undefined;
  };
  const apps = (data ?? []).filter((app) =>
    kind === 'optional'
      ? app.role === 'optional'
      : kind === 'beta'
        ? app.beta
        : kind === 'configure'
          ? Boolean(configPath(app))
          : true,
  );
  const matches = groupApps(apps, search);
  const current = data?.find((app) => app.id === turningOff?.id);
  const offReady =
    canManage &&
    !changing &&
    Boolean(current?.enabled && current.role === 'optional') &&
    current?.canEnable === turningOff?.canEnable;
  if (turningOff && !pendingId && !offReady) setTurningOff(null);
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
    if (!canManage || changing || writing.current || app.role !== 'optional') return;
    const live = data?.find((item) => item.id === app.id);
    if (
      !live ||
      live.enabled !== app.enabled ||
      live.role !== 'optional' ||
      (!live.enabled && !live.canEnable)
    )
      return;
    if (
      app.enabled &&
      (!offReady || (leavingId && (!impact.data || impact.loading || impactError)))
    )
      return;
    writing.current = true;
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
      invalidateErpResources(AUTOMATION_CATALOG_KEY);
      invalidateErpResources(LOGIC_CATALOG_KEY);
      broadcastAutomationChange('module', app.id);
      toast.push(`${app.title} ${enabled ? 'activated' : 'deactivated'}`, 'success');
      if (enabled) searchRef.current?.focus();
    } catch (err) {
      setError(errorText(err, `${app.title} could not be changed. Try again.`));
    } finally {
      writing.current = false;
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
          {canOpen?.('/erp/templates/packs') !== false && (
            <ButtonLink to="/erp/templates/packs" variant="ghost">
              Industry packs
            </ButtonLink>
          )}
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
        {catalogueError && data && (
          <LoadFailed
            title="Could not refresh app availability"
            error={catalogueError}
            onRetry={catalogue.reload}
            quiet
          />
        )}
        <ErpToolbar
          label="Find and arrange apps"
          sticky
          start={
            <>
              <SearchField
                value={search}
                onChange={setSearch}
                onClear={() => setSearch('')}
                label="Search apps"
                className="w-full max-w-sm"
                inputRef={searchRef}
                slashFocus
              />
              <select
                aria-label="App type"
                className={cn(INPUT_CLS, 'w-auto')}
                value={kind}
                onChange={(event) => {
                  const value = event.target.value;
                  setKind(
                    value === 'optional' || value === 'beta' || value === 'configure'
                      ? value
                      : null,
                  );
                }}
              >
                <option value="">All app types</option>
                <option value="optional">Optional</option>
                <option value="beta">Beta</option>
                <option value="configure">Configurable</option>
              </select>
            </>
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

        {data && (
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
                  'inline-flex min-h-8 items-center gap-1.5 rounded-md border px-2.5 font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/70 pointer-coarse:min-h-11',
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
        {catalogueError && !data ? (
          <LoadFailed
            title="Could not load the apps"
            error={catalogueError}
            onRetry={catalogue.reload}
          />
        ) : !data ? (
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
        ) : visibleGroups.length === 0 && kind ? (
          <NoMatches
            title="No apps of this type"
            onClear={() => setKind(null)}
            clearLabel="Show all app types"
          />
        ) : visibleGroups.length === 0 ? (
          <ErpSection>
            <EmptyState
              icon={<PuzzleIcon />}
              title="No apps to show"
              hint="Refresh to read the catalog again."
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
                  path={configPath(app)}
                  onReview={seesWorkflows && app.enabled ? () => setReview(app) : undefined}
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
        body={[
          `This removes ${turningOff?.title ?? 'the app'} from the menu for everyone in ${scope}. Its data is kept.`,
          stopped,
          turningOff &&
            !turningOff.canEnable &&
            'A plan that includes this app is required to activate it again.',
        ]
          .filter(Boolean)
          .join(' ')}
        confirmLabel={
          impactError
            ? 'Retry workflow check'
            : leavingId && !impact.data
              ? 'Check workflows'
              : 'Deactivate'
        }
        busyLabel="Deactivating…"
        restoreFocusTo={searchRef}
        busy={pendingId !== null}
        onConfirm={() => {
          if (leavingId && (!impact.data || impactError || impact.loading)) {
            if (!impact.loading) impact.reload();
          } else if (turningOff) void toggle(turningOff);
        }}
        onClose={() => setTurningOff(null)}
      />
      {review && seesWorkflows && data && (
        <Sheet size="lg" open title={`Workflows using ${review.title}`} onClose={() => setReview(null)}>
          {impactError ? (
            <LoadFailed
              title="Could not check workflows"
              error={impactError}
              onRetry={impact.reload}
            />
          ) : !impact.data ? (
            <Skeleton className="h-28" />
          ) : impact.data.workflows.length === 0 ? (
            <EmptyState title="No workflows use this app" />
          ) : (
            <ul className="divide-y divide-edge">
              {impact.data.workflows.map((workflow) => (
                <li
                  key={workflow.workflowId}
                  className="flex flex-wrap items-center justify-between gap-2 py-3"
                >
                  <span>{workflow.name}</span>
                  <Chip tone={workflow.enabled ? 'good' : 'muted'} icon={null}>
                    {workflow.enabled ? 'On' : 'Off'}
                    {workflow.inDraft && ' · Draft'}
                  </Chip>
                  {workflow.workflowId &&
                    canOpen?.(
                      erpModulePath(
                        'workflow',
                        `canvas/${encodeURIComponent(workflow.workflowId)}`,
                      ),
                    ) !== false && (
                      <ButtonLink
                        to={erpModulePath(
                          'workflow',
                          `canvas/${encodeURIComponent(workflow.workflowId)}`,
                        )}
                        variant="quiet"
                        size="xs"
                      >
                        Open workflow
                      </ButtonLink>
                    )}
                </li>
              ))}
            </ul>
          )}
        </Sheet>
      )}
    </ErpPage>
  );
}
