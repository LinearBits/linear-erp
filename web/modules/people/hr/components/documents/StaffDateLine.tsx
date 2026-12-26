import { dayMediumLabel } from '@erp/kit/days';
import { StatusChip } from '@erp/components/CommerceBlocks';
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
  return (
    <PersonLine
      to={staffDateLink(date)}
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
