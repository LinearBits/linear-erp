import { useMemo, useState } from 'react';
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
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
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

function InterviewCanvasWorkspace({
  session,
  canEdit,
  onReload,
}: {
  readonly session: InterviewSession;
  readonly canEdit: boolean;
  readonly onReload: () => void;
}) {
  const toast = useToast();
  const currentWorkspace = useErpCurrentWorkspace();
  const [language, setLanguage] = useState(() =>
    readCanvasString(session.canvas, 'language', 'typescript'),
  );
  const [prompt, setPrompt] = useState(() => readCanvasString(session.canvas, 'prompt', ''));
  const [code, setCode] = useState(() => readCanvasString(session.canvas, 'code', ''));
  const [savingCanvas, setSavingCanvas] = useState(false);
  const [toolsDirty, setToolsDirty] = useState(false);
  const leave = useUnsavedChanges(toolsDirty, {
    body: 'Your private notes or scorecard edits have not been saved.',
  });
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
    onCanvas: (patch) => {
      if (patch.code !== undefined) setCode(patch.code);
      if (patch.language !== undefined) setLanguage(patch.language);
      if (patch.prompt !== undefined) setPrompt(patch.prompt);
    },
  });

  const saveCanvas = async () => {
    setSavingCanvas(true);
    try {
      await updateInterviewSession(session.id, {
        canvas: { ...session.canvas, language, prompt, code },
      });
      invalidateErpResources('recruitment:interviews:');
      toast.push('Canvas snapshot saved', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not save canvas.'), 'error');
    } finally {
      setSavingCanvas(false);
    }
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
                      setLanguage(e.target.value);
                      room.broadcast({ kind: 'code', code, language: e.target.value });
                    }}
                    disabled={!canEdit}
                  >
                    {LANGUAGES.map((lang) => (
                      <option key={lang.value} value={lang.value}>
                        {lang.label}
                      </option>
                    ))}
                  </select>
                </label>
                {canEdit && (
                  <Btn
                    variant="primary"
                    size="sm"
                    loading={savingCanvas}
                    icon={<SaveIcon className="size-3.5" />}
                    onClick={() => void saveCanvas()}
                  >
                    Save snapshot
                  </Btn>
                )}
              </>
            }
          >
            <Field label="Problem prompt (visible to candidate)">
              <TextArea
                rows={4}
                value={prompt}
                onChange={(e) => {
                  setPrompt(e.target.value);
                  room.broadcast({ kind: 'prompt', prompt: e.target.value });
                }}
                placeholder="Write the coding task, constraints, and sample inputs/outputs…"
                readOnly={!canEdit}
              />
            </Field>
            <Field label="Shared scratchpad / solution code">
              <TextArea
                rows={16}
                value={code}
                onChange={(e) => {
                  setCode(e.target.value);
                  room.broadcast({ kind: 'code', code: e.target.value, language });
                }}
                spellCheck={false}
                className="font-mono text-xs leading-relaxed"
                placeholder="// Collaborative code buffer synced with the candidate…"
                readOnly={!canEdit}
              />
            </Field>
          </ErpSection>
        </SplitView>
        {tools.kept}
      </ErpStack>
      {leave.prompt}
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
  const session = useErpResource(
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
      canEdit={canEdit}
      onReload={session.reload}
    />
  );
}
