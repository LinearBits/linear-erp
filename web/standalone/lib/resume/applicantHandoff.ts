import { pagePath } from '../navigation/appRoute';

export interface ApplicantHandoff {
  readonly candidateName: string;
  readonly candidateEmail: string;
  readonly notes: string;
  readonly resumeLinks: readonly string[];
  readonly source: string;
}

const STORAGE_KEY = 'linearbits.applicant-handoff.v1';
const MAX_AGE_MS = 30 * 60 * 1000;

export function applicantIntakeHref(): string {
  return `${pagePath('erp')}/recruitment/intake`;
}

function storage(): Storage | null {
  try {
    return typeof window === 'undefined' ? null : window.sessionStorage;
  } catch {
    return null;
  }
}

export function stashApplicantHandoff(handoff: ApplicantHandoff, now = Date.now()): boolean {
  const store = storage();
  if (!store) return false;
  try {
    store.setItem(STORAGE_KEY, JSON.stringify({ at: now, handoff }));
    return true;
  } catch {
    return false;
  }
}

function text(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

export function readApplicantHandoff(now = Date.now()): ApplicantHandoff | null {
  const raw = storage()?.getItem(STORAGE_KEY);
  if (!raw) return null;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object') return null;
    const { at, handoff } = parsed as { at?: unknown; handoff?: unknown };
    if (typeof at !== 'number' || now - at > MAX_AGE_MS || now < at) return null;
    if (!handoff || typeof handoff !== 'object') return null;
    const value = handoff as Record<string, unknown>;
    const links = Array.isArray(value['resumeLinks']) ? value['resumeLinks'] : [];
    return {
      candidateName: text(value['candidateName']),
      candidateEmail: text(value['candidateEmail']),
      notes: text(value['notes']),
      resumeLinks: links.filter((link): link is string => typeof link === 'string'),
      source: text(value['source']),
    };
  } catch {
    return null;
  }
}

export function clearApplicantHandoff(): void {
  try {
    storage()?.removeItem(STORAGE_KEY);
  } catch {
    // Ignore storage removal errors.
  }
}

export function takeApplicantHandoff(now = Date.now()): ApplicantHandoff | null {
  const handoff = readApplicantHandoff(now);
  clearApplicantHandoff();
  return handoff;
}
