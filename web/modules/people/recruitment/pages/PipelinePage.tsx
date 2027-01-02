import { useDeferredValue, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { KanbanSquareIcon, MonitorPlayIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  INPUT_CLS,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ErpBoard, type ErpBoardColumn } from '@erp/components/ErpBoard';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { createInterviewSession, loadApplications, loadPostings } from '../lib/data';
import { errorText, interviewLink, newRecordLink } from '../lib/links';
import {
  canMoveApplication,
  canOpenInterview,
  interviewTitleFor,
  moveTarget,
  OPEN_STAGES,
  STAGES,
  stageTitle,
  type Application,
  type Stage,
} from '../lib/pipeline';
import { PipelineCard } from './PipelineCard';

type View = 'open' | 'all';
const VIEWS: readonly { readonly value: View; readonly label: string }[] = [
  { value: 'open', label: 'Active candidates' },
  { value: 'all', label: 'Include past decisions' },
];
const VIEW_VALUES: readonly View[] = VIEWS.map((v) => v.value);
const SOURCES = ['', 'jobs', 'other'] as const;
const ORDERS = ['', 'oldest', 'candidate', 'updated'] as const;

function boardColumns(view: View): ErpBoardColumn[] {
  return STAGES.map((s) => ({
    id: s.id,
    title: s.title,
    tone: s.tone,
    meta: view === 'open' && !OPEN_STAGES.includes(s.id) ? 'Earlier decisions hidden' : undefined,
  }));
}

interface PendingMove {
  readonly app: Application;
  readonly to: Stage;
}

/**
 * `/erp/recruitment/pipeline`: applications as cards by stage. Dragging a card
 * (or its "Move to" menu) changes the stage; hiring runs `hireApplicant`,
 * which creates the employee record.
 */
export default function PipelinePage() {
  const can = useErpCan();
  const toast = useToast();
  const navigate = useNavigate();
  const [view, setView] = useQueryParam<View>('view', 'open', { allowed: VIEW_VALUES });
  const [opening, setOpening] = useQueryParam('opening', '');
  const [source, setSource] = useQueryParam('source', '', { allowed: SOURCES });
  const [order, setOrder] = useQueryParam('sort', '', { allowed: ORDERS });
  const [query, setQuery] = useQueryText('q');
  const [compact, setCompact] = useScreenPref<boolean>('compactCards', false);
  // Moves made since the list was read: kept until the next read lands.
  const [moved, setMoved] = useState<{
    readonly base: unknown;
    readonly map: ReadonlyMap<string, Stage>;
  }>({ base: null, map: new Map() });
  const [confirming, setConfirming] = useState<PendingMove | null>(null);
  const [busy, setBusy] = useState(false);
  const [starting, setStarting] = useState<string | null>(null);

  const canOpenings = can('job_postings:view');
  const apps = useErpResource(`entity:JobApplication:pipeline:${view}`, (signal) =>
    loadApplications(view === 'all' ? null : OPEN_STAGES, signal),
  );
  const postings = useErpResource(
    canOpenings ? 'entity:JobPosting:recruitment-all' : null,
    loadPostings,
  );
  const postingName = useMemo(
    () => new Map((postings.data ?? []).map((p) => [p.id, p.name])),
    [postings.data],
  );

  const canEdit = can('job_applications:update');
  const canHire = canEdit && can('employees:create');
  const canCreate = can('job_applications:create');

  const needle = useDeferredValue(query.trim().toLowerCase());
  const cards = useMemo(() => {
    const filtered = (apps.data?.rows ?? []).filter(
      (app) =>
        (!opening || app.postingId === opening) &&
        (!source || app.fromLinearJobs === (source === 'jobs')) &&
        (!needle ||
          app.candidate.toLowerCase().includes(needle) ||
          app.email.toLowerCase().includes(needle)),
    );
    if (order === 'candidate') filtered.sort((a, b) => a.candidate.localeCompare(b.candidate));
    if (order === 'oldest') filtered.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
    if (order === 'updated') filtered.sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
    return filtered;
  }, [apps.data, opening, needle, source, order]);
  const columns = useMemo(() => boardColumns(view), [view]);
  const emptyMoves = useMemo<ReadonlyMap<string, Stage>>(() => new Map(), []);
  const overrides: ReadonlyMap<string, Stage> = moved.base === apps.data ? moved.map : emptyMoves;
  const stageOf = (app: Application): Stage => overrides.get(app.id) ?? app.status;

  const commit = async (app: Application, to: Stage) => {
    const base = apps.data;
    setMoved((current) => ({
      base,
      map: new Map(current.base === base ? current.map : undefined).set(app.id, to),
    }));
    try {
      if (to === 'hired') {
        await callErpFunction('hireApplicant', { id: app.id });
        invalidateErpResources('entity:Employee:');
      } else {
        await updateEntity('JobApplication', app.id, { status: to }, app.updatedAt || undefined);
      }
      invalidateErpResources('entity:JobApplication:');
      toast.push(
        to === 'hired'
          ? `${app.candidate} hired: their employee record is in HR`
          : `${app.candidate} moved to ${stageTitle(to)}`,
        'success',
      );
    } catch (err) {
      setMoved((current) => {
        const map = new Map(current.map);
        map.delete(app.id);
        return { base: current.base, map };
      });
      toast.push(errorText(err, 'The move did not save.'), 'error');
      apps.reload();
    }
  };

  const onMove = (app: Application, to: string) => {
    const target = moveTarget(stageOf(app), to);
    if (!target) return;
    if (target === 'hired' || target === 'rejected') {
      setConfirming({ app, to: target });
      return;
    }
    void commit(app, target);
  };

  const startInterview = async (app: Application) => {
    setStarting(app.id);
    try {
      const session = await createInterviewSession({
        title: interviewTitleFor(app.candidate),
        jobApplicationId: app.id,
      });
      invalidateErpResources('recruitment:interviews:');
      void navigate(interviewLink(session.id));
    } catch (err) {
      toast.push(errorText(err, 'Could not open an interview room.'), 'error');
    } finally {
      setStarting(null);
    }
  };

  const confirm = confirming;
  const truncated = apps.data && apps.data.total > apps.data.rows.length;
  const filtered = needle !== '' || opening !== '' || source !== '';
  const clearFilters = () => {
    setQuery('');
    setOpening(null, { resets: ['source'] });
  };

  return (
    <ErpPage
      size="large"
      icon={KanbanSquareIcon}
      eyebrow="Recruitment"
      title="Pipeline"
      description="Every application by stage. Drag a card, or use its menu, to move a candidate on."
      actions={
        <>
          <RecordAutomationBar entity="JobApplication" />
          <RefreshButton loading={apps.loading} onClick={apps.reload} updatedAt={apps.updatedAt} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Pipeline filters"
          sticky
          start={
            <>
              <Segments
                label="Candidates shown"
                options={VIEWS}
                value={view}
                onChange={(v) => setView(v, { push: true })}
              />
              {canOpenings && (
                <>
                  <label className="flex min-w-0 items-center gap-1.5">
                    <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>Opening</span>
                    <select
                      className={cn(INPUT_CLS, 'w-auto max-w-[min(14rem,60vw)]')}
                      value={opening}
                      onChange={(e) => setOpening(e.target.value)}
                    >
                      <option value="">All openings</option>
                      {opening && !postingName.has(opening) && (
                        <option value={opening}>Selected opening</option>
                      )}
                      {(postings.data ?? []).map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.status === 'active'
                            ? p.name
                            : `${p.name} (${p.status === 'draft' ? 'draft' : 'closed'})`}
                        </option>
                      ))}
                    </select>
                  </label>
                  {postings.error && (
                    <RefreshButton
                      label="Retry openings"
                      loading={postings.loading}
                      onClick={postings.reload}
                    />
                  )}
                </>
              )}
              <SearchField
                className="w-full sm:w-60"
                value={query}
                onChange={setQuery}
                label="Find a candidate"
                placeholder="Name or email"
                slashFocus
              />
              <select
                aria-label="Application source"
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                value={source}
                onChange={(event) =>
                  setSource(SOURCES.find((item) => item === event.target.value) ?? '', {
                    push: true,
                  })
                }
              >
                <option value="">All sources</option>
                <option value="jobs">Linear Jobs</option>
                <option value="other">Other sources</option>
              </select>
              <select
                aria-label="Order candidates"
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                value={order}
                onChange={(event) =>
                  setOrder(ORDERS.find((item) => item === event.target.value) ?? '', { push: true })
                }
              >
                <option value="">Newest first</option>
                <option value="oldest">Oldest first</option>
                <option value="candidate">Candidate name</option>
                <option value="updated">Recently updated</option>
              </select>
            </>
          }
          end={
            <>
              {apps.data && (
                <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                  {countOf(cards.length, 'candidate')}
                  {truncated
                    ? ` · newest ${formatCount(apps.data.rows.length)} of ${formatCount(apps.data.total)}`
                    : ''}
                </span>
              )}
              <ErpSwitch checked={compact} onChange={setCompact} label="Compact cards" />
            </>
          }
        />
        {!canEdit && apps.data && (
          <p className={cn(chromeText.xs, 'text-ink3')} data-print="hide">
            You can view the pipeline; moving candidates needs edit access to applications.
          </p>
        )}
        {apps.data && apps.lastError && (
          <RefreshFailed quiet what="applications" error={apps.lastError} onRetry={apps.reload} />
        )}
        {apps.error && !apps.data ? (
          <LoadFailed
            title="Applications could not load"
            error={apps.error}
            onRetry={apps.reload}
          />
        ) : apps.data && cards.length === 0 && !filtered && view === 'all' ? (
          <FirstVisitOrArchived
            entity="JobApplication"
            scope="pipeline"
            plural="applications"
            icon={KanbanSquareIcon}
            listPath={erpModulePath('recruitment', 'applications')}
            action={
              canCreate && <NewButton noun="application" to={newRecordLink('applications')} />
            }
          >
            <EmptyStatePresentational
              icon={KanbanSquareIcon}
              title={canCreate ? 'Add your first application' : 'No applications yet'}
              description="Each candidate is a card here, moved from stage to stage; new applications land in Applied."
            >
              {canCreate && <NewButton noun="application" to={newRecordLink('applications')} />}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        ) : apps.data && cards.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-edge bg-panel">
            {filtered ? (
              <EmptyState
                {...noMatchesEmpty({
                  query,
                  onClear: clearFilters,
                  hint: source
                    ? 'Try all sources or another opening.'
                    : 'Try another name or email, or show every opening.',
                  ...(query.trim() ? {} : { title: 'No candidates match' }),
                })}
              />
            ) : (
              <EmptyState
                icon={<KanbanSquareIcon />}
                title="No active candidates"
                hint="New applications land in Applied."
                action={
                  <Btn variant="ghost" onClick={() => setView('all', { push: true })}>
                    Include past decisions
                  </Btn>
                }
              />
            )}
          </div>
        ) : (
          <PanelBoundary
            what="the pipeline board"
            resetKeys={[view, opening, needle, source, order]}
          >
            <ErpBoard<Application>
              label="Applications by stage"
              headingLevel={2}
              columns={columns}
              items={cards}
              itemKey={(app) => app.id}
              columnOf={stageOf}
              loading={!apps.data}
              emptyColumn="No candidates"
              onMove={canEdit ? onMove : undefined}
              canMove={(app, to) =>
                canMoveApplication(stageOf(app), to) &&
                (to !== 'hired' || canHire) &&
                !overrides.has(app.id)
              }
              renderCard={(app) => (
                <PipelineCard
                  app={app}
                  opening={postingName.get(app.postingId) ?? 'Unknown opening'}
                  compact={compact}
                  interview={
                    canCreate && canOpenInterview(stageOf(app)) ? (
                      <Btn
                        variant="quiet"
                        size="xs"
                        className="self-start"
                        icon={<MonitorPlayIcon className="size-3" />}
                        loading={starting === app.id}
                        disabled={starting !== null && starting !== app.id}
                        onClick={() => void startInterview(app)}
                        data-print="hide"
                      >
                        Interview room
                      </Btn>
                    ) : null
                  }
                />
              )}
            />
          </PanelBoundary>
        )}
      </ErpStack>
      <ConfirmDialog
        open={confirm !== null}
        title={
          confirm?.to === 'hired'
            ? `Hire ${confirm.app.candidate}?`
            : `Reject ${confirm?.app.candidate ?? ''}?`
        }
        body={
          confirm?.to === 'hired'
            ? 'Creates their employee record, hired today. A current employee with the same work email is reused.'
            : 'The candidate leaves the pipeline. You can reopen the application later.'
        }
        confirmLabel={confirm?.to === 'hired' ? 'Hire' : 'Reject'}
        tone={confirm?.to === 'hired' ? 'primary' : 'danger'}
        busy={busy}
        onClose={() => setConfirming(null)}
        onConfirm={() => {
          if (!confirm) return;
          setBusy(true);
          void commit(confirm.app, confirm.to).finally(() => {
            setBusy(false);
            setConfirming(null);
          });
        }}
      />
    </ErpPage>
  );
}
