import { addDays, dayOfInstant, isoDayOf } from '@erp/kit/days';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';

/**
 * The hiring pipeline (linear-erp `applicationPipeline`): stages, which moves
 * the UI offers (the server owns the lifecycle; hired is reached only through
 * `hireApplicant`, which creates the employee), and the figures the
 * recruitment hub shows.
 */

export type Stage = 'applied' | 'screening' | 'interview' | 'offer' | 'hired' | 'rejected';

export const STAGES: readonly {
  readonly id: Stage;
  readonly title: string;
  readonly tone: ErpTone;
}[] = [
  { id: 'applied', title: 'Applied', tone: 'neutral' },
  { id: 'screening', title: 'Screening', tone: 'accent' },
  { id: 'interview', title: 'Interview', tone: 'accent' },
  { id: 'offer', title: 'Offer', tone: 'warn' },
  { id: 'hired', title: 'Hired', tone: 'good' },
  { id: 'rejected', title: 'Rejected', tone: 'bad' },
];

/** Stages a candidate is still moving through. */
export const OPEN_STAGES: readonly Stage[] = ['applied', 'screening', 'interview', 'offer'];

const MOVES: Readonly<Record<Stage, readonly Stage[]>> = {
  applied: ['screening', 'interview', 'rejected'],
  screening: ['interview', 'offer', 'rejected'],
  interview: ['offer', 'rejected'],
  offer: ['hired', 'rejected'],
  rejected: ['applied'],
  hired: [],
};

function isStage(value: string): value is Stage {
  return Object.hasOwn(MOVES, value);
}

function stageMeta(stage: string) {
  return STAGES.find((s) => s.id === stage);
}

export function stageTitle(stage: string): string {
  return stageMeta(stage)?.title ?? stage;
}

/** The chip tone a stage shows in: a neutral stage reads muted. */
export function stageChipTone(stage: string): 'muted' | Exclude<ErpTone, 'neutral'> {
  const tone = stageMeta(stage)?.tone;
  return !tone || tone === 'neutral' ? 'muted' : tone;
}

/** The stage a card may move to from `from`; null when the move is not offered. */
export function moveTarget(from: string, to: string): Stage | null {
  return isStage(from) && isStage(to) && MOVES[from].includes(to) ? to : null;
}

export function canMoveApplication(from: string, to: string): boolean {
  return moveTarget(from, to) !== null;
}

/** Screening and interview candidates can get an interview room. */
export function canOpenInterview(status: string): boolean {
  return status === 'screening' || status === 'interview';
}

export function interviewTitleFor(candidate: string): string {
  const name = candidate.trim();
  return name ? `Interview — ${name}` : 'Interview';
}

export const APPLICATION_FIELDS = [
  'id',
  'candidate_name',
  'candidate_email',
  'job_posting_id',
  'status',
  'applied_date',
  'created_at',
  'updated_at',
  'employee_id',
  'external_source',
  'external_id',
  'resume_url',
] as const;

export const POSTING_FIELDS = [
  'id',
  'name',
  'department',
  'location',
  'status',
  'posted_date',
  'closing_date',
  'employment_type',
] as const;

export interface Application {
  readonly id: string;
  readonly candidate: string;
  readonly email: string;
  readonly postingId: string;
  readonly status: Stage;
  readonly appliedDate: string | null;
  readonly createdAt: string;
  readonly updatedAt: string;
  /** Mirrored from a Linear Jobs application (`external_source = 'linear_jobs'`). */
  readonly fromLinearJobs: boolean;
  /** The applicant in Linear Jobs, when the mirror left a same-origin `/jobs/` path. */
  readonly jobsHref: string | null;
}

export interface Posting {
  readonly id: string;
  readonly name: string;
  readonly department: string;
  readonly location: string;
  readonly status: string;
  readonly postedDate: string | null;
  readonly closingDate: string | null;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

const LINEAR_JOBS_SOURCE = 'linear_jobs';

/**
 * Where a record came from in Linear Jobs: null for a record entered in the
 * ERP, else the way back to its applicant — only a same-origin `/jobs/` path,
 * never an absolute or protocol-relative URL.
 */
export function linearJobsOrigin(record: ErpRecord): { readonly href: string | null } | null {
  if (text(record['external_source']) !== LINEAR_JOBS_SOURCE) return null;
  const url = text(record['resume_url']);
  return { href: url.startsWith('/jobs/') ? url : null };
}

export function toApplication(record: ErpRecord): Application | null {
  const id = text(record.id);
  const status = text(record['status']) || 'applied';
  if (!id || !isStage(status)) return null;
  const origin = linearJobsOrigin(record);
  return {
    id,
    candidate: text(record['candidate_name']) || 'Unnamed candidate',
    email: text(record['candidate_email']),
    postingId: text(record['job_posting_id']),
    status,
    appliedDate: isoDayOf(record['applied_date']) ?? dayOfInstant(record['created_at']),
    createdAt: text(record['created_at']),
    updatedAt: text(record['updated_at']),
    fromLinearJobs: origin !== null,
    jobsHref: origin?.href ?? null,
  };
}

export function toPosting(record: ErpRecord): Posting | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    name: text(record['name']) || 'Untitled role',
    department: text(record['department']),
    location: text(record['location']),
    status: text(record['status']) || 'draft',
    postedDate: isoDayOf(record['posted_date']),
    closingDate: isoDayOf(record['closing_date']),
  };
}

export type StageCounts = Readonly<Record<Stage, number>>;

export function emptyCounts(): Record<Stage, number> {
  return { applied: 0, screening: 0, interview: 0, offer: 0, hired: 0, rejected: 0 };
}

export function countByStage(apps: readonly Application[]): StageCounts {
  const counts = emptyCounts();
  for (const app of apps) counts[app.status] += 1;
  return counts;
}

export function inPipeline(counts: StageCounts): number {
  return OPEN_STAGES.reduce((sum, stage) => sum + counts[stage], 0);
}

/** Hired out of every decided application (hired or rejected), 0–1; null before any decision. */
export function hireRate(counts: StageCounts): number | null {
  const decided = counts.hired + counts.rejected;
  return decided > 0 ? counts.hired / decided : null;
}

export interface FunnelStep {
  readonly stage: Stage;
  readonly title: string;
  readonly count: number;
  /** Share of the stage before, 0–1; null for the first stage or after an empty one. */
  readonly ofPrevious: number | null;
}

const FUNNEL: readonly Stage[] = [...OPEN_STAGES, 'hired'];

/** The open stages then hired, each with its conversion from the stage before. */
export function stageFunnel(counts: StageCounts): FunnelStep[] {
  let previous = 0;
  return FUNNEL.map((stage) => {
    const count = counts[stage];
    const step = {
      stage,
      title: stageTitle(stage),
      count,
      ofPrevious: previous > 0 ? count / previous : null,
    };
    previous = count;
    return step;
  });
}

/** Applications per posting: still in the pipeline, and all. */
export function perPosting(
  apps: readonly Application[],
): Map<string, { open: number; total: number }> {
  const out = new Map<string, { open: number; total: number }>();
  for (const app of apps) {
    const entry = out.get(app.postingId) ?? { open: 0, total: 0 };
    entry.total += 1;
    if ((OPEN_STAGES as readonly string[]).includes(app.status)) entry.open += 1;
    out.set(app.postingId, entry);
  }
  return out;
}

/** Open postings closing within `days` of `today` (soonest first); past closing dates count as closing now. */
export function closingSoon(postings: readonly Posting[], today: string, days: number): Posting[] {
  const until = addDays(today, days);
  return postings
    .filter((p) => p.status === 'active' && p.closingDate && p.closingDate <= until)
    .sort((a, b) => (a.closingDate ?? '').localeCompare(b.closingDate ?? ''));
}
