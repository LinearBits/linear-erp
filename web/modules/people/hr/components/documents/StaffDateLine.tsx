import { dayMediumLabel } from '@erp/kit/days';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { useErpCan } from '@erp/hooks/useErpSession';
import { profileLink, recordLink } from '../../lib/links';
import { dueLabel, type StaffDate } from '../../lib/staffDocuments';
import { PersonLine } from '../hub/PersonLine';

/** Where a date is dealt with: the document, the contract, the course, or the person. */
export function staffDateLink(date: StaffDate): string {
  switch (date.kind) {
    case 'document':
      return recordLink('documents', date.recordId);
    case 'contract':
      return recordLink('contracts', date.recordId);
    case 'training':
      return `${profileLink(date.employeeId)}&tab=training`;
    default:
      return profileLink(date.employeeId);
  }
}

/** One person and what of theirs runs out. */
export function StaffDateLine({ date }: { readonly date: StaffDate }) {
  const can = useErpCan();
  const mayOpen =
    date.kind === 'document'
      ? Boolean(date.recordId && can('employeedocument:view'))
      : date.kind === 'contract'
        ? Boolean(date.recordId && can('employmentcontract:view'))
        : Boolean(
            date.employeeId &&
            can('employees:view') &&
            (date.kind !== 'training' || can('training_enrollments:view')),
          );
  return (
    <PersonLine
      to={mayOpen ? staffDateLink(date) : undefined}
      name={date.employeeName}
      detail={`${date.what} · ${dayMediumLabel(date.due)}`}
      aside={
        <span className="shrink-0">
          <StatusChip option={dueLabel(date.daysLeft, date.due)} />
        </span>
      }
    />
  );
}
