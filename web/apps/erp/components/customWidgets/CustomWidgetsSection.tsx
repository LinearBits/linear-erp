import { useMemo } from 'react';
import { LayoutGridIcon, SlidersHorizontalIcon } from 'lucide-react';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as LoadFailedRow } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpSession } from '@erp/hooks/useErpSession';
import {
  DEFAULT_DASHBOARD_PERIOD,
  designerPath,
  isNavigationWidgetType,
  queryRemoteWidgetsBatch,
  resolveRemoteDashboard,
  type DashboardPeriod,
  type RemoteWidgetBatchItem,
  type RemoteWidgetBatchResult,
  type WidgetInstanceRecord,
} from '@erp/kit/customWidgets';
import { batchErrorOwner, mapCustomWidgetSpan } from '@erp/kit/customWidgetData';
import { CustomWidgetCard } from './CustomWidgetCard';
import { WidgetBoardGrid, WidgetBoundary } from './WidgetFrame';

const BATCH_CHUNK_SIZE = 32;

/** Queries every data-backed widget in batches; each result is keyed by its widget id. */
async function loadWidgetResults(
  widgets: readonly WidgetInstanceRecord[],
  scope: { readonly tenantId: string; readonly companyId: string | undefined },
  period: DashboardPeriod,
  signal: AbortSignal,
): Promise<Readonly<Record<string, RemoteWidgetBatchResult>>> {
  const company = scope.companyId ? { company_id: scope.companyId } : {};
  const resultsById: Record<string, RemoteWidgetBatchResult> = {};
  for (let i = 0; i < widgets.length; i += BATCH_CHUNK_SIZE) {
    const chunk = widgets.slice(i, i + BATCH_CHUNK_SIZE);
    const items: RemoteWidgetBatchItem[] = chunk.map((w) => {
      const itemPeriod =
        typeof w.config['period'] === 'string' && w.config['period'].trim()
          ? w.config['period'].trim()
          : period;
      return {
        tenant_id: scope.tenantId,
        ...company,
        widget_type_key: w.widget_type_key,
        config: { ...w.config, period: itemPeriod },
        period: itemPeriod,
      };
    });
    const chunkResults = await queryRemoteWidgetsBatch(
      { tenant_id: scope.tenantId, ...company, widgets: items },
      signal,
    );
    chunk.forEach((widget, idx) => {
      resultsById[widget.id] = chunkResults[idx] ?? { data: null };
    });
  }
  return resultsById;
}

/** Resolves and renders workspace-configured custom widgets for any dashboard surface. */
export function CustomWidgetsSection({
  dashboardKey = 'main',
  period = DEFAULT_DASHBOARD_PERIOD,
  currency,
}: {
  readonly dashboardKey?: string | undefined;
  readonly period?: DashboardPeriod | undefined;
  readonly currency: string | undefined;
}) {
  const session = useErpSession();
  const can = useErpCan();
  const canViewDashboard = can('dashboard:view');
  const canConfigure = can('settings:configure');
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const companyId = useErpCompanyId();

  const resolvedRes = useErpResource(
    tenantId && canViewDashboard
      ? `dashboard:custom:resolved:${tenantId}:${companyId ?? ''}:${dashboardKey}`
      : null,
    (signal) =>
      resolveRemoteDashboard(
        {
          tenant_id: tenantId,
          ...(companyId ? { company_id: companyId } : {}),
          dashboard_key: dashboardKey,
        },
        signal,
      ),
  );

  const instances = useMemo(() => resolvedRes.data ?? [], [resolvedRes.data]);
  const queryInstances = useMemo(
    () => instances.filter((w) => !isNavigationWidgetType(w.widget_type_key)),
    [instances],
  );
  const queryKey = queryInstances.map((w) => w.id).join(',');

  const batchRes = useErpResource<Readonly<Record<string, RemoteWidgetBatchResult>>>(
    tenantId && canViewDashboard && queryInstances.length > 0
      ? `dashboard:custom:data:${tenantId}:${companyId ?? ''}:${dashboardKey}:${period}:${queryKey}`
      : null,
    (signal) => loadWidgetResults(queryInstances, { tenantId, companyId }, period, signal),
  );

  const errorOwner = batchErrorOwner(queryInstances, batchRes.data, batchRes.error);

  // Most workspaces have none, so the section waits for the answer rather than flashing in and out.
  if (!tenantId || !canViewDashboard || (instances.length === 0 && !resolvedRes.error)) return null;

  return (
    <ErpSection
      id="custom-widgets"
      title="Custom widgets"
      icon={LayoutGridIcon}
      count={instances.length > 0 ? instances.length : undefined}
      description="Widgets your workspace set up in the dashboard designer."
      padded
      landmark
      resetKeys={[dashboardKey, period]}
      actions={
        <>
          <RefreshButton
            loading={resolvedRes.loading || batchRes.loading}
            onClick={() => {
              resolvedRes.reload();
              batchRes.reload();
            }}
            updatedAt={
              queryInstances.length > 0
                ? [resolvedRes.updatedAt, batchRes.updatedAt]
                : resolvedRes.updatedAt
            }
          />
          {canConfigure && (
            <ButtonLink
              to={designerPath(dashboardKey)}
              icon={<SlidersHorizontalIcon aria-hidden="true" className="size-3.5" />}
            >
              Designer
            </ButtonLink>
          )}
        </>
      }
    >
      <ErpStack tight>
        {resolvedRes.error &&
          (instances.length > 0 ? (
            <LoadFailedRow
              quiet
              what="the latest custom widgets"
              error={resolvedRes.error}
              onRetry={resolvedRes.reload}
            />
          ) : (
            <LoadFailed
              title="Could not load custom widgets"
              error={resolvedRes.error}
              onRetry={resolvedRes.reload}
              bare
            />
          ))}
        {batchRes.error && batchRes.data !== undefined && errorOwner === undefined && (
          <LoadFailedRow
            quiet
            what="the latest widget figures"
            error={batchRes.error}
            onRetry={batchRes.reload}
          />
        )}
        {instances.length > 0 && (
          <WidgetBoardGrid>
            {instances.map((widget) => {
              const result = batchRes.data?.[widget.id];
              return (
                <WidgetBoundary
                  key={widget.id}
                  title={widget.title}
                  span={mapCustomWidgetSpan(widget.default_size ?? 'md', widget.widget_type_key)}
                  resetKeys={[widget, result]}
                >
                  <CustomWidgetCard
                    widget={widget}
                    result={result}
                    loading={batchRes.loading}
                    error={batchRes.error}
                    quietError={widget.id !== errorOwner}
                    onRetry={batchRes.reload}
                    period={period}
                    currency={currency}
                  />
                </WidgetBoundary>
              );
            })}
          </WidgetBoardGrid>
        )}
      </ErpStack>
    </ErpSection>
  );
}
