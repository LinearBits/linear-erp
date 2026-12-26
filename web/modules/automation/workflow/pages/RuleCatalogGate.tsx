import type { ReactNode } from 'react';
import { BookOpenIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { erpModulePath } from '@erp/erpPaths';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import type { LogicRule } from '../lib/logicCatalog';
import { TextLink } from '../components/links';

export function RuleCatalogGate({
  catalog,
  children,
}: {
  readonly catalog: Pick<ErpResource<readonly LogicRule[]>, 'data' | 'error' | 'reload'>;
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
  if (catalog.data.length === 0) {
    return (
      <EmptyState
        className="py-10"
        icon={<BookOpenIcon />}
        title="No business rules to author"
        hint="This workspace runs no configurable rules yet."
        action={<TextLink to={erpModulePath('workflow', 'logic')}>Open the rule catalog</TextLink>}
      />
    );
  }
  return (
    <>
      {catalog.error && (
        <RefreshFailed
          quiet
          what="the latest business rules"
          error={catalog.error}
          onRetry={catalog.reload}
        />
      )}
      {children}
    </>
  );
}
