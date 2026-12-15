import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import type { LoadFailureKind } from '../lib/failure';

/**
 * A section's failed read (`loadFailureKind`): the card in place of its
 * body, or the compact line above the last rows read. The line is a refresh
 * that failed, so it is a status that leaves focus alone; `quiet` does the
 * same for the card where another section already raised the failure.
 */
export function SectionLoadFailed({
  kind,
  what,
  error,
  onRetry,
  quiet = false,
  lineClassName,
}: {
  readonly kind: LoadFailureKind | null;
  /** "the recent runs" */
  readonly what: string;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly quiet?: boolean | undefined;
  readonly lineClassName?: string | undefined;
}) {
  if (kind === 'card')
    return (
      <LoadFailed
        bare
        quiet={quiet}
        title={`Could not load ${what}.`}
        error={error}
        onRetry={onRetry}
      />
    );
  if (kind === 'line')
    return (
      <LoadFailedLine quiet className={lineClassName} what={what} error={error} onRetry={onRetry} />
    );
  return null;
}
