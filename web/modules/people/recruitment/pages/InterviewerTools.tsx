import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { CheckCircle2Icon, PlusIcon, SaveIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  RADIUS_CTRL,
  tabPanelProps,
  Tabs,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpStack } from '@erp/components/PageKit';
import { updateInterviewSession, type InterviewQuestion, type InterviewSession } from '../lib/data';
import { errorText } from '../lib/links';
import { scorecardRevision } from '../lib/scorecard';
import { Scorecard } from '../components/Scorecard';

type ToolTab = 'notes' | 'questions' | 'scorecard';
const TABS: readonly ToolTab[] = ['notes', 'questions', 'scorecard'];

/**
 * The interviewer's private side of the room: notes, a question checklist,
 * and the scorecard. None of it reaches the candidate.
 */
export function InterviewerTools({
  session,
  canEdit,
  onDirtyChange,
}: {
  readonly session: InterviewSession;
  readonly canEdit: boolean;
  /** Told whether the notes or the scorecard hold unsaved edits. */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const baseId = useId();
  const [tab, setTab] = useState<ToolTab>('notes');
  const [notes, setNotes] = useState(() => session.notes);
  const [savedNotes, setSavedNotes] = useState(() => session.notes);
  const [savingNotes, setSavingNotes] = useState(false);
  const [scoreDirty, setScoreDirty] = useState(false);
  const questionInput = useRef<HTMLInputElement>(null);
  const notesDirty = canEdit && notes !== savedNotes;
  const dirty = notesDirty || scoreDirty;

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);
  const [questions, setQuestions] = useState<readonly InterviewQuestion[]>(
    () => session.questionList,
  );
  const [newQuestion, setNewQuestion] = useState('');
  const savedQuestions = useRef(session.questionList);
  const queuedQuestions = useRef<readonly InterviewQuestion[] | null>(null);
  const sendingQuestions = useRef(false);
  const savedNotesRef = useRef(session.notes);
  const notesDirtyRef = useRef(notesDirty);
  notesDirtyRef.current = notesDirty;
  const sessionQuestionsRef = useRef(session.questionList);

  useEffect(() => {
    if (session.notes === savedNotesRef.current) return;
    savedNotesRef.current = session.notes;
    setSavedNotes(session.notes);
    if (!notesDirtyRef.current) setNotes(session.notes);
  }, [session.notes]);

  useEffect(() => {
    if (session.questionList === sessionQuestionsRef.current) return;
    sessionQuestionsRef.current = session.questionList;
    if (!sendingQuestions.current && !queuedQuestions.current) {
      savedQuestions.current = session.questionList;
      setQuestions(session.questionList);
    }
  }, [session.questionList]);

  const labels: Readonly<Record<ToolTab, string>> = {
    notes: 'Private notes',
    questions: `Questions (${questions.length})`,
    scorecard: 'Scorecard',
  };
  const tabs = TABS.map((id) => ({ id, label: labels[id] }));

  const saveNotes = async () => {
    setSavingNotes(true);
    try {
      await updateInterviewSession(session.id, { notes });
      setSavedNotes(notes);
      invalidateErpResources('recruitment:interviews:');
      toast.push('Private notes saved', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not save notes.'), 'error');
    } finally {
      setSavingNotes(false);
    }
  };

  // Each save sends the whole list, so they go one at a time, newest list last: two quick edits
  // cannot land out of order, and a refused save puts back the list the server holds.
  const takeQueuedQuestions = () => {
    const queued = queuedQuestions.current;
    queuedQuestions.current = null;
    return queued;
  };
  const saveQuestions = async (next: readonly InterviewQuestion[]) => {
    setQuestions(next);
    queuedQuestions.current = next;
    if (sendingQuestions.current) return;
    sendingQuestions.current = true;
    let saved = false;
    for (let sending = takeQueuedQuestions(); sending; sending = takeQueuedQuestions()) {
      try {
        await updateInterviewSession(session.id, { questions: sending });
        savedQuestions.current = sending;
        saved = true;
      } catch (err) {
        toast.push(errorText(err, 'Could not update questions.'), 'error');
        if (!queuedQuestions.current) setQuestions(savedQuestions.current);
      }
    }
    sendingQuestions.current = false;
    if (saved) invalidateErpResources('recruitment:interviews:');
  };

  const addQuestion = (event: FormEvent) => {
    event.preventDefault();
    const prompt = newQuestion.trim();
    if (!prompt) return;
    setNewQuestion('');
    void saveQuestions([
      ...questions,
      { id: `q-${crypto.randomUUID()}`, prompt, asked: false },
    ]);
  };

  return (
    <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
      <Tabs
        idPrefix={baseId}
        aria-label="Private interviewer panels"
        items={tabs}
        value={tab}
        onChange={setTab}
        className="self-start"
      />

      <div
        {...tabPanelProps(baseId, 'notes')}
        hidden={tab !== 'notes'}
        className="flex flex-col gap-[var(--erp-gap,0.5rem)]"
      >
        <Field
          label="Interviewer notes (never shown to candidate)"
          hint="Capture technical signals, trade-offs discussed, and follow-up areas."
        >
          <TextArea
            rows={14}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Observations, system design depth, debugging approach…"
            readOnly={!canEdit}
          />
        </Field>
        {canEdit && (
          <div className="flex items-center gap-2">
            <Btn
              variant="primary"
              size="sm"
              loading={savingNotes}
              icon={<SaveIcon className="size-3.5" />}
              onClick={() => void saveNotes()}
            >
              Save notes
            </Btn>
            {notesDirty && <span className={cn(chromeText.xs, 'text-warn')}>Unsaved changes</span>}
          </div>
        )}
      </div>

      <div
        {...tabPanelProps(baseId, 'questions')}
        hidden={tab !== 'questions'}
        className="flex flex-col gap-[var(--erp-gap,0.5rem)]"
      >
        {canEdit && (
          <form onSubmit={addQuestion} className="flex gap-1.5">
            <TextInput
              ref={questionInput}
              value={newQuestion}
              onChange={(e) => setNewQuestion(e.target.value)}
              placeholder="Add an interview question…"
              aria-label="New interview question"
            />
            <Btn
              type="submit"
              variant="primary"
              size="sm"
              icon={<PlusIcon className="size-3.5" />}
              disabled={!newQuestion.trim()}
            >
              Add
            </Btn>
          </form>
        )}
        {questions.length === 0 ? (
          <EmptyState
            icon={<CheckCircle2Icon />}
            title="No questions queued"
            hint="Add questions you plan to cover and check them off as you go."
            className="py-6"
          />
        ) : (
          <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
            {questions.map((q) => (
              <li key={q.id} className="flex items-start gap-2.5 px-3 py-2">
                <input
                  type="checkbox"
                  checked={q.asked}
                  disabled={!canEdit}
                  onChange={() =>
                    void saveQuestions(
                      questions.map((item) =>
                        item.id === q.id ? { ...item, asked: !item.asked } : item,
                      ),
                    )
                  }
                  className="mt-0.5 size-4 accent-[var(--accent)]"
                  aria-label={`Mark "${q.prompt}" as asked`}
                />
                <span
                  className={cn(
                    chromeText.sm,
                    'min-w-0 flex-1',
                    q.asked ? 'text-ink3 line-through' : 'text-ink',
                  )}
                >
                  {q.prompt}
                </span>
                {canEdit && (
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => {
                      void saveQuestions(questions.filter((item) => item.id !== q.id));
                      questionInput.current?.focus();
                    }}
                    className={cn(
                      focusRing,
                      RADIUS_CTRL,
                      'grid size-7 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-bad',
                    )}
                    aria-label={`Remove question "${q.prompt}"`}
                  >
                    <Trash2Icon className="size-3.5" aria-hidden="true" />
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      <div {...tabPanelProps(baseId, 'scorecard')} hidden={tab !== 'scorecard'}>
        <Scorecard
          key={`${session.id}:${scorecardRevision(session)}`}
          session={session}
          editable={canEdit}
          onDirtyChange={setScoreDirty}
        />
      </div>
    </ErpStack>
  );
}
