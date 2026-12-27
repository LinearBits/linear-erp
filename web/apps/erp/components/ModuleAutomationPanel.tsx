import { Suspense } from 'react';
import { Skeleton } from '@linearbits/sdk/ui';
import { useAutomationAccess } from './automationAccess';
import { lazyOnce } from './lazyOnce';
import { ErpSection } from './PageKit';

/** The panel's address on a page, for a "jump to" link. */
export const MODULE_AUTOMATION_ID = 'automation';
export const MODULE_AUTOMATION_TITLE = 'Rules and workflows';

const BODY = {};

/**
 * What acts on the records of one app, for its settings page: every rule,
 * workflow and approval chain, each on or off, and each kind of record with
 * the way to add one. Folded, and nothing is read until it is opened. Draws
 * nothing for a person who may see neither rules nor workflows.
 */
export function ModuleAutomationPanel({
  moduleId,
  className,
}: {
  readonly moduleId: string;
  readonly className?: string | undefined;
}) {
  const access = useAutomationAccess();
  if (!access.any) return null;
  const Body = lazyOnce(BODY, async () => {
    const { ModuleAutomations } = await import('./ModuleAutomations');
    return { default: ModuleAutomations };
  });
  return (
    <ErpSection
      id={`automation-${moduleId}`}
      domId={MODULE_AUTOMATION_ID}
      title={MODULE_AUTOMATION_TITLE}
      description="What decides about the records of this app, and what happens by itself."
      defaultCollapsed
      keepDescription
      padded
      className={className}
      resetKeys={[moduleId]}
    >
      <Suspense
        fallback={<Skeleton className="h-16 w-full" ariaLabel="Loading rules and workflows" />}
      >
        <Body moduleId={moduleId} access={access} />
      </Suspense>
    </ErpSection>
  );
}
