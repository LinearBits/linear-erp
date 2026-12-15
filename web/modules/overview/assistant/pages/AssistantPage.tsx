import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { CornerDownLeft, KeyRound, Lock, RotateCcw, Sparkles, Square } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, TextArea } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import {
  askAssistant,
  assistantError,
  byteLength,
  conversationFor,
  fetchAssistantStatus,
  MAX_QUESTION_BYTES,
  starterQuestions,
  stepDetail,
  type AssistantAnswer,
  type AssistantStep,
  type ChatTurn,
} from '../lib/assistant';

/** A question and what came of it: nothing yet, an answer, or a failure. */
interface Exchange {
  readonly id: number;
  readonly question: string;
  readonly answer?: AssistantAnswer | undefined;
  readonly error?: string | undefined;
}

const UNAVAILABLE: Readonly<Record<string, { readonly title: string; readonly hint: string }>> = {
  not_configured: {
    title: 'The assistant is not set up',
    hint: 'You can still open your reports directly. Ask your workspace owner about assistant access.',
  },
  no_access: {
    title: 'Nothing the assistant can read for you',
    hint: 'It answers from the reports your role can open. Ask an admin for access to sales, finance or stock reports.',
  },
};

function stepTone(step: AssistantStep): 'muted' | 'warn' | 'bad' {
  if (!step.ok) return 'bad';
  return step.partial ? 'warn' : 'muted';
}

function Sources({ steps }: { readonly steps: readonly AssistantStep[] }) {
  if (steps.length === 0) {
    return (
      <p className={cn(chromeText.sm, 'm-0 text-warn')}>
        Answered without reading a report. Treat any figure in it as unchecked.
      </p>
    );
  }
  const notes = steps.filter((step) => !step.ok || step.partial);
  return (
    <div className="flex flex-col gap-1.5">
      <ul aria-label="Read from" className="m-0 flex list-none flex-wrap items-center gap-1.5 p-0">
        <li className={cn(chromeText.xs, 'text-ink3')}>Read from</li>
        {steps.map((step, index) => {
          const detail = stepDetail(step);
          return (
            <li key={`${step.tool}-${index}`}>
              <Chip tone={stepTone(step)} icon={null}>
                {detail ? `${step.title} · ${detail}` : step.title}
              </Chip>
            </li>
          );
        })}
      </ul>
      {notes.map((step, index) => (
        <p key={`${step.tool}-note-${index}`} className={cn(chromeText.xs, 'm-0 text-ink3')}>
          {step.ok
            ? `${step.title}: the result was too long to read whole, so the answer may leave rows out.`
            : `${step.title} could not be read. ${step.error ?? ''}`}
        </p>
      ))}
    </div>
  );
}

/**
 * Questions about the company's own figures, answered from the ERP's reports
 * (`POST /api/v1/ai/assistant`). The assistant reads what the signed-in
 * person may read and changes nothing. A conversation lives in this page
 * only: leaving it, or starting a new one, forgets it.
 */
export default function AssistantPage() {
  const status = useErpResource('ai:assistant', (signal) => fetchAssistantStatus(signal));
  const [exchanges, setExchanges] = useState<readonly Exchange[]>([]);
  const [draft, setDraft] = useState('');
  const inFlight = useRef<AbortController | null>(null);
  /** Requests whose conversation was cleared while they ran. */
  const discarded = useRef(new WeakSet<AbortController>());
  const nextId = useRef(1);
  const endRef = useRef<HTMLDivElement>(null);

  const pending = exchanges.some((exchange) => !exchange.answer && !exchange.error);
  const tooLong = byteLength(draft) > MAX_QUESTION_BYTES;
  const canAsk = draft.trim() !== '' && !tooLong && !pending;

  useEffect(() => () => inFlight.current?.abort(), []);
  useEffect(() => {
    endRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [exchanges]);

  const ask = async (text: string) => {
    const question = text.trim();
    if (!question || pending || byteLength(question) > MAX_QUESTION_BYTES) return;
    const id = nextId.current;
    nextId.current += 1;
    // Only answered exchanges are sent back: a question that failed is asked afresh.
    const history: ChatTurn[] = exchanges.flatMap((exchange) =>
      exchange.answer
        ? [
            { role: 'user', content: exchange.question },
            { role: 'assistant', content: exchange.answer.text },
          ]
        : [],
    );
    setExchanges((shown) => [...shown.filter((exchange) => !exchange.error), { id, question }]);
    setDraft('');
    const controller = new AbortController();
    inFlight.current = controller;
    try {
      const answer = await askAssistant(conversationFor(history, question), controller.signal);
      setExchanges((shown) =>
        shown.map((exchange) => (exchange.id === id ? { ...exchange, answer } : exchange)),
      );
    } catch (error) {
      if (discarded.current.has(controller)) {
        // The conversation was cleared: nothing of it comes back.
      } else if (controller.signal.aborted) {
        // Stopped by the person: the question goes back to the box.
        setExchanges((shown) => shown.filter((exchange) => exchange.id !== id));
        setDraft((current) => current || question);
      } else {
        setExchanges((shown) =>
          shown.map((exchange) =>
            exchange.id === id ? { ...exchange, error: assistantError(error) } : exchange,
          ),
        );
      }
    } finally {
      if (inFlight.current === controller) inFlight.current = null;
    }
  };

  const stop = () => inFlight.current?.abort();
  const startOver = () => {
    if (inFlight.current) discarded.current.add(inFlight.current);
    inFlight.current?.abort();
    setExchanges([]);
    setDraft('');
  };
  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void ask(draft);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    void ask(draft);
  };

  const info = status.data;
  const unavailable = info && !info.available ? UNAVAILABLE[info.reason ?? ''] : undefined;
  const starters = info?.available ? starterQuestions(info.topics) : [];

  return (
    <ErpPage
      icon={Sparkles}
      eyebrow="Overview"
      title="Assistant"
      description={info?.available ? 'Ask about your sales, cash, customers and stock.' : ''}
      actions={
        info?.available && (exchanges.length > 0 || draft !== '') ? (
          <Btn icon={<RotateCcw />} onClick={startOver}>
            New conversation
          </Btn>
        ) : undefined
      }
    >
      <ErpStack>
        {status.error !== null && !info && (
          <LoadFailed
            title="Could not reach the assistant"
            error={status.error}
            onRetry={status.reload}
          />
        )}
        {status.loading && !info && (
          <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
            Checking what the assistant can read…
          </p>
        )}
        {info && !info.available && (
          <EmptyState
            icon={info.reason === 'no_access' ? <Lock /> : <KeyRound />}
            title={unavailable?.title ?? 'The assistant is not available'}
            hint={unavailable?.hint ?? 'Try again later.'}
          />
        )}
        {info?.available && (
          <>
            {exchanges.length === 0 && (
              <ErpPanel title="Try asking" collapsible={false}>
                <div className="flex flex-wrap gap-2">
                  {starters.map((question) => (
                    <Btn key={question} onClick={() => void ask(question)}>
                      {question}
                    </Btn>
                  ))}
                </div>
                <p className={cn(chromeText.sm, 'mt-3 mb-0 text-ink3')}>
                  It can read: {info.topics.map((topic) => topic.title).join(', ')}.
                </p>
              </ErpPanel>
            )}
            <div role="log" aria-label="Conversation" className="flex flex-col gap-3">
              {exchanges.map((exchange) => (
                <ErpPanel key={exchange.id} collapsible={false}>
                  <div className="flex flex-col gap-3">
                    <p className="m-0 font-semibold whitespace-pre-wrap text-ink">
                      {exchange.question}
                    </p>
                    {exchange.answer && (
                      <>
                        <p className="m-0 whitespace-pre-wrap text-ink">{exchange.answer.text}</p>
                        <Sources steps={exchange.answer.steps} />
                      </>
                    )}
                    {exchange.error && (
                      <div className="flex flex-wrap items-center gap-2">
                        <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
                          {exchange.error}
                        </p>
                        <Btn onClick={() => void ask(exchange.question)}>Ask again</Btn>
                      </div>
                    )}
                    {!exchange.answer && !exchange.error && (
                      <div className="flex flex-wrap items-center gap-2">
                        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
                          Reading your reports…
                        </p>
                        <Btn icon={<Square />} onClick={stop}>
                          Stop
                        </Btn>
                      </div>
                    )}
                  </div>
                </ErpPanel>
              ))}
              <div ref={endRef} />
            </div>
            <ErpPanel collapsible={false}>
              <form onSubmit={onSubmit} className="flex flex-col gap-2">
                <TextArea
                  aria-label="Your question"
                  aria-invalid={tooLong || undefined}
                  rows={2}
                  placeholder="Ask about your figures"
                  value={draft}
                  onChange={(event) => setDraft(event.target.value)}
                  onKeyDown={onKeyDown}
                />
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className={cn(chromeText.xs, 'm-0', tooLong ? 'text-bad' : 'text-ink3')}>
                    {tooLong
                      ? 'That question is too long. Shorten it to send it.'
                      : 'It reads your reports as your role sees them and cannot change anything. Conversations are not saved.'}
                  </p>
                  <Btn type="submit" variant="primary" icon={<CornerDownLeft />} disabled={!canAsk}>
                    Ask
                  </Btn>
                </div>
              </form>
            </ErpPanel>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
