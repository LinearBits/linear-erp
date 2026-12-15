import { supportKindsFor, type SupportKind } from './supportBoard';

/**
 * The help desk (linear-erp `HelpDesk`): search the knowledge base first,
 * then open a request. A request is a help-desk ticket when tickets are on,
 * else a customer case.
 */
export function requestTarget(
  enabled: ReadonlySet<string> | undefined,
  can: (permission: string) => boolean,
): SupportKind | null {
  return supportKindsFor(enabled, can, 'create')[0] ?? null;
}

export const REQUEST_PRIORITIES = [
  { value: 'low', label: 'Low' },
  { value: 'normal', label: 'Normal' },
  { value: 'high', label: 'High' },
  { value: 'urgent', label: 'Urgent' },
] as const;

export type RequestPriority = (typeof REQUEST_PRIORITIES)[number]['value'];

export interface RequestDraft {
  readonly subject: string;
  readonly details: string;
  readonly priority: RequestPriority;
}

const SUBJECT_MAX = 200;

/** The create payload, or the sentence that says what to fix. */
export function requestPayload(
  draft: RequestDraft,
  now: Date = new Date(),
): { readonly payload: Record<string, unknown> } | { readonly error: string } {
  const subject = draft.subject.trim().replace(/\s+/g, ' ');
  if (subject.length < 3) return { error: 'Say in a few words what you need help with.' };
  if (subject.length > SUBJECT_MAX) {
    return {
      error: `Keep the subject under ${SUBJECT_MAX} characters; put the rest in the details.`,
    };
  }
  const details = draft.details.trim();
  return {
    payload: {
      subject,
      priority: draft.priority,
      channel: 'Help desk',
      opened_at: now.toISOString(),
      ...(details ? { description: details } : {}),
    },
  };
}

/** Search words worth sending: two characters or more, at most five. */
export function searchTerms(query: string): string {
  return query
    .trim()
    .split(/\s+/)
    .filter((word) => word.length >= 2)
    .slice(0, 5)
    .join(' ');
}
