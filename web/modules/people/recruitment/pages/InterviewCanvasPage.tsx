import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { Link, useParams } from 'react-router-dom';
import { MonitorPlayIcon, SaveIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  INPUT_CLS,
  Skeleton,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { getInterviewSession, updateInterviewSession, type InterviewSession } from '../lib/data';
import { isLiveSession } from '../lib/interviews';
import { errorText, recruitmentPath } from '../lib/links';
import { useKeptMounted } from '../components/useKeptMounted';
import { InterviewerTools } from './InterviewerTools';
import { RoomActions, RoomStatus } from './RoomParts';
import { useRoomSocket } from './useRoomSocket';

const LANGUAGES: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'typescript', label: 'TypeScript' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'python', label: 'Python' },
  { value: 'go', label: 'Go' },
  { value: 'java', label: 'Java' },
  { value: 'sql', label: 'SQL' },
  { value: 'markdown', label: 'Markdown' },
];

function readCanvasString(
  canvas: Readonly<Record<string, unknown>>,
  key: string,
  fallback = '',
): string {
  const val = canvas[key];
  return typeof val === 'string' ? val : fallback;
}

function snapshotOf(canvas: InterviewSession['canvas']) {
  return {
    language: readCanvasString(canvas, 'language', 'typescript'),
    prompt: readCanvasString(canvas, 'prompt'),
    code: readCanvasString(canvas, 'code'),
  };
}

type Snapshot = ReturnType<typeof snapshotOf>;

function sameSnapshot(a: Snapshot, b: Snapshot) {
  return a.language === b.language && a.code === b.code && a.prompt === b.prompt;
}

function InterviewCanvasWorkspace({
  session,
  canEdit,
  refreshError,
  onReload,
}: {
  readonly session: InterviewSession;
  readonly canEdit: boolean;
  readonly refreshError: string | null | undefined;
  readonly onReload: () => void;
}) {
  const toast = useToast();
  const currentWorkspace = useErpCurrentWorkspace();
  const incoming = useMemo(() => snapshotOf(session.canvas), [session.canvas]);
  const [draft, setDraft] = useState(incoming);
  const [saved, setSaved] = useState(incoming);
  const [expanded, setExpanded] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [conflict, setConflict] = useState(false);
  const previous = useRef(incoming);
  const saving = useRef(false);
  const editable = canEdit && isLiveSession(session);
  const dirty = !sameSnapshot(draft, saved);
  const { code, language, prompt } = draft;
  const [savingCanvas, setSavingCanvas] = useState(false);
  const [toolsDirty, setToolsDirty] = useState(false);
  const leave = useUnsavedChanges(toolsDirty || (canEdit && dirty), {
    body: 'Your canvas snapshot, private notes or scorecard edits have not been saved.',
    cancelLabel: 'Keep editing',
  });
  useEffect(() => {
    if (!editable || !dirty) setRestoring(false);
  }, [editable, dirty]);
  useEffect(() => {
    if (!dirty && conflict) setConflict(false);
    if (sameSnapshot(previous.current, incoming)) return;
    previous.current = incoming;
    if (sameSnapshot(incoming, saved)) return;
    if (!dirty) setDraft(incoming);
    setSaved(incoming);
    setConflict(dirty && !sameSnapshot(draft, incoming));
  }, [incoming, saved, dirty, draft, conflict]);
  const toolsContent = useMemo(
    () => (
      <PanelBoundary what="the interviewer tools" bare>
        <InterviewerTools session={session} canEdit={canEdit} onDirtyChange={setToolsDirty} />
      </PanelBoundary>
    ),
    [session, canEdit],
  );
  const tools = useKeptMounted(toolsContent);
  const room = useRoomSocket({
    token: session.guestToken,
    live: isLiveSession(session),
    name: currentWorkspace?.email || 'Interviewer',
    onCanvas: (patch) => setDraft((current) => ({ ...current, ...patch })),
  });

  const saveCanvas = async () => {
    if (!editable || saving.current || conflict || !dirty) return;
    saving.current = true;
    setSavingCanvas(true);
    try {
      const updated = await updateInterviewSession(session.id, {
        canvas: { ...session.canvas, ...draft },
      });
      setSaved(snapshotOf(updated.canvas));
      invalidateErpResources('recruitment:interviews:');
      toast.push('Canvas snapshot saved', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not save canvas.'), 'error');
    } finally {
      saving.current = false;
      setSavingCanvas(false);
    }
  };

  const saveShortcut = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!editable || !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 's') return;
    event.preventDefault();
    void saveCanvas();
  };
  const restore = () => {
    if (!editable || saving.current) return;
    setDraft(saved);
    setConflict(false);
    setRestoring(false);
    room.broadcast({ kind: 'prompt', prompt: saved.prompt });
    room.broadcast({ kind: 'code', code: saved.code, language: saved.language });
  };

  return (
    <ErpPage
      size="full"
      icon={MonitorPlayIcon}
      eyebrow="Live interview room"
      title={session.title}
      description="Collaborate with the candidate in real time while keeping your notes, question checklist, and rubric scorecard private."
      actions={
        <RoomActions
          session={session}
          canEdit={canEdit}
          onReload={onReload}
          guardLeave={leave.guard}
        />
      }
    >
      <ErpStack>
        {refreshError && (
          <LoadFailed quiet what="this interview" error={refreshError} onRetry={onReload} />
        )}
        <RoomStatus session={session} socket={room.state} peers={room.peers} />
        <SplitView
          inspectorTitle="Private interviewer tools"
          prefKey="interviewerTools"
          width="clamp(20rem, 38%, 30rem)"
          inspector={tools.slot}
        >
          <ErpSection
            title="Shared coding & problem canvas"
            collapsible={false}
            landmark
            padded
            stack="tight"
            actions={
              <>
                <label className="flex items-center gap-1.5">
                  <span className={cn(chromeText.xs, 'text-ink3')}>Language</span>
                  <select
                    className={cn(INPUT_CLS, 'h-8 py-0 text-xs')}
                    value={language}
                    onChange={(e) => {
                      if (!editable) return;
                      setDraft((current) => ({ ...current, language: e.target.value }));
                      room.broadcast({ kind: 'code', code, language: e.target.value });
                    }}
                    disabled={!editable}
                  >
                    {LANGUAGES.map((lang) => (
                      <option key={lang.value} value={lang.value}>
                        {lang.label}
                      </option>
                    ))}
                  </select>
                </label>
                <Btn
                  size="sm"
                  variant="quiet"
                  aria-pressed={expanded}
                  onClick={() => setExpanded(!expanded)}
                >
                  {expanded ? 'Compact editor' : 'Expand editor'}
                </Btn>
                {editable && (
                  <>
                    <Btn
                      variant="quiet"
                      size="sm"
                      disabled={!dirty || savingCanvas}
                      onClick={() => setRestoring(true)}
                    >
                      Restore snapshot
                    </Btn>
                    <Btn
                      variant="primary"
                      size="sm"
                      loading={savingCanvas}
                      disabled={!dirty || conflict}
                      icon={<SaveIcon className="size-3.5" />}
                      onClick={() => void saveCanvas()}
                    >
                      Save snapshot
                    </Btn>
                  </>
                )}
              </>
            }
          >
            <p role="status" className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {conflict
                ? 'The saved snapshot changed. Restore it before saving again.'
                : dirty
                  ? 'Canvas changes since the last snapshot'
                  : 'Canvas matches the saved snapshot'}
              {editable && ' · Ctrl or ⌘ + S to save'}
            </p>
            <Field label="Problem prompt (visible to candidate)">
              <TextArea
                rows={4}
                value={prompt}
                onChange={(e) => {
                  if (!editable) return;
                  setDraft((current) => ({ ...current, prompt: e.target.value }));
                  room.broadcast({ kind: 'prompt', prompt: e.target.value });
                }}
                placeholder="Write the coding task, constraints, and sample inputs/outputs…"
                onKeyDown={saveShortcut}
                readOnly={!editable}
              />
            </Field>
            <Field label="Shared scratchpad / solution code">
              <TextArea
                rows={expanded ? 32 : 16}
                value={code}
                onChange={(e) => {
                  if (!editable) return;
                  setDraft((current) => ({ ...current, code: e.target.value }));
                  room.broadcast({ kind: 'code', code: e.target.value, language });
                }}
                spellCheck={false}
                className="font-mono text-xs leading-relaxed"
                placeholder="// Collaborative code buffer synced with the candidate…"
                onKeyDown={saveShortcut}
                readOnly={!editable}
              />
            </Field>
          </ErpSection>
        </SplitView>
        {tools.kept}
      </ErpStack>
      {leave.prompt}
      <ConfirmDialog
        open={restoring && editable && dirty}
        title="Restore the saved canvas?"
        body="This replaces the shared prompt, language and code with the last saved snapshot."
        confirmLabel="Restore"
        onConfirm={restore}
        onClose={() => setRestoring(false)}
      />
    </ErpPage>
  );
}

/**
 * `/erp/recruitment/interviews/:sessionId/canvas` — live interviewer canvas
 * paired with `/erp/interview/:token` for candidates.
 */
export default function InterviewCanvasPage() {
  const { sessionId = '' } = useParams();
  const can = useErpCan();
  const canEdit = can('job_applications:update');
  const session = useReviewResource(
    sessionId ? `recruitment:interviews:canvas:${sessionId}` : null,
    (signal) => getInterviewSession(sessionId, signal),
  );

  if (!sessionId) {
    return (
      <ErpPage size="full" icon={MonitorPlayIcon} eyebrow="Recruitment" title="Interview room">
        <EmptyState
          icon={<MonitorPlayIcon />}
          title="Missing interview session ID"
          hint="Open a room from the interviews list."
          action={
            <Link
              to={recruitmentPath('interviews')}
              className={cn(
                chromeText.sm,
                focusRing,
                'font-medium text-[var(--eh-ink)] hover:underline',
              )}
            >
              Go to interviews
            </Link>
          }
        />
      </ErpPage>
    );
  }
  if (session.error && !session.data) {
    return (
      <ErpPage size="full" icon={MonitorPlayIcon} eyebrow="Recruitment" title="Interview room">
        <RecordLoadFailed
          noun="interview room"
          title="Interview room could not load"
          record={session}
          back={{ to: recruitmentPath('interviews'), label: 'All interviews' }}
        />
      </ErpPage>
    );
  }
  if (!session.data) {
    return (
      <ErpPage
        size="full"
        icon={MonitorPlayIcon}
        eyebrow="Recruitment"
        title="Loading interview room…"
      >
        <ErpStack>
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-96 w-full" />
        </ErpStack>
      </ErpPage>
    );
  }

  return (
    <InterviewCanvasWorkspace
      key={session.data.id}
      session={session.data}
      canEdit={canEdit && !session.error && !session.lastError}
      refreshError={session.lastError ?? session.error}
      onReload={session.reload}
    />
  );
}
