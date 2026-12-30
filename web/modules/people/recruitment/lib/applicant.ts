import type { ApplicantHandoff } from '@/lib/resume/applicantHandoff';
import { isIsoDay } from '@erp/kit/days';

/** The `JobApplication` fields an applicant form fills (`backend/erp/docs/entity-schemas.json`). */
export interface ApplicantDraft {
  candidate_name: string;
  candidate_email: string;
  job_posting_id: string;
  applied_date: string;
  resume_url: string;
  description: string;
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** An http(s) URL for a link as written on a résumé (`mayachen.dev` → `https://mayachen.dev/`), or null. */
export function safeWebLink(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    const candidate = /^https?:\/\//i.test(trimmed)
      ? trimmed
      : trimmed.startsWith('//')
        ? `https:${trimmed}`
        : `https://${trimmed}`;
    const url = new URL(candidate);
    return (url.protocol === 'http:' || url.protocol === 'https:') &&
      url.hostname.includes('.') &&
      !url.username &&
      !url.password
      ? url.href
      : null;
  } catch {
    return null;
  }
}

/** The form's starting values for a résumé handed over by the résumé parser. */
export function applicantDraft(handoff: ApplicantHandoff, today: string): ApplicantDraft {
  return {
    candidate_name: handoff.candidateName.trim(),
    candidate_email: handoff.candidateEmail.trim().toLowerCase(),
    job_posting_id: '',
    applied_date: today,
    resume_url: '',
    description: handoff.notes.trim(),
  };
}

/** The hand-off's links that the server would accept as a résumé link. */
export function resumeLinkOptions(handoff: ApplicantHandoff): string[] {
  return [
    ...new Set(
      handoff.resumeLinks.map(safeWebLink).filter((link): link is string => Boolean(link)),
    ),
  ];
}

/**
 * The create body, or the first problem the server would refuse it for and the
 * field it belongs to: a name, a valid email, and an opening are required; the
 * résumé link must be http(s).
 */
export function applicantPayload(
  draft: ApplicantDraft,
):
  | { readonly body: Record<string, string> }
  | { readonly error: string; readonly field: keyof ApplicantDraft } {
  const name = draft.candidate_name.trim();
  const email = draft.candidate_email.trim().toLowerCase();
  if (!name) return { error: 'Add the candidate’s name.', field: 'candidate_name' };
  if (!EMAIL.test(email)) {
    return { error: 'Add a valid email address for the candidate.', field: 'candidate_email' };
  }
  if (!draft.job_posting_id) {
    return { error: 'Choose the opening this application is for.', field: 'job_posting_id' };
  }
  const body: Record<string, string> = {
    candidate_name: name,
    candidate_email: email,
    job_posting_id: draft.job_posting_id,
  };
  if (draft.applied_date && !isIsoDay(draft.applied_date))
    return { error: 'Enter a valid application date.', field: 'applied_date' };
  if (draft.applied_date) body['applied_date'] = draft.applied_date;
  const link = draft.resume_url.trim();
  if (link) {
    const url = safeWebLink(link);
    if (!url) {
      return { error: 'The résumé link must be a web address (https://…).', field: 'resume_url' };
    }
    body['resume_url'] = url;
  }
  const notes = draft.description.trim();
  if (notes) body['description'] = notes;
  return { body };
}
