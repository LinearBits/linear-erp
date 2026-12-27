import { useMemo } from 'react';
import {
  ClipboardListIcon,
  FileDownIcon,
  InboxIcon,
  ListChecksIcon,
  UploadIcon,
} from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatDateTime } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import { OverviewLinks } from '@erp/components/OverviewLinks';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { readChainProgress, requestLabel } from '../lib/approvalChain';
import { referenceOf } from '../lib/approvalInbox';
import { ACTIVE_IMPORT, FINISHED_IMPORT, recordNumber, recordText } from '../lib/importMonitor';
import { ChainProgress } from '../components/ChainProgress';
import {
  ImportStatus,
  PanelEmpty,
  PanelLink,
  PanelSkeleton,
  RefreshFailed,
} from '../components/PanelParts';

const INBOX = erpModulePath('operations', 'inbox');
const IMPORT_WIZARD = erpModulePath('operations', 'import-wizard');
const IMPORT_MONITOR = erpModulePath('operations', 'import-monitor');
const EXPORT = erpModulePath('operations', 'export');

/** `/erp/operations`: what waits for a decision, the latest imports, and the doors to each tool. */
export default function OperationsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const canApprovals = can('approvalworkflow:view');
  const canImports = can('importhistory:view');
  const now = useMemo(() => new Date(), []);
  const pendingApprovals = useErpResource(
    canApprovals ? 'operations:hub:pending' : null,
    (signal) =>
      listEntities('ApprovalWorkflow', {
        page: 1,
        size: 5,
        sort: '-created_at',
        filter: { status: 'pending' },
        fields: [
          'id',
          'entity_type',
          'entity_id',
          'status',
          'chain',
          'approvals',
          'current_level',
          'required_approvers',
          'raw_payload',
          'created_at',
        ],
        signal,
      }),
  );
  const recentImports = useErpResource(canImports ? 'operations:hub:imports' : null, (signal) =>
    listEntities('ImportHistory', {
      page: 1,
      size: 6,
      sort: '-import_date',
      filter: { status: { $in: [...ACTIVE_IMPORT, ...FINISHED_IMPORT] } },
      fields: ['id', 'file_name', 'entity_label', 'status', 'successful_records', 'import_date'],
      signal,
    }),
  );
  const pending = pendingApprovals.data?.items ?? [];
  const imports = recentImports.data?.items ?? [];
  const reads = [canApprovals && pendingApprovals, canImports && recentImports].filter(
    (read) => read !== false,
  );
  const reloadAll = () => {
    for (const read of reads) read.reload();
  };

  const approvalsPanel = canApprovals ? (
    <ErpSection
      title="Waiting for a decision"
      icon={InboxIcon}
      count={pendingApprovals.data?.total}
      description="The newest requests and where each stands in its chain."
      landmark
      actions={<PanelLink to={INBOX}>Open the inbox</PanelLink>}
    >
      <RefreshFailed
        what="the requests"
        error={pendingApprovals.data ? pendingApprovals.lastError : null}
        onRetry={pendingApprovals.reload}
        className="m-[var(--erp-panel-pad,0.75rem)]"
      />
      {pendingApprovals.error && !pendingApprovals.data ? (
        <LoadFailed
          title="The requests could not load"
          error={pendingApprovals.error}
          onRetry={pendingApprovals.reload}
          bare
        />
      ) : !pendingApprovals.data ? (
        <PanelSkeleton label="Loading requests" />
      ) : pending.length === 0 ? (
        <PanelEmpty>
          {'Nothing is waiting for a decision. '}
          <PanelLink to={`${INBOX}?box=decided`}>See decided requests</PanelLink>
        </PanelEmpty>
      ) : (
        <ul aria-label="Newest requests" className="divide-y divide-edge">
          {pending.map((item) => (
            <li
              key={String(item.id)}
              className="flex flex-col gap-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2"
            >
              <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                {requestLabel(recordText(item, 'entity_type'))}
                {referenceOf(item) && (
                  <span className="font-normal text-ink2">{` · ${referenceOf(item)}`}</span>
                )}
              </span>
              <ChainProgress progress={readChainProgress(item, now)} now={now} compact />
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  ) : null;
  const importsPanel = canImports ? (
    <ErpSection
      title="Latest imports"
      icon={ListChecksIcon}
      description="The files brought in most recently and how many rows went in."
      landmark
      actions={<PanelLink to={IMPORT_MONITOR}>Import monitor</PanelLink>}
    >
      <RefreshFailed
        what="the imports"
        error={recentImports.data ? recentImports.lastError : null}
        onRetry={recentImports.reload}
        className="m-[var(--erp-panel-pad,0.75rem)]"
      />
      {recentImports.error && !recentImports.data ? (
        <LoadFailed
          title="The imports could not load"
          error={recentImports.error}
          onRetry={recentImports.reload}
          bare
        />
      ) : !recentImports.data ? (
        <PanelSkeleton label="Loading imports" />
      ) : imports.length === 0 ? (
        <PanelEmpty>
          {'No imports yet. '}
          <PanelLink to={IMPORT_WIZARD}>Bring in a spreadsheet</PanelLink>
        </PanelEmpty>
      ) : (
        <ul aria-label="Imported files" className="divide-y divide-edge">
          {imports.map((item) => (
            <li
              key={String(item.id)}
              className="flex items-center justify-between gap-2 px-[var(--erp-panel-pad,0.75rem)] py-2"
            >
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {recordText(item, 'file_name') || 'File'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {`${recordText(item, 'entity_label')} · ${countOf(recordNumber(item, 'successful_records'), 'row')} in`}
                  {formatDateTime(item['import_date']) ? ' · ' : null}
                  <Timestamp value={item['import_date']} show="relative" />
                </span>
              </span>
              <span className={cn(chromeText.xs, 'shrink-0')}>
                <ImportStatus record={item} />
              </span>
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  ) : null;

  return (
    <ErpPage
      size="default"
      icon={ClipboardListIcon}
      eyebrow="Operations"
      title="Operations"
      description="Approvals waiting for a decision, spreadsheet imports, and data exports."
      actions={
        <>
          {reads.length > 0 && (
            <RefreshButton
              loading={reads.some((read) => read.loading)}
              onClick={reloadAll}
              updatedAt={reads.map((read) => read.updatedAt)}
            />
          )}
          <ButtonLink to={INBOX} variant="ghost" icon={<InboxIcon className="size-3.5" />}>
            Approvals inbox
          </ButtonLink>
          <ButtonLink
            to={IMPORT_WIZARD}
            variant="primary"
            icon={<UploadIcon className="size-3.5" />}
          >
            Import a file
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Operations quick actions"
          actions={
            [
              ...(canApprovals
                ? [
                    {
                      id: 'inbox',
                      label: 'Approvals inbox',
                      icon: InboxIcon,
                      to: INBOX,
                      primary: true,
                    },
                  ]
                : []),
              { id: 'import', label: 'Import wizard', icon: UploadIcon, to: IMPORT_WIZARD },
              ...(canImports
                ? [
                    {
                      id: 'monitor',
                      label: 'Import monitor',
                      icon: ListChecksIcon,
                      to: IMPORT_MONITOR,
                    },
                  ]
                : []),
              { id: 'export', label: 'Export data', icon: FileDownIcon, to: EXPORT },
            ] satisfies StudioQuickAction[]
          }
        />
        <KpiRow label="Operations at a glance">
          {!canApprovals || pendingApprovals.data || pendingApprovals.error ? (
            <StatTile
              label="Waiting for a decision"
              value={pendingApprovals.data ? formatCount(pendingApprovals.data.total) : '—'}
              icon={InboxIcon}
              tone={(pendingApprovals.data?.total ?? 0) > 0 ? 'warn' : 'neutral'}
              to={INBOX}
            />
          ) : (
            <StatTileSkeleton />
          )}
          {!canImports || recentImports.data || recentImports.error ? (
            <StatTile
              label="Imports"
              value={recentImports.data ? formatCount(recentImports.data.total) : '—'}
              icon={ListChecksIcon}
              hint="Files brought in so far"
              to={IMPORT_MONITOR}
            />
          ) : (
            <StatTileSkeleton />
          )}
          <StatTile
            label="Export"
            value="CSV · JSON"
            icon={FileDownIcon}
            hint="Any list, filtered"
            to={EXPORT}
          />
        </KpiRow>

        <OverviewLinks label="Operations tools">
          <HubLink
            icon={InboxIcon}
            title="Approvals inbox"
            hint="Decide leave, purchase orders, expenses and payroll runs."
            to={INBOX}
          />

          <HubLink
            icon={UploadIcon}
            title="Import wizard"
            hint="Bring a spreadsheet in, column by column."
            to={IMPORT_WIZARD}
          />

          <HubLink
            icon={FileDownIcon}
            title="Export data"
            hint="Download any list as CSV or JSON."
            to={EXPORT}
          />
        </OverviewLinks>

        {approvalsPanel && importsPanel ? (
          <ErpColumns>
            {approvalsPanel}
            {importsPanel}
          </ErpColumns>
        ) : (
          (approvalsPanel ?? importsPanel)
        )}

        <CustomWidgetsSection dashboardKey="operations" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
