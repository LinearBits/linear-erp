import { Link } from 'react-router-dom';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { text } from '../lib/customer360';
import { profilePath } from '../lib/format';

/** Leads from a card that was merged into another customer to that customer. */
export function MergedNotice({ record }: { readonly record: ErpRecord }) {
  const kept = text(record['merged_into_id']);
  if (!kept) return null;
  return (
    <p
      className={cn(
        chromeText.sm,
        'm-0 rounded-[var(--radius)] border border-edge bg-[var(--eh-soft)] px-3 py-2 text-ink2',
      )}
    >
      This card was merged into another customer, who has all its records.{' '}
      <Link to={profilePath(kept)}>Open that customer</Link>
    </p>
  );
}
