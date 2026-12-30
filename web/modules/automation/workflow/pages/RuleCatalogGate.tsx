import type { ReactNode } from 'react';
import { Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import type { LogicRule } from '../lib/logicCatalog';

/** What needs the list of rules, once it is read; a failed read says so and can be tried again. */
export function RuleCatalogGate({
  catalog,
  children,
}: {
  readonly catalog: Pick<ErpResource<readonly LogicRule[]>, 'data' | 'error' | 'reload'> &
    Partial<Pick<ErpResource<readonly LogicRule[]>, 'lastError'>>;
  readonly children: ReactNode;
}) {
  if (!catalog.data) {
    return catalog.error ? (
      <LoadFailed
        title="Could not load the business rules"
        error={catalog.error}
        onRetry={catalog.reload}
      />
    ) : (
      <ErpStack role="status" aria-label="Loading the business rules">
        <Skeleton className="h-12" />
        <Skeleton className="h-64" />
      </ErpStack>
    );
  }
  const refreshError = catalog.lastError ?? catalog.error;
  return (
    <>
      {refreshError && (
        <RefreshFailed
          quiet
          what="the latest business rules"
          error={refreshError}
          onRetry={catalog.reload}
        />
      )}
      {children}
    </>
  );
}
