import { UsersIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import type { CampaignPreview } from '../lib/campaigns';

/** Who a draft gets to, and what keeps it from going out. */
export function CampaignReach({
  segmentId,
  missing,
  preview,
}: {
  readonly segmentId: string;
  readonly missing: string;
  readonly preview: ErpResource<CampaignPreview>;
}) {
  const can = useErpCan();
  const reach = preview.data;
  if (!reach)
    return preview.error ? (
      <LoadFailed
        title="Could not work out who gets it."
        error={preview.error}
        onRetry={preview.reload}
      />
    ) : (
      <Skeleton ariaLabel="Working out who gets it" className="h-24" />
    );
  const left = [
    { count: reach.no_consent, why: 'did not agree to offers' },
    { count: reach.no_email, why: 'have no email address' },
    { count: reach.doubles, why: 'share an address with someone on the list' },
  ].filter((l) => l.count > 0);
  return (
    <ErpSection
      title="Who gets it"
      icon={UsersIcon}
      padded
      actions={
        segmentId &&
        can('customer_segments:view') && (
          <ButtonLink
            variant="quiet"
            size="sm"
            to={`${erpModulePath('sales', 'segment')}?id=${encodeURIComponent(segmentId)}`}
          >
            Open the segment
          </ButtonLink>
        )
      }
    >
      <div className={cn(chromeText.sm, 'flex flex-col gap-2 text-ink2')}>
        {(preview.error || preview.lastError) && (
          <LoadFailed
            title="Could not refresh the audience."
            error={preview.lastError ?? preview.error}
            onRetry={preview.reload}
          />
        )}
        {segmentId && (
          <p className="m-0">
            <strong className="text-ink">{countOf(reach.will_get, 'person', 'people')}</strong>
            {` of ${countOf(reach.members, 'member')} of the segment.`}
            {reach.mail_ready &&
              reach.per_day > 0 &&
              reach.will_get > reach.per_day &&
              ` You send up to ${formatCount(reach.per_day)} a day, so it takes ${countOf(Math.ceil(reach.will_get / reach.per_day), 'day')}.`}
          </p>
        )}
        {left.length > 0 && (
          <ul className="m-0 flex flex-col gap-0.5 pl-4">
            {left.map((l) => (
              <li key={l.why}>{`${formatCount(l.count)} ${l.why}`}</li>
            ))}
          </ul>
        )}
        {missing && (
          <p role="status" className="m-0 text-warn">
            {missing}
          </p>
        )}
        {reach.mail_problem && (
          <p role="status" className="m-0 flex flex-wrap items-center gap-2 text-warn">
            {reach.mail_problem}
            {can('settings:configure') && (
              <ButtonLink size="sm" to={erpModulePath('settings', 'email')}>
                Company email
              </ButtonLink>
            )}
          </p>
        )}
      </div>
    </ErpSection>
  );
}
