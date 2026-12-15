import { erpModulePath } from '@erp/erpPaths';

/** Where the recruitment screens live, and the deep links between them. */

export type RecruitmentScreen = 'pipeline' | 'interviews' | 'openings' | 'applications';

export function recruitmentPath(screen?: RecruitmentScreen): string {
  return erpModulePath('recruitment', screen);
}

/** A recruitment list with its create form open (`?new=1`). */
export function newRecordLink(screen: 'openings' | 'applications'): string {
  return `${recruitmentPath(screen)}?new=1`;
}

/** The application's record sheet on the applications list. */
export function applicationLink(id: string): string {
  return `${recruitmentPath('applications')}?record=${encodeURIComponent(id)}`;
}

/** The pipeline board narrowed to one opening. */
export function pipelineLink(openingId: string): string {
  return `${recruitmentPath('pipeline')}?opening=${encodeURIComponent(openingId)}`;
}

/** The interviews list with one room's detail open. */
export function interviewLink(sessionId: string): string {
  return `${recruitmentPath('interviews')}?session=${encodeURIComponent(sessionId)}`;
}

/** The interviewer's live room. */
export function interviewRoomLink(sessionId: string): string {
  return erpModulePath('recruitment', `interviews/${encodeURIComponent(sessionId)}/canvas`);
}

/** The candidate's guest link into a room; empty without a token. */
export function guestInviteUrl(
  token: string,
  origin: string = typeof window === 'undefined' ? '' : window.location.origin,
): string {
  return token ? `${origin}/erp/interview/${encodeURIComponent(token)}` : '';
}

/** A `?page=` value as a page number: 1 unless it is a whole number above 1. */
export function pageParam(raw: string | null): number {
  const page = raw === null ? Number.NaN : Number(raw);
  return Number.isInteger(page) && page > 1 ? page : 1;
}

/** A failed request's message, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
