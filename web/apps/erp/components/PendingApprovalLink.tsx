import { HourglassIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { pendingApprovalOf } from '@erp/kit/actionRules';
import type { ErpRecord } from '@erp/kit/entity';
import { pendingApprovalPath } from '@erp/kit/pendingApprovals';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';

const WHY = 'Its approvers decide it in the Approvals inbox.';

/**
 * Where a record's decision moved while it waits for its approval request:
 * in place of the decisions the server refuses meanwhile, a link to the
 * request in Approvals ("Decide in Approvals" for whoever decides it now), to
 * the viewer's own requests, or only the fact that it waits.
 */
export function PendingApprovalLink({
  record,
  size,
}: {
  readonly record: ErpRecord;
  readonly size: 'xs' | 'sm';
}) {
  const can = useErpCan();
  const approval = pendingApprovalOf(record);
  if (!approval) return null;
  const path = pendingApprovalPath(approval, can('approvalworkflow:view'));
  const label = approval.canDecide && path ? 'Decide in Approvals' : 'Waiting for approval';
  const icon = <HourglassIcon aria-hidden="true" className="size-3.5" />;
  if (!path)
    return (
      <span
        title={WHY}
        className={cn(chromeText.xs, 'inline-flex items-center gap-1 px-1 text-ink3')}
      >
        {icon}
        {label}
      </span>
    );
  return (
    <ButtonLink
      to={path}
      size={size}
      variant="quiet"
      icon={icon}
      title={WHY}
      onClick={(event) => event.stopPropagation()}
    >
      {label}
    </ButtonLink>
  );
}
