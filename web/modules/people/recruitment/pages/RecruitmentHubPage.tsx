import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  BriefcaseIcon,
  InboxIcon,
  KanbanSquareIcon,
  MonitorPlayIcon,
  UserPlusIcon,
  UsersRoundIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { formatCount, formatPercent } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { LoadFailed as InlineLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import {
  listInterviewSessions,
  loadApplications,
  loadPostings,
  loadStageCounts,
} from '../lib/data';
import { isLiveSession } from '../lib/interviews';
import { newRecordLink, pageParam, recruitmentPath } from '../lib/links';
import {
  closingSoon,
  hireRate,
  inPipeline,
  perPosting,
  stageFunnel,
  STAGES,
} from '../lib/pipeline';
import {
  LiveInterviewList,
  OpenRoleList,
  PanelBody,
  RecentApplicationList,
  StageFunnel,
} from './RecruitmentHubLists';

const CLOSING_DAYS = 14;
const LIST_SIZE = 8;

const panelLink = cn(chromeText.xs, focusRing, 'font-medium text-[var(--eh-ink)] hover:underline');

/** `/erp/recruitment`: open roles, the pipeline by stage, recent candidates, and live interviews. */
export default function RecruitmentHubPage() {
  const today = localIsoDay();
  const can = useErpCan();
  const canApps = can('job_applications:view');
  const canOpenings = can('job_postings:view');
  const [rawDeadline, setDeadline] = useQueryParam('deadline', '');
  const deadline = rawDeadline === 'passed' || rawDeadline === 'soon' ? rawDeadline : '';
  const [rawStage, setStage] = useQueryParam('stage', '');
  const stage = STAGES.find((s) => s.id === rawStage)?.id;
  const [rawPage, setPage] = useQueryParam('interviewPage', '');
  const page = pageParam(rawPage);
  const counts = useReviewResource(
    canApps ? 'entity:JobApplication:stage-counts' : null,
    loadStageCounts,
  );
  const postings = useReviewResource(
    canApps && canOpenings ? 'entity:JobPosting:recruitment-all' : null,
    loadPostings,
  );
  const recent = useReviewResource(
    canApps ? 'entity:JobApplication:recruitment-recent' : null,
    (signal) => loadApplications(null, signal),
  );
  const sessions = useReviewResource(canApps ? `recruitment:interviews:${page}` : null, (signal) =>
    listInterviewSessions(page, signal),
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
  const shownRoles = useMemo(() => {
    const filtered = open.filter((p) => {
      if (deadline === 'passed') return p.closingDate && p.closingDate < today;
      if (deadline === 'soon')
        return closingIds.has(p.id) && p.closingDate && p.closingDate >= today;
      return true;
    });
    return filtered.sort((a, b) =>
      (a.closingDate ?? '9999').localeCompare(b.closingDate ?? '9999'),
    );
  }, [open, deadline, closingIds, today]);
  const perRole = useMemo(
    () => (recent.data ? perPosting(recent.data.rows) : undefined),
    [recent.data],
  );
  const shownApplications = (recent.data?.rows ?? []).filter(
    (app) => !stage || app.status === stage,
  );
  const live = useMemo(() => (sessions.data?.items ?? []).filter(isLiveSession), [sessions.data]);
  const funnel = useMemo(() => (counts.data ? stageFunnel(counts.data) : []), [counts.data]);
  const rate = counts.data ? hireRate(counts.data) : null;
  const sampled = recent.data && recent.data.total > recent.data.rows.length;
  const stale = [counts, postings, recent, sessions].filter(
    (read) => read.data && (read.error || read.lastError),
  );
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
  if (!canApps)
    return (
      <ErpPage title="Recruitment">
        <p>Application access is required.</p>
      </ErpPage>
    );

  return (
    <ErpPage
      size="default"
      icon={BriefcaseIcon}
      eyebrow="People"
      title="Recruitment"
      description="Open roles, where every candidate is in the pipeline, and interviews running now."
      actions={
        <RefreshButton
          loading={counts.loading || postings.loading || recent.loading || sessions.loading}
          onClick={reload}
          updatedAt={[counts.updatedAt, postings.updatedAt, recent.updatedAt, sessions.updatedAt]}
        />
      }
    >
      <ErpStack>
        {stale.length > 0 && (
          <InlineLoadFailed
            quiet
            what="the latest recruitment data"
            error={stale[0]?.lastError || stale[0]?.error}
            onRetry={() => stale.forEach((read) => read.reload())}
          />
        )}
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
            ) : !canOpenings ? null : postings.error ? (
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
            icon={KanbanSquareIcon}
            title="Pipeline board"
            hint="Move candidates stage to stage"
            meta={counts.data ? formatCount(inPipeline(counts.data)) : undefined}
          />
          <HubLink
            to={recruitmentPath('interviews')}
            icon={MonitorPlayIcon}
            title="Interviews"
            hint="Rooms, notes and recommendations"
            meta={
              sessions.data && page === 1 && !sessions.data.hasMore
                ? formatCount(live.length)
                : undefined
            }
          />
          {canOpenings && (
            <HubLink
              to={recruitmentPath('openings')}
              icon={BriefcaseIcon}
              title="Job openings"
              hint="Roles, salary ranges, closing dates"
              meta={postings.data ? formatCount(open.length) : undefined}
            />
          )}
          <HubLink
            to={recruitmentPath('applications')}
            icon={InboxIcon}
            title="Applications"
            hint="Every candidate, searchable"
            meta={recent.data ? formatCount(recent.data.total) : undefined}
          />
        </ErpGrid>

        <ErpColumns template="minmax(0, 1fr) minmax(0, 2fr)">
          <ErpSection
            title="Pipeline by stage"
            icon={UsersRoundIcon}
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
                    icon={<UsersRoundIcon />}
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

          {canOpenings && (
            <ErpSection
              title="Open roles"
              icon={BriefcaseIcon}
              count={postings.data ? shownRoles.length : undefined}
              description={
                sampled
                  ? `Counts from the newest ${formatCount(recent.data?.rows.length ?? 0)} applications`
                  : undefined
              }
              landmark
              padded
              actions={
                <>
                  <select
                    className={cn(INPUT_CLS, 'w-auto')}
                    aria-label="Closing date"
                    value={deadline}
                    onChange={(event) => setDeadline(event.target.value || null)}
                  >
                    <option value="">All deadlines</option>
                    <option value="soon">Closing within {CLOSING_DAYS} days</option>
                    <option value="passed">Closing date passed</option>
                  </select>
                  <Link to={recruitmentPath('openings')} className={panelLink}>
                    All openings
                  </Link>
                </>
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
                  shownRoles.length === 0 && deadline ? (
                    <EmptyState
                      icon={<BriefcaseIcon />}
                      title="No roles match this deadline"
                      action={
                        <button
                          tabIndex={0}
                          type="button"
                          className={panelLink}
                          onClick={() => setDeadline(null)}
                        >
                          All deadlines
                        </button>
                      }
                    />
                  ) : open.length === 0 ? (
                    <EmptyState
                      icon={<BriefcaseIcon />}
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
                  postings={shownRoles.slice(0, LIST_SIZE)}
                  sampled={Boolean(sampled)}
                  perRole={perRole}
                  closingIds={closingIds}
                  today={today}
                />
              </PanelBody>
            </ErpSection>
          )}
        </ErpColumns>

        <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
          <ErpSection
            title="Latest applications"
            icon={UserPlusIcon}
            count={stage ? shownApplications.length : recent.data?.total}
            description={
              sampled
                ? `Showing matches among the newest ${formatCount(recent.data?.rows.length ?? 0)} applications`
                : undefined
            }
            landmark
            padded
            actions={
              <>
                <select
                  className={cn(INPUT_CLS, 'w-auto')}
                  aria-label="Application stage"
                  value={stage ?? ''}
                  onChange={(event) => setStage(event.target.value || null)}
                >
                  <option value="">All stages</option>
                  {STAGES.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.title}
                    </option>
                  ))}
                </select>
                <Link to={recruitmentPath('applications')} className={panelLink}>
                  All applications
                </Link>
              </>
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
                stage && shownApplications.length === 0 ? (
                  <EmptyState
                    icon={<UserPlusIcon />}
                    title="No recent applications in this stage"
                    action={
                      <button
                        type="button"
                        tabIndex={0}
                        className={panelLink}
                        onClick={() => setStage(null)}
                      >
                        All stages
                      </button>
                    }
                  />
                ) : recent.data?.rows.length === 0 ? (
                  <EmptyState
                    icon={<UserPlusIcon />}
                    title="No applications yet"
                    hint="New candidates appear here."
                    action={addApplication}
                  />
                ) : null
              }
            >
              <RecentApplicationList
                applications={shownApplications.slice(0, LIST_SIZE)}
                postingName={postingName}
              />
            </PanelBody>
          </ErpSection>

          <ErpSection
            title="Interviews running"
            icon={MonitorPlayIcon}
            count={sessions.data ? live.length : undefined}
            description={
              page > 1 || sessions.data?.hasMore ? `Interview page ${formatCount(page)}` : undefined
            }
            actions={
              page > 1 || sessions.data?.hasMore ? (
                <>
                  <button
                    tabIndex={page === 1 || sessions.loading ? -1 : 0}
                    type="button"
                    className={panelLink}
                    disabled={page === 1 || sessions.loading}
                    onClick={() => setPage(page > 2 ? String(page - 1) : null)}
                  >
                    Previous interviews
                  </button>
                  <button
                    tabIndex={!sessions.data?.hasMore || sessions.loading ? -1 : 0}
                    type="button"
                    className={panelLink}
                    disabled={!sessions.data?.hasMore || sessions.loading}
                    onClick={() => setPage(String(page + 1))}
                  >
                    Next interviews
                  </button>
                </>
              ) : undefined
            }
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
                    icon={<MonitorPlayIcon />}
                    title={
                      page > 1 || sessions.data?.hasMore
                        ? 'No live interviews on this page'
                        : 'No live interviews'
                    }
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
              <LiveInterviewList sessions={live} />
            </PanelBody>
          </ErpSection>
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
