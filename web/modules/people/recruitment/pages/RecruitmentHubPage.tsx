import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  Briefcase,
  ExternalLink,
  Inbox,
  KanbanSquare,
  MonitorPlay,
  ScanText,
  UserPlus,
  UsersRound,
} from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { jobsLink } from '@/lib/navigation/jobsRoute';
import { localIsoDay } from '@erp/kit/days';
import { formatCount, formatPercent } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { LoadFailed as InlineLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import { listInterviewSessions, loadApplications, loadPostings, loadStageCounts } from '../data';
import { isLiveSession } from '../lib/interviews';
import { newRecordLink, recruitmentPath } from '../lib/links';
import { closingSoon, hireRate, inPipeline, perPosting, stageFunnel } from '../lib/pipeline';
import { AppLink } from '../ui/AppLink';
import {
  LiveInterviewList,
  OpenRoleList,
  PanelBody,
  RecentApplicationList,
  StageFunnel,
} from './RecruitmentHubLists';

const CLOSING_DAYS = 14;
const LIST_SIZE = 8;
const LIVE_LIST_SIZE = 6;

const headerLink = cn(
  chromeText.xs,
  focusRing,
  'inline-flex min-h-8 items-center gap-1.5 rounded-[var(--radius)] border border-edge px-2.5 py-1.5 font-medium text-ink2 hover:bg-panel2 hover:text-ink',
);

const panelLink = cn(chromeText.xs, focusRing, 'font-medium text-[var(--eh-ink)] hover:underline');

/** `/erp/recruitment`: open roles, the pipeline by stage, recent candidates, and live interviews. */
export default function RecruitmentHubPage() {
  const today = localIsoDay();
  const can = useErpCan();
  const canApps = can('job_applications:view');
  const counts = useErpResource(
    canApps ? 'entity:JobApplication:stage-counts' : null,
    loadStageCounts,
  );
  const postings = useErpResource('entity:JobPosting:recruitment-all', loadPostings);
  const recent = useErpResource(
    canApps ? 'entity:JobApplication:recruitment-recent' : null,
    (signal) => loadApplications(null, signal),
  );
  const sessions = useErpResource('recruitment:interviews:1', (signal) =>
    listInterviewSessions(1, signal),
  );

  const { open, drafts, postingName } = useMemo(() => {
    const all = postings.data ?? [];
    return {
      open: all.filter((p) => p.status === 'active'),
      drafts: all.filter((p) => p.status === 'draft').length,
      postingName: new Map(all.map((p) => [p.id, p.name])),
    };
  }, [postings.data]);
  const closingIds = useMemo(
    () => new Set(closingSoon(postings.data ?? [], today, CLOSING_DAYS).map((p) => p.id)),
    [postings.data, today],
  );
  const perRole = useMemo(() => perPosting(recent.data?.rows ?? []), [recent.data]);
  const live = useMemo(() => (sessions.data?.items ?? []).filter(isLiveSession), [sessions.data]);
  const funnel = useMemo(() => (counts.data ? stageFunnel(counts.data) : []), [counts.data]);
  const rate = counts.data ? hireRate(counts.data) : null;
  const sampled = recent.data && recent.data.total > recent.data.rows.length;
  const canAddApplication = can('job_applications:create');
  const addApplication = canAddApplication ? (
    <Link to={newRecordLink('applications')} className={cn(panelLink, chromeText.sm)}>
      Add an application
    </Link>
  ) : undefined;

  const reload = () => {
    counts.reload();
    postings.reload();
    recent.reload();
    sessions.reload();
  };

  return (
    <ErpPage
      icon={Briefcase}
      eyebrow="People"
      title="Recruitment"
      description="Open roles, where every candidate is in the pipeline, and interviews running now."
      actions={
        <>
          <AppLink href={jobsLink('resumeParser')} className={headerLink}>
            <ScanText aria-hidden="true" className="size-3.5" />
            Parse résumé
          </AppLink>
          <AppLink href={jobsLink('employer')} className={headerLink}>
            Employer Hiring
            <ExternalLink aria-hidden="true" className="size-3" />
          </AppLink>
          <RefreshButton
            loading={counts.loading || postings.loading || recent.loading || sessions.loading}
            onClick={reload}
            updatedAt={[counts.updatedAt, postings.updatedAt, recent.updatedAt, sessions.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {counts.error && !counts.data ? (
          <InlineLoadFailed what="the pipeline" error={counts.error} onRetry={counts.reload} />
        ) : !counts.data && !postings.data ? (
          <KpiStripSkeleton count={6} />
        ) : (
          <KpiRow label="Recruitment at a glance" busy={counts.loading || postings.loading}>
            {postings.data ? (
              <StatTile
                label="Open roles"
                value={formatCount(open.length)}
                hint={drafts > 0 ? `${formatCount(drafts)} in draft` : 'Taking applications'}
              />
            ) : postings.error ? (
              <StatTile label="Open roles" value="—" hint="Openings could not load" />
            ) : (
              <StatTileSkeleton />
            )}
            {counts.data ? (
              <>
                <StatTile
                  label="In the pipeline"
                  value={formatCount(inPipeline(counts.data))}
                  hint="Applied to offer"
                />
                <StatTile
                  label="Interviewing"
                  value={formatCount(counts.data.interview)}
                  hint={`${formatCount(counts.data.screening)} in screening`}
                />
                <StatTile
                  label="Offers out"
                  value={formatCount(counts.data.offer)}
                  hint="Waiting on the candidate"
                  tone={counts.data.offer > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Hired"
                  value={formatCount(counts.data.hired)}
                  hint="All time"
                  tone="good"
                />
                <StatTile
                  label="Hire rate"
                  value={rate === null ? '—' : formatPercent(rate * 100, 0)}
                  hint="Of decided applications"
                />
              </>
            ) : (
              [0, 1, 2, 3, 4].map((n) => <StatTileSkeleton key={n} />)
            )}
          </KpiRow>
        )}

        <ErpGrid as="nav" label="Recruitment screens" min="14rem" fit>
          <HubLink
            to={recruitmentPath('pipeline')}
            icon={KanbanSquare}
            title="Pipeline board"
            hint="Move candidates stage to stage"
            meta={counts.data ? formatCount(inPipeline(counts.data)) : undefined}
          />
          <HubLink
            to={recruitmentPath('interviews')}
            icon={MonitorPlay}
            title="Interviews"
            hint="Rooms, notes and recommendations"
            meta={sessions.data ? formatCount(live.length) : undefined}
          />
          <HubLink
            to={recruitmentPath('openings')}
            icon={Briefcase}
            title="Job openings"
            hint="Roles, salary ranges, closing dates"
            meta={postings.data ? formatCount(open.length) : undefined}
          />
          <HubLink
            to={recruitmentPath('applications')}
            icon={Inbox}
            title="Applications"
            hint="Every candidate, searchable"
            meta={recent.data ? formatCount(recent.data.total) : undefined}
          />
        </ErpGrid>

        <ErpColumns template="minmax(0, 1fr) minmax(0, 2fr)">
          <ErpSection
            title="Pipeline by stage"
            icon={UsersRound}
            description="Each stage with its share of the stage before"
            landmark
            padded
          >
            <PanelBody
              failed={
                counts.error && !counts.data ? (
                  <LoadFailed title="Stage counts could not load" error={counts.error} bare quiet />
                ) : null
              }
              ready={counts.data !== undefined}
              empty={
                funnel.every((step) => step.count === 0) ? (
                  <EmptyState
                    icon={<UsersRound />}
                    title="No candidates yet"
                    hint="Applications appear here by stage."
                    action={addApplication}
                  />
                ) : null
              }
            >
              <StageFunnel steps={funnel} />
            </PanelBody>
          </ErpSection>

          <ErpSection
            title="Open roles"
            icon={Briefcase}
            count={postings.data ? open.length : undefined}
            description={sampled ? 'Counts from the newest 200 applications' : undefined}
            landmark
            padded
            actions={
              <Link to={recruitmentPath('openings')} className={panelLink}>
                All openings
              </Link>
            }
          >
            <PanelBody
              failed={
                postings.error && !postings.data ? (
                  <LoadFailed
                    title="Openings could not load"
                    error={postings.error}
                    onRetry={postings.reload}
                    bare
                  />
                ) : null
              }
              ready={postings.data !== undefined}
              empty={
                open.length === 0 ? (
                  <EmptyState
                    icon={<Briefcase />}
                    title="No open roles"
                    hint="Open a job opening to start taking applications."
                    action={
                      can('job_postings:create') ? (
                        <Link
                          to={recruitmentPath('openings')}
                          className={cn(panelLink, chromeText.sm)}
                        >
                          Go to job openings
                        </Link>
                      ) : undefined
                    }
                  />
                ) : null
              }
            >
              <OpenRoleList
                postings={open.slice(0, LIST_SIZE)}
                perRole={perRole}
                closingIds={closingIds}
                today={today}
              />
            </PanelBody>
          </ErpSection>
        </ErpColumns>

        <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
          <ErpSection
            title="Latest applications"
            icon={UserPlus}
            count={recent.data?.total}
            landmark
            padded
            actions={
              <Link to={recruitmentPath('applications')} className={panelLink}>
                All applications
              </Link>
            }
          >
            <PanelBody
              failed={
                recent.error && !recent.data ? (
                  <LoadFailed
                    title="Applications could not load"
                    error={recent.error}
                    onRetry={recent.reload}
                    bare
                  />
                ) : null
              }
              ready={recent.data !== undefined}
              empty={
                recent.data?.rows.length === 0 ? (
                  <EmptyState
                    icon={<UserPlus />}
                    title="No applications yet"
                    hint="New candidates appear here."
                    action={addApplication}
                  />
                ) : null
              }
            >
              <RecentApplicationList
                applications={(recent.data?.rows ?? []).slice(0, LIST_SIZE)}
                postingName={postingName}
              />
            </PanelBody>
          </ErpSection>

          <ErpSection
            title="Interviews running"
            icon={MonitorPlay}
            count={sessions.data ? live.length : undefined}
            landmark
            padded
          >
            <PanelBody
              failed={
                sessions.error && !sessions.data ? (
                  <LoadFailed
                    title="Interviews could not load"
                    error={sessions.error}
                    onRetry={sessions.reload}
                    bare
                  />
                ) : null
              }
              ready={sessions.data !== undefined}
              empty={
                live.length === 0 ? (
                  <EmptyState
                    icon={<MonitorPlay />}
                    title="No live interviews"
                    hint="Open rooms show up here."
                    action={
                      <Link
                        to={recruitmentPath('interviews')}
                        className={cn(panelLink, chromeText.sm)}
                      >
                        Go to interviews
                      </Link>
                    }
                  />
                ) : null
              }
            >
              <LiveInterviewList sessions={live.slice(0, LIVE_LIST_SIZE)} />
            </PanelBody>
          </ErpSection>
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
