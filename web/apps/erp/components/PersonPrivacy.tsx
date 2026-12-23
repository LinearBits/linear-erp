import { UserRoundXIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatDate } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';

/** Whether the person asked to be erased and was; their record takes no more changes. */
export function isErased(record: ErpRecord | null | undefined): boolean {
  return Boolean(record?.['anonymized_at']);
}

/** Starts a privacy request (a copy of their data, or erasure) for the person on this page. */
export function PrivacyRequestLink({
  kind,
  id,
  record,
}: {
  readonly kind: 'customer' | 'employee';
  readonly id: string;
  readonly record: ErpRecord | null | undefined;
}) {
  const can = useErpCan();
  if (!record || isErased(record) || !can('privacyrequest:create')) return null;
  return (
    <ButtonLink
      variant="quiet"
      to={`${erpModulePath('access', 'privacy')}?for=${encodeURIComponent(`${kind}:${id}`)}`}
      icon={<UserRoundXIcon className="size-3.5" />}
    >
      Privacy request
    </ButtonLink>
  );
}

/** Says that the person was erased at their request, and what that means for the page. */
export function ErasedNotice({ record }: { readonly record: ErpRecord }) {
  if (!isErased(record)) return null;
  const day = formatDate(record['anonymized_at']);
  return (
    <p
      className={cn(
        chromeText.sm,
        'm-0 rounded-[var(--radius)] border border-edge bg-[var(--eh-soft)] px-3 py-2 text-ink2',
      )}
    >
      Erased at their request{day ? ` on ${day}` : ''}. Their sales, invoices and pay stay for your
      books. If they come back, add them as new.
    </p>
  );
}
