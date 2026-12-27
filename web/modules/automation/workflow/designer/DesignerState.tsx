import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { PublicationWords } from '../lib/publication';
import { saveState } from './canvasHelpers';

/** Beside the workflow's name: what of it runs now, and whether what is on the canvas is kept. */
export function DesignerState({
  runs,
  pending,
  onVersions,
  ...draft
}: {
  /** What of the workflow runs now. */
  readonly runs: PublicationWords;
  /** A version waits for somebody to approve it. */
  readonly pending: boolean;
  readonly editable: boolean;
  readonly conflict: boolean;
  readonly dirty: boolean;
  /** What is saved is not what was published last. */
  readonly unpublished: boolean;
  readonly onVersions: () => void;
}) {
  const state = saveState(draft);
  const chip = (
    <Chip tone={runs.tone} icon={null}>
      {runs.label}
    </Chip>
  );
  return (
    <span aria-live="polite" className="flex flex-wrap items-center gap-1.5">
      {pending ? (
        <button
          tabIndex={0}
          type="button"
          title={runs.detail}
          aria-label={`${runs.label}. See the version`}
          onClick={onVersions}
          className={cn(focusRing, 'rounded-full')}
        >
          {chip}
        </button>
      ) : (
        <span title={runs.detail || undefined}>{chip}</span>
      )}
      <span className="inline-flex md:min-w-[10rem]">
        {state === 'saved' ? (
          <span className={cn(chromeText.xs, 'text-ink3')}>All changes saved</span>
        ) : (
          <Chip tone={TONE[state]} icon={null}>
            {LABEL[state]}
          </Chip>
        )}
      </span>
    </span>
  );
}

const TONE = {
  'view-only': 'default',
  conflict: 'bad',
  dirty: 'warn',
  unpublished: 'warn',
} as const;
const LABEL = {
  'view-only': 'View only',
  conflict: 'Out of date',
  dirty: 'Unsaved changes',
  unpublished: 'Changes not published',
} as const;
