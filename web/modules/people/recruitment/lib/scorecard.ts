/**
 * The interviewer's private scorecard on an interview room (linear-erp
 * `InterviewerRail` rubric): criteria scored 1–5 (0 = not scored yet) with a
 * comment each, and an overall recommendation. Stored on the session as
 * `rubric` (JSON array) and `recommendation`.
 */

export interface RubricCriterion {
  readonly id: string;
  readonly label: string;
  /** 0 = not scored, else 1–5. */
  readonly score: number;
  readonly comment: string;
}

export const MAX_SCORE = 5;
const MAX_LABEL = 80;
const MAX_COMMENT = 500;

export const RECOMMENDATIONS = [
  { value: 'strong_hire', label: 'Strong hire', tone: 'good' },
  { value: 'hire', label: 'Hire', tone: 'good' },
  { value: 'lean_hire', label: 'Lean hire', tone: 'warn' },
  { value: 'no_hire', label: 'No hire', tone: 'bad' },
] as const;

export type Recommendation = (typeof RECOMMENDATIONS)[number]['value'] | '';

export function recommendationOf(value: unknown): Recommendation {
  return RECOMMENDATIONS.some((r) => r.value === value) ? (value as Recommendation) : '';
}

export function recommendationLabel(value: string): string {
  return RECOMMENDATIONS.find((r) => r.value === value)?.label ?? '';
}

const DEFAULT_LABELS = [
  'Problem solving',
  'Communication',
  'Code quality',
  'Technical depth',
  'Culture add',
];

export function defaultRubric(newId: () => string): RubricCriterion[] {
  return DEFAULT_LABELS.map((label) => ({ id: newId(), label, score: 0, comment: '' }));
}

function clampScore(value: unknown): number {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isInteger(n) && n >= 0 && n <= MAX_SCORE ? n : 0;
}

/** The stored rubric, read defensively: bad entries are dropped, ids filled in. */
export function parseRubric(raw: unknown): RubricCriterion[] {
  if (!Array.isArray(raw)) return [];
  const out: RubricCriterion[] = [];
  const seen = new Set<string>();
  raw.forEach((entry, index) => {
    if (!entry || typeof entry !== 'object') return;
    const row = entry as Record<string, unknown>;
    const label = typeof row['label'] === 'string' ? row['label'].trim().slice(0, MAX_LABEL) : '';
    if (!label) return;
    let id = typeof row['id'] === 'string' && row['id'] ? row['id'] : `c${index}`;
    if (seen.has(id)) id = `${id}-${index}`;
    seen.add(id);
    out.push({
      id,
      label,
      score: clampScore(row['score']),
      comment: typeof row['comment'] === 'string' ? row['comment'].slice(0, MAX_COMMENT) : '',
    });
  });
  return out;
}

/** Picking the score a criterion already has clears it. */
export function setScore(
  rubric: readonly RubricCriterion[],
  id: string,
  score: number,
): RubricCriterion[] {
  return rubric.map((c) =>
    c.id === id ? { ...c, score: c.score === score ? 0 : clampScore(score) } : c,
  );
}

export function setComment(
  rubric: readonly RubricCriterion[],
  id: string,
  comment: string,
): RubricCriterion[] {
  return rubric.map((c) => (c.id === id ? { ...c, comment: comment.slice(0, MAX_COMMENT) } : c));
}

/** Adds a criterion unless the label is blank or already on the card (any case). */
export function addCriterion(
  rubric: readonly RubricCriterion[],
  label: string,
  id: string,
): RubricCriterion[] {
  const name = label.trim().slice(0, MAX_LABEL);
  if (!name || rubric.some((c) => c.label.toLowerCase() === name.toLowerCase())) return [...rubric];
  return [...rubric, { id, label: name, score: 0, comment: '' }];
}

export function removeCriterion(rubric: readonly RubricCriterion[], id: string): RubricCriterion[] {
  return rubric.filter((c) => c.id !== id);
}

export interface ScoreSummary {
  /** Mean of the scored criteria, one decimal; null before any score. */
  readonly average: number | null;
  readonly scored: number;
  readonly total: number;
}

export function summarizeRubric(rubric: readonly RubricCriterion[]): ScoreSummary {
  const scored = rubric.filter((c) => c.score > 0);
  const average =
    scored.length > 0
      ? Math.round((scored.reduce((sum, c) => sum + c.score, 0) / scored.length) * 10) / 10
      : null;
  return { average, scored: scored.length, total: rubric.length };
}

/** Whether the card differs from what is stored (order, scores, comments, recommendation). */
export function scorecardChanged(
  saved: { readonly rubric: readonly RubricCriterion[]; readonly recommendation: string },
  draft: { readonly rubric: readonly RubricCriterion[]; readonly recommendation: string },
): boolean {
  return (
    saved.recommendation !== draft.recommendation ||
    JSON.stringify(saved.rubric) !== JSON.stringify(draft.rubric)
  );
}

/**
 * What the stored card holds, as one comparable string: it changes when the
 * criteria or the recommendation do, not when notes or the canvas are saved.
 */
export function scorecardRevision(card: {
  readonly rubric: readonly RubricCriterion[];
  readonly recommendation: string;
}): string {
  return JSON.stringify([card.recommendation, card.rubric]);
}

const utcDay = (stamp: string) => /^\d{4}-\d{2}-\d{2}/.exec(stamp)?.[0] ?? '';

/** Rooms grouped by the day they were opened (newest day first); `dayOf` picks the calendar day. */
export function sessionsByDay<T extends { readonly createdAt: string }>(
  sessions: readonly T[],
  dayOf: (createdAt: string) => string = utcDay,
): { readonly day: string; readonly sessions: readonly T[] }[] {
  const days = new Map<string, T[]>();
  for (const session of sessions) {
    const day = session.createdAt ? dayOf(session.createdAt) : '';
    if (!day) continue;
    const list = days.get(day) ?? [];
    list.push(session);
    days.set(day, list);
  }
  return [...days.entries()]
    .sort(([a], [b]) => b.localeCompare(a))
    .map(([day, list]) => ({ day, sessions: list }));
}
