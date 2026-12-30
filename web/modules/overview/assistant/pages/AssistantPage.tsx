import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import {
  AlertTriangleIcon,
  ArrowUpRightIcon,
  CheckIcon,
  CopyIcon,
  CornerDownLeftIcon,
  KeyRoundIcon,
  LockIcon,
  RotateCcwIcon,
  SparklesIcon,
  SquareIcon,
} from 'lucide-react';
import { Link, useInRouterContext } from 'react-router-dom';
import { Btn, Chip, chromeText, cn, EmptyState, TextArea } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpSession } from '@erp/hooks/useErpSession';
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
  safeProposalHref,
  starterQuestions,
  stepDetail,
  type AssistantAnswer,
  type AssistantCallout,
  type AssistantProposal,
  type AssistantStatus,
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

function CopyAnswer({ text, question }: { readonly text: string; readonly question: string }) {
  const [result, setResult] = useState<'copied' | 'failed' | null>(null);
  useEffect(() => {
    if (result !== 'copied') return;
    const timer = setTimeout(() => setResult(null), 2000);
    return () => clearTimeout(timer);
  }, [result]);

  const copy = async (value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setResult('copied');
    } catch {
      setResult('failed');
    }
  };
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Btn
        variant="quiet"
        size="xs"
        icon={
          result === 'copied' ? (
            <CheckIcon className="size-3.5" />
          ) : (
            <CopyIcon className="size-3.5" />
          )
        }
        onClick={() => void copy(text)}
      >
        Copy answer
      </Btn>
      <Btn variant="quiet" size="xs" onClick={() => void copy(`${question}\n\n${text}`)}>
        Copy question and answer
      </Btn>
      <span
        role="status"
        className={cn(chromeText.xs, result === 'failed' ? 'text-warn' : 'text-ink3')}
      >
        {result === 'copied'
          ? 'Copied'
          : result === 'failed'
            ? 'Select the answer and copy it manually.'
            : ''}
      </span>
    </div>
  );
}

function SafeRouteAction({ href, label }: { readonly href: string; readonly label: string }) {
  const inRouter = useInRouterContext();
  if (inRouter) {
    return (
      <Link
        to={href}
        className={cn(
          chromeText.xs,
          'inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-edge bg-panel px-2.5 py-1 font-medium text-ink transition-colors hover:border-edge2 hover:bg-panel2',
        )}
      >
        {label}
        <ArrowUpRightIcon aria-hidden="true" className="size-3.5" />
      </Link>
    );
  }
  return (
    <a
      href={href}
      className={cn(
        chromeText.xs,
        'inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-edge bg-panel px-2.5 py-1 font-medium text-ink transition-colors hover:border-edge2 hover:bg-panel2',
      )}
    >
      {label}
      <ArrowUpRightIcon aria-hidden="true" className="size-3.5" />
    </a>
  );
}

function Callouts({ callouts }: { readonly callouts?: readonly AssistantCallout[] | undefined }) {
  if (!callouts || callouts.length === 0) return null;
  return (
    <div aria-label="Anomalies" className="flex flex-col gap-2">
      {callouts.map((callout, index) => {
        const href = safeProposalHref(callout.target_path);
        const tone =
          callout.severity === 'bad' ? 'bad' : callout.severity === 'warn' ? 'warn' : 'muted';
        return (
          <div
            key={`${callout.title}-${index}`}
            className={cn(
              'flex flex-col gap-1.5 rounded-[var(--radius)] border p-3',
              callout.severity === 'bad'
                ? 'border-bad/40 bg-bad/5'
                : callout.severity === 'warn'
                  ? 'border-warn/40 bg-warn/5'
                  : 'border-edge bg-panel2/50',
            )}
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-ink">
                <AlertTriangleIcon aria-hidden="true" className="size-4 shrink-0 text-warn" />
                {callout.title}
              </span>
              <div className="flex items-center gap-1.5">
                {callout.metric && (
                  <Chip tone={tone} icon={null}>
                    {callout.metric}
                  </Chip>
                )}
                {href && <SafeRouteAction href={href} label="Inspect" />}
              </div>
            </div>
            <p className={cn(chromeText.xs, 'm-0 text-ink2')}>{callout.detail}</p>
          </div>
        );
      })}
    </div>
  );
}

function Proposals({
  proposals,
}: {
  readonly proposals?: readonly AssistantProposal[] | undefined;
}) {
  if (!proposals || proposals.length === 0) return null;
  return (
    <div aria-label="Suggested actions" className="flex flex-col gap-2">
      {proposals.map((proposal, index) => {
        const href = safeProposalHref(proposal.target_path, proposal.prefill);
        const entries = Object.entries(proposal.prefill ?? {});
        return (
          <div
            key={`${proposal.title}-${index}`}
            className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2/60 p-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-semibold text-ink">{proposal.title}</span>
                <Chip tone="muted" icon={null}>
                  Draft · not executed
                </Chip>
                {proposal.entity && (
                  <Chip tone="muted" icon={null}>
                    {proposal.entity}
                  </Chip>
                )}
              </div>
              {href && <SafeRouteAction href={href} label="Open draft" />}
            </div>
            <p className={cn(chromeText.xs, 'm-0 text-ink2')}>{proposal.description}</p>
            {entries.length > 0 && (
              <dl className="m-0 flex flex-wrap gap-x-4 gap-y-1">
                {entries.map(([k, v]) => (
                  <div key={k} className={cn(chromeText.xs, 'inline-flex gap-1 text-ink3')}>
                    <dt className="font-medium text-ink2">{k}:</dt>
                    <dd className="m-0">{v}</dd>
                  </div>
                ))}
              </dl>
            )}
          </div>
        );
      })}
    </div>
  );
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
          const prefix = step.tool === 'ml_predictions' ? 'ML · ' : '';
          return (
            <li key={`${step.tool}-${index}`}>
              <Chip tone={stepTone(step)} icon={null}>
                {detail ? `${prefix}${step.title} · ${detail}` : `${prefix}${step.title}`}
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
  const status = useReviewResource('ai:assistant', (signal) => fetchAssistantStatus(signal));
  const session = useErpSession();
  const epoch = session.status === 'ready' ? session.epoch : null;
  const topics = status.data?.topics.map((topic) => topic.name).sort();
  return (
    <AssistantSession
      key={JSON.stringify([epoch, status.data?.available, topics])}
      status={status}
    />
  );
}

function AssistantSession({ status }: { readonly status: ErpResource<AssistantStatus> }) {
  const [exchanges, setExchanges] = useState<readonly Exchange[]>([]);
  const [draft, setDraft] = useState('');
  const inFlight = useRef<AbortController | null>(null);
  /** Requests whose conversation was cleared while they ran. */
  const discarded = useRef(new WeakSet<AbortController>());
  const nextId = useRef(1);
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);

  const pending = exchanges.some((exchange) => !exchange.answer && !exchange.error);
  const remaining = MAX_QUESTION_BYTES - byteLength(draft);
  const tooLong = remaining < 0;
  const statusError = status.lastError ?? status.error;
  const ready = Boolean(status.data?.available && !status.loading && !statusError);
  const canAsk = ready && draft.trim() !== '' && !tooLong && !pending;

  useEffect(() => () => inFlight.current?.abort(), []);
  useEffect(() => {
    endRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [exchanges]);

  const ask = async (text: string, fromDraft = false) => {
    const question = text.trim();
    if (!ready || !question || pending || inFlight.current || byteLength(text) > MAX_QUESTION_BYTES)
      return;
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
    if (fromDraft) setDraft('');
    inputRef.current?.focus({ preventScroll: true });
    const controller = new AbortController();
    inFlight.current = controller;
    try {
      const answer = await askAssistant(conversationFor(history, question), controller.signal);
      controller.signal.throwIfAborted();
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

  const stop = () => {
    inFlight.current?.abort();
    inputRef.current?.focus();
  };
  const startOver = () => {
    if (inFlight.current) discarded.current.add(inFlight.current);
    inFlight.current?.abort();
    inFlight.current = null;
    setExchanges([]);
    setDraft('');
    inputRef.current?.focus();
  };
  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void ask(draft, true);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    void ask(draft, true);
  };

  const info = status.data;
  const unavailable = info && !info.available ? UNAVAILABLE[info.reason ?? ''] : undefined;
  const starters = info?.available ? starterQuestions(info.topics) : [];

  return (
    <ErpPage
      size="default"
      icon={SparklesIcon}
      eyebrow="Overview"
      title="Assistant"
      description={info?.available ? 'Ask about your sales, cash, customers and stock.' : ''}
      actions={
        info?.available && (exchanges.length > 0 || draft !== '') ? (
          <Btn icon={<RotateCcwIcon className="size-3.5" />} onClick={startOver}>
            New conversation
          </Btn>
        ) : undefined
      }
    >
      <ErpStack>
        {statusError && (
          <LoadFailed
            title="Could not reach the assistant"
            error={statusError}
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
            icon={info.reason === 'no_access' ? <LockIcon /> : <KeyRoundIcon />}
            title={unavailable?.title ?? 'The assistant is not available'}
            hint={unavailable?.hint ?? 'Try again later.'}
          />
        )}
        {info?.available && (
          <>
            {exchanges.length === 0 && (
              <ErpPanel title="Try asking" padded collapsible={false}>
                <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,18rem),1fr))] gap-2">
                  {starters.map((question) => (
                    <Btn
                      key={question}
                      disabled={!ready}
                      className="h-auto min-h-10 min-w-0 justify-start py-2 text-start whitespace-normal"
                      onClick={() => void ask(question)}
                    >
                      {question}
                    </Btn>
                  ))}
                </div>
                <p className={cn(chromeText.sm, 'mt-3 mb-0 text-ink3')}>
                  It can read: {info.topics.map((topic) => topic.title).join(', ')}.
                </p>
              </ErpPanel>
            )}
            <div
              role="log"
              aria-label="Conversation"
              className="flex min-w-0 flex-col gap-3 [overflow-wrap:anywhere]"
            >
              {exchanges.map((exchange) => (
                <ErpPanel key={exchange.id} padded collapsible={false}>
                  <div className="flex flex-col gap-3">
                    <p className="m-0 font-semibold whitespace-pre-wrap text-ink">
                      {exchange.question}
                    </p>
                    {exchange.answer && (
                      <>
                        <p className="m-0 whitespace-pre-wrap text-ink">{exchange.answer.text}</p>
                        <Callouts callouts={exchange.answer.callouts} />
                        <Proposals proposals={exchange.answer.proposals} />
                        <Sources steps={exchange.answer.steps} />
                        <CopyAnswer text={exchange.answer.text} question={exchange.question} />
                        <Btn
                          size="xs"
                          variant="quiet"
                          disabled={pending || draft !== ''}
                          onClick={() => {
                            setDraft(exchange.question);
                            inputRef.current?.focus();
                          }}
                        >
                          Edit question
                        </Btn>
                      </>
                    )}
                    {exchange.error && (
                      <div className="flex flex-wrap items-center gap-2">
                        <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
                          {exchange.error}
                        </p>
                        <Btn
                          disabled={!ready || pending}
                          onClick={() => void ask(exchange.question)}
                        >
                          Ask again
                        </Btn>
                      </div>
                    )}
                    {!exchange.answer && !exchange.error && (
                      <div className="flex flex-wrap items-center gap-2">
                        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
                          Reading your reports…
                        </p>
                        <Btn icon={<SquareIcon className="size-3.5" />} onClick={stop}>
                          Stop
                        </Btn>
                      </div>
                    )}
                  </div>
                </ErpPanel>
              ))}
              <div ref={endRef} />
            </div>
            <ErpPanel padded collapsible={false}>
              <form onSubmit={onSubmit} className="flex flex-col gap-2">
                <TextArea
                  ref={inputRef}
                  className="max-h-56 field-sizing-content"
                  aria-label="Your question"
                  aria-invalid={tooLong || undefined}
                  rows={2}
                  placeholder="Ask about your figures"
                  value={draft}
                  onChange={(event) => setDraft(event.target.value)}
                  onKeyDown={onKeyDown}
                />
                {remaining < 512 && (
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {remaining < 0
                      ? `${-remaining} bytes over the limit`
                      : `${remaining} bytes remaining`}
                  </span>
                )}
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className={cn(chromeText.xs, 'm-0', tooLong ? 'text-bad' : 'text-ink3')}>
                    {tooLong
                      ? 'That question is too long. Shorten it to send it.'
                      : 'It reads your reports as your role sees them and cannot change anything. Conversations are not saved.'}
                  </p>
                  <Btn
                    type="submit"
                    variant="primary"
                    icon={<CornerDownLeftIcon className="size-3.5" />}
                    disabled={!canAsk}
                  >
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
