import type { ReactNode } from 'react';
import { Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';

/** How a read is going, for its skeleton and its retry. */
export type ReadState = Pick<ErpResource<unknown>, 'error' | 'loading' | 'reload'>;

/**
 * The read's content once it has data; a skeleton before, a retry when it
 * failed. It sits inside a section body, inspector, or sheet, so the failure
 * draws no frame of its own.
 */
export function ReadGate({
  read,
  ready,
  what,
  className,
  children,
}: {
  readonly read: ReadState;
  readonly ready: boolean;
  /** "the saved tables" */
  readonly what: string;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  if (ready) return <>{children}</>;
  if (read.error) {
    return (
      <LoadFailed
        title={`Could not load ${what}.`}
        error={read.error}
        onRetry={read.reload}
        bare
        className={className}
      />
    );
  }
  return (
    <ErpStack tight role="status" aria-label={`Loading ${what}`} className={className}>
      {Array.from({ length: 3 }, (_, i) => (
        <Skeleton key={i} className="h-9" />
      ))}
    </ErpStack>
  );
}
