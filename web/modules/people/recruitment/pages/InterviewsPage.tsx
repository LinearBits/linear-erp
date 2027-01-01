import { useId, useMemo, useState } from 'react';
import { CalendarDaysIcon, ListIcon, MonitorPlayIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyStatePresentational, useToast } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { useListCursor } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import {
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed, SearchField, noMatchesEmpty } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { listInterviewSessions, type InterviewSession } from '../lib/data';
import { guestLinkActive, interviewStats, isLiveSession, localDayOf } from '../lib/interviews';
import { errorText, pageParam } from '../lib/links';
import { toApplication, type Application } from '../lib/pipeline';
import { sessionsByDay } from '../lib/scorecard';
import { InterviewDayList } from './InterviewDayList';
import { InterviewDetail } from './InterviewDetail';
import { InterviewTable } from './InterviewTable';
import { NewInterviewForm } from './NewInterviewForm';

type View = 'list' | 'days';
const VIEW_MODES: readonly View[] = ['list', 'days'];
const FILTERS = ['', 'guest', 'review'] as const;
type Filter = (typeof FILTERS)[number];
const VIEWS: readonly ViewToggleOption<View>[] = [
  { value: 'list', label: 'List', icon: ListIcon },
  { value: 'days', label: 'By day', icon: CalendarDaysIcon },
];

/**
 * `/erp/recruitment/interviews` (linear-erp `InterviewSessions`): interview
 * rooms, each optionally tied to a candidate's application. Create a room,
 * switch its guest link, and end or reopen it.
 */
export default function InterviewsPage() {
  const can = useErpCan();
  const toast = useToast();
  const formId = useId();
  const [pageText, setPageText] = useQueryParam('page', '');
  const [urlView, setUrlView] = useQueryParam<View | ''>('view', '', { allowed: VIEW_MODES });
  const [sessionId, setSessionId] = useQueryParam('session', '');
  const [query, setQuery] = useQueryText('q');
  const [filter, setFilter] = useQueryParam<Filter>('show', '', { allowed: FILTERS });
  const page = pageParam(pageText);
  const [creating, setCreating] = useState(false);
  const [busy, setBusy] = useState(false);
  const [newEdited, setNewEdited] = useState(false);
  const [working, setWorking] = useState<string | null>(null);
  const [scoreDirty, setScoreDirty] = useState(false);
  const leaveDetail = useUnsavedChanges(scoreDirty, {
    body: 'Your scorecard changes have not been saved.',
  });
  const [savedView, setSavedView] = useViewMode<View>(VIEW_MODES, 'list');
  const [liveOnly, setLiveOnly] = useScreenPref<boolean>('liveOnly', false);
  const [showScores, setShowScores] = useScreenPref<boolean>('scoreColumns', false);
  const canCreate = can('job_applications:create');
  const canEdit = can('job_applications:update');

  const sessions = useErpResource(`recruitment:interviews:${page}`, (signal) =>
    listInterviewSessions(page, signal),
  );
  const items = useMemo(() => sessions.data?.items ?? [], [sessions.data]);
  const appIds = useMemo(
    () => [...new Set(items.map((s) => s.jobApplicationId).filter(Boolean))].sort(),
    [items],
  );
  const linked = useErpResource(
    appIds.length ? `entity:JobApplication:interview-links:${appIds.join(',')}` : null,
    async (signal) =>
      new Map(
        (await fetchEntitiesById('JobApplication', appIds, signal))
          .map(toApplication)
          .filter((a): a is Application => a !== null)
          .map((a) => [a.id, a]),
      ),
  );
  // A shared link's `?view=` wins; otherwise the viewer's remembered choice.
  const view: View = urlView || savedView;
  const selectedId = sessionId || null;
  const selected = selectedId ? items.find((s) => s.id === selectedId) : undefined;
  const now = Date.now();
  const stats = interviewStats(items, now);
  const search = query.trim().toLocaleLowerCase();
  const shown = items.filter((session) => {
    if (filter !== 'review' && liveOnly && !isLiveSession(session)) return false;
    if (filter === 'guest' && !guestLinkActive(session, now)) return false;
    if (filter === 'review' && (session.status !== 'ended' || session.recommendation)) return false;
    const candidate = linked.data?.get(session.jobApplicationId)?.candidate;
    return (
      !search ||
      session.title.toLocaleLowerCase().includes(search) ||
      candidate?.toLocaleLowerCase().includes(search)
    );
  });
  const days = sessionsByDay(shown, localDayOf);

  const openSession = (id: string | null) => setSessionId(id);
  const setPage = (next: number) => setPageText(next > 1 ? String(next) : null, { push: true });
  const changeView = (next: View) => {
    setSavedView(next);
    setUrlView(next === 'list' ? null : next, { push: true });
  };
  const cursor = useListCursor(shown, (s) => s.id, {
    onOpen: (s) => openSession(s.id),
    enabled: view === 'list',
  });

  const act = async (
    session: InterviewSession,
    action: 'link' | 'status',
    work: () => Promise<unknown>,
    done: string,
  ) => {
    setWorking(`${session.id}:${action}`);
    try {
      await work();
      invalidateErpResources('recruitment:interviews:');
      toast.push(done, 'success');
    } catch (err) {
      toast.push(errorText(err, 'That did not save.'), 'error');
    } finally {
      setWorking(null);
    }
  };

  const hiddenEnded = liveOnly && items.length > 0 && shown.length === 0;
  const firstVisit = page === 1 && sessions.data?.items.length === 0 && !sessions.data.hasMore;
  const failed = Boolean(sessions.error) && !sessions.data;

  return (
    <ErpPage
      size="default"
      icon={MonitorPlayIcon}
      eyebrow="Recruitment"
      title="Interviews"
      description="Interview rooms for candidates. Tie each room to the application, turn the candidate's guest link on or off, and end it when you are done."
      actions={
        <>
          <RefreshButton
            loading={sessions.loading}
            onClick={sessions.reload}
            updatedAt={sessions.updatedAt}
          />
          {failed && canCreate && <NewButton noun="interview" onClick={() => setCreating(true)} />}
        </>
      }
    >
      <ErpStack>
        {failed ? (
          <LoadFailed
            title="Interviews could not load"
            error={sessions.error}
            onRetry={sessions.reload}
          />
        ) : (
          <>
            {sessions.data && sessions.lastError && (
              <RefreshFailed
                quiet
                what="interviews"
                error={sessions.lastError}
                onRetry={sessions.reload}
              />
            )}
            {sessions.data ? (
              <KpiRow label="Interviews on this page" busy={sessions.loading}>
                <StatTile
                  label="Live rooms"
                  value={formatCount(stats.live)}
                  hint="Open for interviewing"
                  tone={stats.live > 0 ? 'good' : 'neutral'}
                />
                <StatTile label="Ended" value={formatCount(stats.ended)} hint="Closed rooms" />
                <StatTile
                  label="Linked to a candidate"
                  value={formatCount(stats.linked)}
                  hint={`Of ${formatCount(stats.total)} here`}
                />
                <StatTile
                  label="Guest links on"
                  value={formatCount(stats.guestLinksOn)}
                  hint="Candidates can join"
                  tone={stats.guestLinksOn > 0 ? 'warn' : 'neutral'}
                />
              </KpiRow>
            ) : (
              <KpiStripSkeleton count={4} />
            )}
            <ErpToolbar
              label="Interview view"
              sticky
              start={
                <>
                  <SearchField
                    label="Search interviews on this page"
                    placeholder="Room or candidate"
                    value={query}
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    slashFocus
                    className="w-56 max-w-full"
                  />
                  <Segments<Filter>
                    label="Filter interviews"
                    value={filter}
                    options={[
                      { value: '', label: 'All' },
                      { value: 'guest', label: 'Guest links on' },
                      { value: 'review', label: 'Needs recommendation' },
                    ]}
                    onChange={(value) => {
                      if (value === 'review') setLiveOnly(false);
                      setFilter(value, { push: true });
                    }}
                  />
                  {view === 'days' ? (
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      Rooms carry no booked time, so they are grouped by the day they were opened.
                    </span>
                  ) : sessions.data ? (
                    <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                      {`${countOf(shown.length, 'room')} on this page`}
                    </span>
                  ) : null}
                </>
              }
              end={
                <>
                  {view === 'list' && (
                    <ErpSwitch checked={showScores} onChange={setShowScores} label="Scores" />
                  )}
                  <ErpSwitch
                    checked={filter !== 'review' && liveOnly}
                    onChange={(value) => {
                      if (value && filter === 'review') setFilter(null);
                      setLiveOnly(value);
                    }}
                    label="Live rooms only"
                  />
                  <ViewToggle<View>
                    label="Show interviews"
                    options={VIEWS}
                    value={view}
                    onChange={changeView}
                  />
                  {canCreate && <NewButton noun="interview" onClick={() => setCreating(true)} />}
                </>
              }
            />
            <PanelBoundary
              what="the interview list"
              resetKeys={[view, liveOnly, showScores, page, search, filter]}
            >
              {linked.error && (
                <RefreshFailed
                  quiet
                  what="candidate names"
                  error={linked.error}
                  onRetry={linked.reload}
                />
              )}
              {firstVisit ? (
                <EmptyStatePresentational
                  icon={MonitorPlayIcon}
                  title={canCreate ? 'Create your first interview' : 'No interviews yet'}
                  description={
                    canCreate
                      ? 'Create a room for a candidate in screening or interview, or open one from a card on the pipeline board.'
                      : 'Each interview room shows here once someone opens it for a candidate.'
                  }
                >
                  {canCreate && (
                    <NewButton
                      noun="interview"
                      shortcut={false}
                      onClick={() => setCreating(true)}
                    />
                  )}
                </EmptyStatePresentational>
              ) : view === 'days' && sessions.data && shown.length > 0 ? (
                <InterviewDayList days={days} linked={linked.data} onOpen={openSession} />
              ) : (
                <InterviewTable
                  rows={shown}
                  linked={linked.data}
                  canEdit={canEdit}
                  working={working}
                  showScores={showScores}
                  activeKey={cursor.activeKey}
                  onAct={(s, action, work, done) => void act(s, action, work, done)}
                  onOpen={openSession}
                  loading={sessions.loading && !sessions.data}
                  failed={sessions.error !== null && !sessions.data}
                  empty={
                    (search || filter) && items.length > 0
                      ? noMatchesEmpty({
                          query,
                          title: 'No matching interviews on this page',
                          onClear: () => {
                            setQuery('');
                            setFilter(null);
                            setLiveOnly(false);
                          },
                        })
                      : hiddenEnded
                        ? {
                            icon: <MonitorPlayIcon />,
                            title: 'No live rooms on this page',
                            hint: 'Every room here has ended. Turn off “Live rooms only” to see them.',
                            action: (
                              <Btn variant="ghost" onClick={() => setLiveOnly(false)}>
                                Show ended rooms
                              </Btn>
                            ),
                          }
                        : {
                            icon: <MonitorPlayIcon />,
                            title: 'No interviews on this page',
                            ...(page > 1
                              ? {
                                  hint: 'Go back a page.',
                                  action: (
                                    <Btn variant="ghost" onClick={() => setPage(page - 1)}>
                                      Previous page
                                    </Btn>
                                  ),
                                }
                              : {}),
                          }
                  }
                />
              )}
            </PanelBoundary>
            {(page > 1 || sessions.data?.hasMore) && (
              <nav
                aria-label="Interview pages"
                className="flex items-center justify-between gap-2"
                data-print="hide"
              >
                <Btn variant="ghost" disabled={page === 1} onClick={() => setPage(page - 1)}>
                  Previous
                </Btn>
                <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                  {`Page ${formatCount(page)}`}
                </span>
                <Btn
                  variant="ghost"
                  disabled={!sessions.data?.hasMore}
                  onClick={() => setPage(page + 1)}
                >
                  Next
                </Btn>
              </nav>
            )}
          </>
        )}
      </ErpStack>
      <Sheet
        size="lg"
        open={creating}
        onClose={() => setCreating(false)}
        dirty={creating && newEdited}
        busy={busy}
        title="New interview"
        subtitle="A room is created at once; its guest link stays on for the candidate."
        footer={
          <>
            <SheetCancel />
            <Btn type="submit" form={formId} variant="primary" loading={busy}>
              Create interview
            </Btn>
          </>
        }
      >
        {creating && (
          <NewInterviewForm
            formId={formId}
            onBusy={setBusy}
            onEdited={setNewEdited}
            onCreated={(created) => {
              setCreating(false);
              invalidateErpResources('recruitment:interviews:');
              toast.push('Interview room created', 'success');
              setPageText(null);
              setSessionId(created.id);
            }}
          />
        )}
      </Sheet>
      <Sheet
        size="lg"
        open={selectedId !== null}
        onClose={() => leaveDetail.guard(() => openSession(null))}
        title={selected?.title ?? 'Interview'}
        subtitle={selected ? (isLiveSession(selected) ? 'Live room' : 'Ended') : undefined}
      >
        {selectedId && (
          <PanelBoundary what="this interview" resetKeys={[selectedId]} bare>
            <InterviewDetail
              id={selectedId}
              candidate={
                selected?.jobApplicationId ? linked.data?.get(selected.jobApplicationId) : undefined
              }
              canScore={canEdit}
              onDirtyChange={setScoreDirty}
              guardLeave={leaveDetail.guard}
            />
          </PanelBoundary>
        )}
      </Sheet>
      {leaveDetail.prompt}
    </ErpPage>
  );
}
