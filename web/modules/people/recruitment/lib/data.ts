import { countStatuses } from '@erp/kit/groupedCounts';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import {
  APPLICATION_FIELDS,
  POSTING_FIELDS,
  STAGES,
  toApplication,
  toPosting,
  type Application,
  type Posting,
  type Stage,
  type StageCounts,
} from './pipeline';
import { parseRubric, type RubricCriterion } from './scorecard';

/** Reads and writes for the recruitment screens. */

const PAGE = 200;

export interface ApplicationSample {
  readonly rows: readonly Application[];
  readonly total: number;
}

/** The newest applications (in `stages` when given), up to one page. */
export async function loadApplications(
  stages: readonly Stage[] | null,
  signal: AbortSignal,
): Promise<ApplicationSample> {
  const page = await listEntities('JobApplication', {
    size: PAGE,
    sort: '-created_at',
    fields: APPLICATION_FIELDS,
    filter: stages ? { status: stages.length === 1 ? stages[0] : { $in: [...stages] } } : {},
    signal,
  });
  return {
    rows: page.items.map(toApplication).filter((a): a is Application => a !== null),
    total: page.total,
  };
}

export async function loadStageCounts(signal: AbortSignal): Promise<StageCounts> {
  const { counts } = await countStatuses(
    'JobApplication',
    STAGES.map((stage) => stage.id),
    signal,
  );
  return counts;
}

export async function loadPostings(signal: AbortSignal): Promise<Posting[]> {
  const page = await listEntities('JobPosting', {
    size: PAGE,
    sort: '-created_at',
    fields: POSTING_FIELDS,
    signal,
  });
  return page.items.map(toPosting).filter((p): p is Posting => p !== null);
}

/* ── Interview rooms (`/api/v1/plugins/recruitment/interview-canvas`) ─────── */

export const INTERVIEW_WS_SUBPROTOCOL = 'linearbits.interview.v1';

export async function fetchInterviewWsTicket(signal?: AbortSignal): Promise<string> {
  const res = unwrapData<{ readonly ticket?: unknown } | null>(
    await erpRequest('/api/v1/plugins/recruitment/interview-canvas/ws-ticket', {
      method: 'POST',
      signal,
    }),
  );
  return typeof res?.ticket === 'string' ? res.ticket : '';
}

const SESSIONS = '/api/v1/plugins/recruitment/interview-canvas/sessions';

export interface InterviewQuestion {
  readonly id: string;
  readonly prompt: string;
  readonly asked: boolean;
}

export interface InterviewSession {
  readonly id: string;
  readonly title: string;
  /** `active` while the room is open, `ended` once closed. */
  readonly status: string;
  readonly jobApplicationId: string;
  readonly guestToken: string;
  readonly guestLinkEnabled: boolean;
  readonly guestLinkExpiresAt: string;
  readonly canvasLocked: boolean;
  readonly canvas: Readonly<Record<string, unknown>>;
  readonly recommendation: string;
  readonly notes: string;
  readonly questions: number;
  readonly questionList: readonly InterviewQuestion[];
  /** The interviewer's private scorecard. */
  readonly rubric: readonly RubricCriterion[];
  readonly createdAt: string;
  readonly updatedAt: string;
  readonly endedAt: string;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function parseQuestions(value: unknown): InterviewQuestion[] {
  if (!Array.isArray(value)) return [];
  return value
    .map((item, index): InterviewQuestion | null => {
      if (typeof item === 'string' && item.trim()) {
        return { id: `q-${index}`, prompt: item.trim(), asked: false };
      }
      if (!item || typeof item !== 'object') return null;
      const rec = item as Record<string, unknown>;
      const prompt = text(rec['prompt']) || text(rec['text']) || text(rec['title']);
      if (!prompt) return null;
      return {
        id: text(rec['id']) || `q-${index}`,
        prompt,
        asked: rec['asked'] === true || rec['done'] === true,
      };
    })
    .filter((q): q is InterviewQuestion => q !== null);
}

function parseCanvas(value: unknown): Readonly<Record<string, unknown>> {
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  return {};
}

function readSession(row: Record<string, unknown>): InterviewSession {
  const questionList = parseQuestions(row['questions']);
  return {
    id: text(row['id']),
    title: text(row['title']) || 'Interview',
    status: text(row['status']) || 'active',
    jobApplicationId: text(row['job_application_id']),
    guestToken: text(row['guest_token']),
    guestLinkEnabled: row['guest_link_enabled'] === true,
    guestLinkExpiresAt: text(row['guest_token_expires_at']),
    canvasLocked: row['canvas_locked'] === true,
    canvas: parseCanvas(row['canvas']),
    recommendation: text(row['recommendation']),
    notes: typeof row['notes'] === 'string' ? row['notes'] : '',
    questions: questionList.length,
    questionList,
    rubric: parseRubric(row['rubric']),
    createdAt: text(row['created_at']),
    updatedAt: text(row['updated_at']),
    endedAt: text(row['ended_at']),
  };
}

function sessionOf(payload: unknown): InterviewSession {
  const row = unwrapData<Record<string, unknown> | null>(payload);
  if (!row || typeof row !== 'object') throw new Error('The server returned no interview.');
  return readSession(row);
}

export async function listInterviewSessions(
  page: number,
  signal: AbortSignal,
): Promise<{ readonly items: readonly InterviewSession[]; readonly hasMore: boolean }> {
  const body = unwrapData<Record<string, unknown> | null>(
    await erpRequest(SESSIONS, { signal, query: { page: String(page) } }),
  );
  const items = Array.isArray(body?.['items']) ? (body['items'] as Record<string, unknown>[]) : [];
  return {
    items: items.filter((r) => r && typeof r === 'object').map(readSession),
    hasMore: body?.['has_more'] === true,
  };
}

export async function getInterviewSession(
  id: string,
  signal: AbortSignal,
): Promise<InterviewSession> {
  return sessionOf(await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}`, { signal }));
}

export async function createInterviewSession(input: {
  readonly title: string;
  readonly jobApplicationId?: string | undefined;
}): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(SESSIONS, {
      method: 'POST',
      body: {
        title: input.title,
        ...(input.jobApplicationId ? { job_application_id: input.jobApplicationId } : {}),
      },
    }),
  );
}

export async function endInterviewSession(id: string): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}/end`, { method: 'POST' }),
  );
}

export async function reopenInterviewSession(id: string): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}/reopen`, { method: 'POST' }),
  );
}

/** Turns the candidate's guest link on or off; off removes guests already in the room. */
export async function setInterviewGuestLink(
  id: string,
  enabled: boolean,
): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { guest_link_enabled: enabled },
    }),
  );
}

/** Saves the scorecard: the rubric criteria and the overall recommendation. */
export async function updateInterviewScorecard(
  id: string,
  rubric: readonly RubricCriterion[],
  recommendation: string,
): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { rubric, recommendation },
    }),
  );
}

/** Rotates the guest token immediately, disconnecting any guest using the old link. */
export async function rotateInterviewToken(id: string): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}/rotate-token`, { method: 'POST' }),
  );
}

/** Updates interview room content: title, canvas snapshot, private notes, question bank, or lock state. */
export async function updateInterviewSession(
  id: string,
  patch: {
    readonly title?: string | undefined;
    readonly canvas?: Readonly<Record<string, unknown>> | undefined;
    readonly questions?: readonly InterviewQuestion[] | undefined;
    readonly notes?: string | undefined;
    readonly canvas_locked?: boolean | undefined;
    readonly guest_link_enabled?: boolean | undefined;
  },
): Promise<InterviewSession> {
  return sessionOf(
    await erpRequest(`${SESSIONS}/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: patch,
    }),
  );
}
