import { Suspense, useState } from 'react';
import { WorkflowIcon } from 'lucide-react';
import { Btn, cn } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import { pluralNoun } from '@erp/kit/actionRules';
import { useAutomationAccess } from './automationAccess';
import type { AutomationsTarget } from './EntityAutomations';
import { lazyOnce } from './lazyOnce';
import { PanelBoundary } from './PanelBoundary';
import { RecordLogicDecisionHints } from './RecordLogicDecisionHints';

const SHEET = {};

/** The automations sheet. Its code and its reads arrive when it is opened. */
export function AutomationsSheet({
  onClose,
  ...target
}: AutomationsTarget & { readonly onClose: () => void }) {
  const Body = lazyOnce(SHEET, async () => {
    const { EntityAutomationsSheet } = await import('./EntityAutomations');
    return { default: EntityAutomationsSheet };
  });
  return (
    <PanelBoundary what="the automations" bare resetKeys={[target.entity, target.recordId]}>
      <Suspense
        fallback={
          <span role="status" className="sr-only">
            Loading automations…
          </span>
        }
      >
        <Body open onClose={onClose} {...target} />
      </Suspense>
    </PanelBoundary>
  );
}

const idOf = (record: object | null | undefined): string | undefined => {
  const id = record && 'id' in record ? record.id : undefined;
  return typeof id === 'string' && id ? id : undefined;
};

/**
 * One quiet line on a record's page: the rules that decided the record, and
 * the way to everything that acts on it. Without a record it stands for the
 * whole type, as in the header of a list or a board. A person who may see
 * neither rules nor workflows gets nothing, and nothing is read until it is
 * opened.
 */
export function RecordAutomationBar({
  entity,
  record,
  recordId = idOf(record),
  recordLabel,
  className,
}: AutomationsTarget & { readonly className?: string | undefined }) {
  const [open, setOpen] = useState(false);
  const access = useAutomationAccess();
  if (!access.any) return null;
  const noun = entityNoun(entity);
  return (
    <div className={cn('flex flex-wrap items-center gap-1.5 print:hidden', className)}>
      {recordId && <RecordLogicDecisionHints record={record} entity={entity} />}
      <Btn
        variant="quiet"
        icon={<WorkflowIcon aria-hidden="true" className="size-3.5" />}
        title={`Rules, workflows and approvals that act on ${recordId ? `this ${noun}` : pluralNoun(noun)}`}
        onClick={() => setOpen(true)}
      >
        Automations
      </Btn>
      {open && (
        <AutomationsSheet
          entity={entity}
          recordId={recordId}
          recordLabel={recordLabel}
          record={record}
          onClose={() => setOpen(false)}
        />
      )}
    </div>
  );
}
