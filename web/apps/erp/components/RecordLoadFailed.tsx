import type { ReactNode } from 'react';
import { FileQuestionIcon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { ButtonLink } from './ButtonLink';
import { LoadFailed } from './HubParts';

/** A record that is no longer there: a plain notice with a way back, and nothing to retry. */
export function RecordGone({
  noun,
  back,
}: {
  /** As it reads in a sentence ("price list"). */
  readonly noun: string;
  readonly back: ReactNode;
}) {
  return (
    <EmptyState
      icon={<FileQuestionIcon />}
      title={`This ${noun} was not found`}
      hint="It may have been deleted, or belong to another company."
      action={back}
    />
  );
}

/** A record page with nothing to show: the record is gone, or it would not load. */
export function RecordLoadFailed({
  noun,
  title = `Could not load this ${noun}.`,
  record,
  onRetry = record.reload,
  back,
}: {
  readonly noun: string;
  readonly title?: string | undefined;
  readonly record: {
    readonly error: string | null;
    readonly errorStatus: number | null;
    readonly reload: () => void;
  };
  readonly onRetry?: (() => void) | undefined;
  readonly back: { readonly to: string; readonly label: string };
}) {
  if (record.errorStatus === 404)
    return <RecordGone noun={noun} back={<ButtonLink to={back.to}>{back.label}</ButtonLink>} />;
  return <LoadFailed title={title} error={record.error} onRetry={onRetry} />;
}
