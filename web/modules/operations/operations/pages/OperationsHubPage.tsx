import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ClipboardListIcon,
  FileDownIcon,
  InboxIcon,
  ListChecksIcon,
  UploadIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatDateTime } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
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
import {
  ACTIVE_IMPORT,
  FINISHED_IMPORT,
  importPercent,
  isStale,
  recordNumber,
  recordText,
} from '../lib/importMonitor';
import { ChainProgress } from '../components/ChainProgress';
import {
  ImportStatus,
  PanelEmpty,
  PanelLink,
  PanelSkeleton,
  RefreshFailed,
} from '../components/PanelParts';

const INBOX = erpModulePath('operations', 'inbox');
const APPROVALS = erpModulePath('operations', 'approvals');
const IMPORT_WIZARD = erpModulePath('operations', 'import-wizard');
const IMPORT_MONITOR = erpModulePath('operations', 'import-monitor');
const EXPORT = erpModulePath('operations', 'export');

/** `/erp/operations`: what waits for a decision, the latest imports, and the doors to each tool. */
export default function OperationsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const canApprovals = can('approvalworkflow:view');
  const canImports = can('importhistory:view');
  const canExport = can('reports:view');
  const [order, setOrder] = useQueryParam('order', '', { allowed: ['deadline', 'oldest'] });
  const [activity, setActivity] = useQueryParam('imports', '', { allowed: ['running', 'issues'] });
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 60_000);
    return () => window.clearInterval(timer);
  }, []);
  const pendingApprovals = useReviewResource(
    canApprovals
      ? order === 'oldest'
        ? 'operations:hub:pending:oldest'
        : 'operations:hub:pending'
      : null,
    (signal) =>
      listEntities('ApprovalWorkflow', {
        page: 1,
        size: 5,
        sort: order === 'oldest' ? 'created_at' : '-created_at',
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
  const recentImports = useReviewResource(canImports ? 'operations:hub:imports' : null, (signal) =>
    listEntities('ImportHistory', {
      page: 1,
      size: 6,
      sort: '-import_date',
      filter: { status: { $in: [...ACTIVE_IMPORT, ...FINISHED_IMPORT] } },
      fields: [
        'id',
        'file_name',
        'entity_label',
        'status',
        'successful_records',
        'import_date',
        'failed_records',
        'total_records',
        'processed_records',
        'progress_percentage',
        'started_at',
        'updated_at',
      ],
      signal,
    }),
  );
  const pending = (pendingApprovals.data?.items ?? []).map((item) => {
    const progress = readChainProgress(item, now);
    const date = Date.parse(progress.stages[progress.current]?.dueAt ?? '');
    return { item, progress, due: Number.isFinite(date) ? date : Infinity };
  });
  if (order === 'deadline') pending.sort((a, b) => a.due - b.due);
  const imports = (recentImports.data?.items ?? []).filter((item) => {
    const status = recordText(item, 'status');
    if (activity === 'running') return (ACTIVE_IMPORT as readonly string[]).includes(status);
    if (activity === 'issues')
      return (
        status === 'failed' ||
        status === 'partial' ||
        recordNumber(item, 'failed_records') > 0 ||
        isStale(item, now.getTime())
      );
    return true;
  });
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
      description={
        order === 'oldest'
          ? 'The oldest requests first.'
          : order === 'deadline'
            ? 'Deadlines among the newest requests.'
            : 'The newest requests and where each stands in its chain.'
      }
      landmark
      actions={
        <>
          <select
            className={cn(INPUT_CLS, 'w-auto')}
            aria-label="Order requests"
            value={order}
            onChange={(event) => {
              const value = event.target.value;
              setOrder(value === 'oldest' || value === 'deadline' ? value : null);
            }}
          >
            <option value="">Newest</option>
            <option value="oldest">Oldest</option>
            <option value="deadline">Deadline</option>
          </select>
          <PanelLink to={INBOX}>Open the inbox</PanelLink>
        </>
      }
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
          {pending.map(({ item, progress }) => (
            <li
              key={String(item.id)}
              className="flex flex-col gap-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2"
            >
              <Link
                to={`${APPROVALS}?record=${encodeURIComponent(String(item.id))}`}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'truncate font-medium text-ink hover:underline',
                )}
              >
                {requestLabel(recordText(item, 'entity_type'))}
                {referenceOf(item) && (
                  <span className="font-normal text-ink2">{` · ${referenceOf(item)}`}</span>
                )}
              </Link>
              <ChainProgress progress={progress} now={now} compact />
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
      actions={
        <>
          <select
            className={cn(INPUT_CLS, 'w-auto')}
            aria-label="Latest import status"
            value={activity}
            onChange={(event) => {
              const value = event.target.value;
              setActivity(value === 'running' || value === 'issues' ? value : null);
            }}
          >
            <option value="">All recent</option>
            <option value="running">In progress</option>
            <option value="issues">Needs attention</option>
          </select>
          <PanelLink to={IMPORT_MONITOR}>Import monitor</PanelLink>
        </>
      }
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
      ) : imports.length === 0 && activity ? (
        <PanelEmpty>No matching imports among the latest files.</PanelEmpty>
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
              <Link
                className={cn(focusRing, 'min-w-0 hover:underline')}
                to={`${IMPORT_MONITOR}?import=${encodeURIComponent(String(item.id))}`}
              >
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {recordText(item, 'file_name') || 'File'}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {[
                    recordText(item, 'entity_label'),
                    `${countOf(recordNumber(item, 'successful_records'), 'row')} in`,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                  {recordNumber(item, 'failed_records') > 0 &&
                    ` · ${countOf(recordNumber(item, 'failed_records'), 'row')} left out`}
                  {formatDateTime(item['import_date']) ? ' · ' : null}
                  <Timestamp value={item['import_date']} show="relative" />
                </span>
              </Link>
              <span className={cn(chromeText.xs, 'shrink-0')}>
                <ImportStatus record={item} />
                {recordText(item, 'status') === 'in_progress' && (
                  <span className="block text-ink3">
                    {importPercent(item)}%{isStale(item, now.getTime()) && ' · Check progress'}
                  </span>
                )}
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
          {canApprovals && (
            <ButtonLink to={INBOX} variant="ghost" icon={<InboxIcon className="size-3.5" />}>
              Approvals inbox
            </ButtonLink>
          )}
          {canImports && (
            <ButtonLink
              to={IMPORT_WIZARD}
              variant="primary"
              icon={<UploadIcon className="size-3.5" />}
            >
              Import a file
            </ButtonLink>
          )}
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
              ...(canImports
                ? [
                    { id: 'import', label: 'Import wizard', icon: UploadIcon, to: IMPORT_WIZARD },
                    {
                      id: 'monitor',
                      label: 'Import monitor',
                      icon: ListChecksIcon,
                      to: IMPORT_MONITOR,
                    },
                  ]
                : []),
              ...(canExport
                ? [{ id: 'export', label: 'Export data', icon: FileDownIcon, to: EXPORT }]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        <KpiRow label="Operations at a glance">
          {canApprovals &&
            (pendingApprovals.data || pendingApprovals.error ? (
              <StatTile
                label="Waiting for a decision"
                value={pendingApprovals.data ? formatCount(pendingApprovals.data.total) : '—'}
                icon={InboxIcon}
                tone={(pendingApprovals.data?.total ?? 0) > 0 ? 'warn' : 'neutral'}
                to={INBOX}
              />
            ) : (
              <StatTileSkeleton />
            ))}
          {canImports &&
            (recentImports.data || recentImports.error ? (
              <StatTile
                label="Imports"
                value={recentImports.data ? formatCount(recentImports.data.total) : '—'}
                icon={ListChecksIcon}
                hint="Files brought in so far"
                to={IMPORT_MONITOR}
              />
            ) : (
              <StatTileSkeleton />
            ))}
          {canExport && (
            <StatTile
              label="Export"
              value="CSV · JSON"
              icon={FileDownIcon}
              hint="Any list, filtered"
              to={EXPORT}
            />
          )}
        </KpiRow>

        <OverviewLinks label="Operations tools">
          {canApprovals && (
            <HubLink
              icon={InboxIcon}
              title="Approvals inbox"
              hint="Decide leave, purchase orders, expenses and payroll runs."
              to={INBOX}
            />
          )}

          {canImports && (
            <HubLink
              icon={UploadIcon}
              title="Import wizard"
              hint="Bring a spreadsheet in, column by column."
              to={IMPORT_WIZARD}
            />
          )}

          {canExport && (
            <HubLink
              icon={FileDownIcon}
              title="Export data"
              hint="Download any list as CSV or JSON."
              to={EXPORT}
            />
          )}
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
