import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { recordLink } from '../../lib/links';
import { optionOf } from '../../lib/statuses';
import { daysUntil, DOCUMENT_STATUS, dueLabel, type StaffDocument } from '../../lib/staffDocuments';

/** One employee's documents: what each is, when it runs out, and whether it was checked. */
export function DocumentRows({
  documents,
  today,
}: {
  readonly documents: readonly StaffDocument[];
  readonly today: string;
}) {
  return (
    <ul className="flex flex-col divide-y divide-edge">
      {documents.map((doc) => {
        const left = doc.expires ? daysUntil(doc.expires, today) : null;
        return (
          <li key={doc.id} className="flex flex-wrap items-center gap-2 py-1.5">
            <span className="min-w-0 flex-1">
              <Link
                to={recordLink('documents', doc.id)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'block truncate font-medium text-ink hover:underline',
                )}
              >
                {doc.label}
              </Link>
              <span className={cn(chromeText.xs, 'block text-ink3 [overflow-wrap:anywhere]')}>
                {[
                  doc.number,
                  doc.expires ? `Expires ${dayMediumLabel(doc.expires)}` : 'Does not run out',
                  doc.status === 'rejected' && doc.reason,
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </span>
            {doc.expires && left !== null && left <= 60 && doc.status !== 'rejected' && (
              <StatusChip option={dueLabel(left, doc.expires)} />
            )}
            <StatusChip option={optionOf(DOCUMENT_STATUS, doc.status)} />
          </li>
        );
      })}
    </ul>
  );
}
