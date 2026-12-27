/** What of a workflow runs now, in words: people ask "is it on?" and "is it my version?". */

export interface PublicationState {
  readonly enabled: boolean;
  /** The number of the published version; 0 when it was never published. */
  readonly version: number;
  /** What is saved or typed here differs from the published version. */
  readonly changed: boolean;
  /** A version waits for somebody to approve it. */
  readonly pending: boolean;
}

export interface PublicationWords {
  readonly label: string;
  readonly detail: string;
  readonly tone: 'default' | 'good' | 'warn';
  /** What is saved here does not run until it is published. */
  readonly waits: boolean;
}

export function publicationWords({
  enabled,
  version,
  changed,
  pending,
}: PublicationState): PublicationWords {
  if (pending)
    return {
      label: 'Waits for approval',
      tone: 'warn',
      waits: true,
      detail:
        enabled && version > 0
          ? `Version ${version} keeps running until somebody approves the change.`
          : 'A version waits until somebody approves it.',
    };
  if (version === 0)
    return enabled
      ? {
          label: 'Runs what is saved',
          tone: 'warn',
          waits: false,
          detail: 'It was never published. Publish it to keep what runs apart from your changes.',
        }
      : {
          label: 'Draft',
          tone: 'default',
          waits: true,
          detail: 'Nothing starts it yet. Publish it, then turn it on.',
        };
  if (!enabled)
    return {
      label: `Version ${version}, turned off`,
      tone: 'warn',
      waits: changed,
      detail: 'Nothing starts it until you turn it on.',
    };
  return {
    label: `Version ${version} runs`,
    tone: 'good',
    waits: changed,
    detail: changed ? 'Your changes run once you publish them.' : '',
  };
}

/** What turning a workflow on makes run, said after the switch. */
export function turnedOnWords({
  version,
  changed,
  unsaved,
}: {
  readonly version: number;
  readonly changed: boolean;
  readonly unsaved: boolean;
}): string {
  if (version > 0)
    return changed || unsaved
      ? `The workflow is on and runs version ${version}. Your changes run once you publish them.`
      : `The workflow is on and runs version ${version}.`;
  return unsaved
    ? 'The workflow is on and runs what was saved last. Save to run your changes too.'
    : 'The workflow is on and runs what is saved.';
}

/** What of a workflow runs, as far as the list knows: it does not say which version it is. */
export function listedWords({
  enabled,
  publishedRevisionId,
  status,
  waits = false,
}: {
  readonly enabled: boolean;
  readonly publishedRevisionId?: string | undefined;
  readonly status?: string | undefined;
  /** A version waits for somebody to approve it. */
  readonly waits?: boolean | undefined;
}): Pick<PublicationWords, 'label' | 'detail' | 'tone'> {
  if (waits)
    return {
      ...publicationWords({ enabled, version: 0, changed: true, pending: true }),
      ...(enabled && publishedRevisionId
        ? { detail: 'The version published last keeps running until somebody approves the change.' }
        : {}),
    };
  if (!publishedRevisionId)
    return publicationWords({ enabled, version: 0, changed: true, pending: false });
  return status === 'draft'
    ? {
        label: 'Changes not published',
        tone: 'warn',
        detail: 'The version published last runs until the changes are published.',
      }
    : { label: 'Published', tone: 'good', detail: '' };
}
