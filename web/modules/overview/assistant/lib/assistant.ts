import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';

/** One thing the assistant can look up for the signed-in person. */
export interface AssistantTopic {
  readonly name: string;
  readonly title: string;
}

/** Whether the assistant can answer the signed-in person, and about what. */
export interface AssistantStatus {
  readonly available: boolean;
  /** `not_configured`: the server has no Claude key. `no_access`: the role reads none of the topics. */
  readonly reason?: string | undefined;
  readonly topics: readonly AssistantTopic[];
}

/** One lookup the assistant made to answer. */
export interface AssistantStep {
  readonly tool: string;
  readonly title: string;
  readonly input?: Readonly<Record<string, unknown>> | undefined;
  readonly ok: boolean;
  readonly error?: string | undefined;
  /** The result was too long to read whole: its lists were cut. */
  readonly partial?: boolean | undefined;
}

export interface AssistantCallout {
  readonly title: string;
  readonly detail: string;
  readonly severity: 'info' | 'warn' | 'bad';
  readonly metric?: string | undefined;
  readonly target_path?: string | undefined;
}

export interface AssistantProposal {
  readonly title: string;
  readonly description: string;
  readonly entity?: string | undefined;
  readonly target_path: string;
  readonly prefill?: Readonly<Record<string, string>> | undefined;
}

export interface AssistantAnswer {
  readonly text: string;
  readonly model: string;
  readonly provider: string;
  readonly steps: readonly AssistantStep[];
  readonly callouts?: readonly AssistantCallout[] | undefined;
  readonly proposals?: readonly AssistantProposal[] | undefined;
}

const SAFE_ERP_PATH = /^\/erp\/[a-z0-9][a-z0-9/_-]{0,120}$/;

/** Returns a safe relative ERP href with optional prefill params, or null when invalid. */
export function safeProposalHref(
  targetPath: string | undefined,
  prefill?: Readonly<Record<string, string>>,
): string | null {
  if (!targetPath) return null;
  const trimmed = targetPath.trim();
  if (trimmed.includes('..') || trimmed.includes('//') || !SAFE_ERP_PATH.test(trimmed)) {
    return null;
  }
  if (!prefill || Object.keys(prefill).length === 0) return trimmed;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(prefill).slice(0, 12)) {
    const key = k.trim();
    if (key && /^[a-zA-Z0-9_]+$/.test(key)) params.set(key, v);
  }
  const qs = params.toString();
  return qs ? `${trimmed}?${qs}` : trimmed;
}

export interface ChatTurn {
  readonly role: 'user' | 'assistant';
  readonly content: string;
}

/** The server's limits (`modules/ai`): bytes of UTF-8 per message, messages per conversation. */
export const MAX_QUESTION_BYTES = 4096;
export const MAX_ANSWER_BYTES = 16 * 1024;
export const MAX_MESSAGES = 40;
/** Kept well under the server's 256 KB body limit, JSON overhead included. */
const MAX_CONVERSATION_BYTES = 200 * 1024;

const ASSISTANT_PATH = '/api/v1/ai/assistant';

/**
 * How long to wait for an answer. The server works on one for up to its AI
 * timeout (120 s by default), far past the client's default for a request.
 */
const AI_REQUEST_TIMEOUT_MS = 130_000;

// The ERP answers in a `{ data }` envelope, which `erpRequest` hands back whole.

export async function fetchAssistantStatus(signal?: AbortSignal): Promise<AssistantStatus> {
  return unwrapData<AssistantStatus>(await erpRequest(ASSISTANT_PATH, { signal }));
}

export async function askAssistant(
  messages: readonly ChatTurn[],
  signal?: AbortSignal,
): Promise<AssistantAnswer> {
  return unwrapData<AssistantAnswer>(
    await erpRequest(ASSISTANT_PATH, {
      method: 'POST',
      body: { messages },
      read: true,
      signal,
      timeoutMs: AI_REQUEST_TIMEOUT_MS,
    }),
  );
}

const encoder = new TextEncoder();

export function byteLength(text: string): number {
  return encoder.encode(text).length;
}

/** `text` cut to at most `limit` bytes of UTF-8, never through a character. */
export function clipBytes(text: string, limit: number): string {
  if (byteLength(text) <= limit) return text;
  let bytes = 0;
  let out = '';
  for (const char of text) {
    bytes += byteLength(char);
    if (bytes > limit) break;
    out += char;
  }
  return out;
}

/**
 * The conversation to send with a question: the answered exchanges so far and
 * the question, within the server's limits. The oldest exchanges are left out
 * first, and the conversation always starts with a question.
 */
export function conversationFor(
  history: readonly ChatTurn[],
  question: string,
): readonly ChatTurn[] {
  const turns: ChatTurn[] = [
    ...history.map((turn) =>
      turn.role === 'assistant'
        ? { role: turn.role, content: clipBytes(turn.content, MAX_ANSWER_BYTES) }
        : turn,
    ),
    { role: 'user', content: question },
  ];
  let start = Math.max(0, turns.length - MAX_MESSAGES);
  // The server takes a body of 256 KB: the oldest exchanges go first.
  const size = (from: number) =>
    turns.slice(from).reduce((bytes, turn) => bytes + byteLength(turn.content) + 64, 0);
  while (start < turns.length - 1 && size(start) > MAX_CONVERSATION_BYTES) start += 1;
  while (start < turns.length - 1 && turns[start]?.role !== 'user') start += 1;
  return turns.slice(start);
}

/** A first question per topic, the most useful ones first. */
const STARTERS: readonly (readonly [topic: string, question: string])[] = [
  ['ml_predictions', 'Spot any ML anomalies, churn risks, or unusual scores right now?'],
  ['collections_worklist', 'Which customers should we chase for payment first?'],
  ['cash_forecast', 'Will we run short of cash in the next 13 weeks?'],
  ['sales_analytics', 'Compare this month’s sales with stock risks and unpaid invoices.'],
  ['customer_insights', 'Which good customers are slipping away?'],
  ['replenishment_plan', 'What do we need to order this week?'],
  ['profit_and_loss', 'What was our profit last month, and what drove it?'],
  ['low_stock', 'What is running out of stock?'],
  ['receivables_aging', 'How much are we owed, and how old is it?'],
  ['payables_aging', 'Which supplier bills are overdue?'],
  ['budget_vs_actual', 'Where are we over budget this year?'],
  ['inventory_valuation', 'How much money is tied up in stock?'],
  ['tax_summary', 'How much tax do we owe for last quarter?'],
];

/** Questions to start from, for the topics this person can ask about. */
export function starterQuestions(topics: readonly AssistantTopic[], limit = 4): readonly string[] {
  const offered = new Set(topics.map((topic) => topic.name));
  return STARTERS.filter(([topic]) => offered.has(topic))
    .slice(0, limit)
    .map(([, question]) => question);
}

const INPUT_LABELS: Readonly<Record<string, string>> = {
  date_from: 'from',
  date_to: 'to',
  weeks: 'weeks',
  days: 'days',
  limit: 'first',
  product_limit: 'products',
  fiscal_year: 'year',
  service_level: 'service level %',
  review_days: 'review days',
  cycle_days: 'cycle days',
  collection_slip_days: 'days late',
  overdue_collection_percent: 'overdue counted %',
  by_product: 'by product',
};

/** What a lookup was asked for, in a few words ("from 2026-11-01 · to 2026-11-30"). */
export function stepDetail(step: AssistantStep): string {
  return Object.entries(step.input ?? {})
    .filter(([, value]) => ['string', 'number', 'boolean'].includes(typeof value))
    .map(([key, value]) => {
      const label = INPUT_LABELS[key] ?? key.replaceAll('_', ' ');
      return value === true ? label : `${label} ${String(value)}`;
    })
    .join(' · ');
}

function reasonOf(error: unknown): string | undefined {
  if (!(error instanceof ErpApiError)) return undefined;
  const details = error.details;
  if (details && typeof details === 'object' && 'reason' in details) {
    const reason = (details as { readonly reason?: unknown }).reason;
    return typeof reason === 'string' ? reason : undefined;
  }
  return undefined;
}

/** What to tell the person when a question got no answer. */
export function assistantError(error: unknown): string {
  switch (reasonOf(error)) {
    case 'refused':
      return 'The assistant declined to answer that. Try asking it another way.';
    case 'not_configured':
      return 'The assistant is not set up on this server.';
    case 'no_access':
      return 'Your role has no access to the reports the assistant answers from.';
    default:
  }
  if (error instanceof ErpApiError && error.status === 429) {
    return 'The assistant is busy, or this workspace has used its AI budget for the month. Try again later.';
  }
  if (error instanceof Error && error.message.trim()) return error.message;
  return 'The assistant could not answer. Try again.';
}
