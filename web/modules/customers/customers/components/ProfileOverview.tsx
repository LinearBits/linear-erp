import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Award, BadgeCheck, Contact, ReceiptText } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ActivityTimeline } from './ActivityTimeline';
import { InteractionsPanel } from './InteractionsPanel';
import { ReceivablesPanel, useCustomerStatement } from './ReceivablesPanel';
import { customerDetails, text, type LoyaltyBalance } from '../lib/customer360';
import { MEMBER_STATUSES, optionFor } from '../lib/documentStatuses';
import { DateText } from './ListParts';

export interface Membership {
  readonly member: ErpRecord;
  readonly tier: ErpRecord | null;
}

function Detail({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 break-words text-ink')}>{children || '—'}</dd>
    </div>
  );
}

function DetailsSection({ record }: { readonly record: ErpRecord }) {
  const [hideEmpty, setHideEmpty] = useScreenPref<boolean>('details:hide-empty', false);
  const details = customerDetails(record).filter(([, value]) => !hideEmpty || value);
  const notes = text(record['notes']);
  return (
    <ErpSection
      id="details"
      title="Details"
      icon={Contact}
      actions={<ErpSwitch label="Hide empty" checked={hideEmpty} onChange={setHideEmpty} />}
    >
      <ErpGrid as="dl" min="11rem" className="p-[var(--erp-panel-pad,0.75rem)]">
        {details.map(([label, value]) => (
          <Detail key={label} label={label}>
            {value}
          </Detail>
        ))}
      </ErpGrid>
      {notes && (
        <p
          className={cn(
            chromeText.sm,
            'border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 whitespace-pre-line text-ink2',
          )}
        >
          {notes}
        </p>
      )}
    </ErpSection>
  );
}

function LoyaltySection({
  customerId,
  loyalty,
}: {
  readonly customerId: string;
  readonly loyalty: ErpResource<LoyaltyBalance | null>;
}) {
  const can = useErpCan();
  return (
    <ErpSection
      id="loyalty"
      title="Loyalty"
      icon={Award}
      level={3}
      flush
      padded
      actions={
        can('loyalty:edit') ? (
          <Link
            to={`${erpModulePath('loyalty')}?adjust=${encodeURIComponent(customerId)}`}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            Adjust points
          </Link>
        ) : undefined
      }
    >
      {loyalty.error ? (
        <LoadFailed
          bare
          title="Could not load points."
          error={loyalty.error}
          onRetry={loyalty.reload}
        />
      ) : loyalty.loading && !loyalty.data ? (
        <Skeleton className="h-16 w-full" />
      ) : loyalty.data ? (
        <ErpGrid as="dl" min="7rem">
          <Detail label="Balance">
            <span className="erp-num">{countOf(loyalty.data.points, 'pt', 'pts')}</span>
          </Detail>
          <Detail label="Tier">{loyalty.data.tier}</Detail>
          <Detail label="Earned">
            <span className="erp-num">{formatCount(loyalty.data.earned)}</span>
          </Detail>
          <Detail label="Redeemed">
            <span className="erp-num">{formatCount(loyalty.data.redeemed)}</span>
          </Detail>
          <Detail label="Joined">
            <DateText value={loyalty.data.joinedAt} />
          </Detail>
          <Detail label="Account">
            <span className="capitalize">{loyalty.data.status}</span>
          </Detail>
        </ErpGrid>
      ) : (
        <EmptyState
          className="py-4"
          icon={<Award />}
          title="Not enrolled"
          hint="Enrol the customer under Loyalty accounts to start earning points."
        />
      )}
    </ErpSection>
  );
}

function MembershipSection({
  membership,
}: {
  readonly membership: ErpResource<Membership | null>;
}) {
  return (
    <ErpSection id="membership" title="Membership" icon={BadgeCheck} level={3} flush padded>
      {membership.error ? (
        <LoadFailed
          bare
          title="Could not load the membership."
          error={membership.error}
          onRetry={membership.reload}
        />
      ) : membership.loading && membership.data === undefined ? (
        <Skeleton className="h-16 w-full" />
      ) : membership.data ? (
        <ErpGrid as="dl" min="7rem">
          <Detail label="Tier">
            {membership.data.tier ? pickRecordLabel(membership.data.tier) : ''}
          </Detail>
          <Detail label="Status">
            <StatusChip option={optionFor(MEMBER_STATUSES, membership.data.member['status'])} />
          </Detail>
          <Detail label="Member number">{text(membership.data.member['member_number'])}</Detail>
          <Detail label="Expires">
            <DateText value={membership.data.member['expires_at']} />
          </Detail>
        </ErpGrid>
      ) : (
        <p className={cn(chromeText.sm, 'text-ink3')}>No membership.</p>
      )}
    </ErpSection>
  );
}

/**
 * The profile's overview tab: details, the latest activity and interactions,
 * and the account (receivables, loyalty, membership) in a side panel the
 * viewer can hide.
 */
export function ProfileOverview({
  customerId,
  record,
  loyalty,
  membership,
  onSeeAllActivity,
  onSeeAllInteractions,
}: {
  readonly customerId: string;
  readonly record: ErpRecord;
  /** Null when the viewer cannot read loyalty accounts. */
  readonly loyalty: ErpResource<LoyaltyBalance | null> | null;
  /** Null when the viewer cannot read memberships. */
  readonly membership: ErpResource<Membership | null> | null;
  readonly onSeeAllActivity: () => void;
  readonly onSeeAllInteractions: () => void;
}) {
  const can = useErpCan();
  const statement = useCustomerStatement(customerId, can('invoices:view'));
  const receivablesOn = can('invoices:view') && statement.data !== null;
  const main = (
    <ErpStack>
      <DetailsSection record={record} />
      <CustomFieldsSection entity="Customer" record={record} permission="customers:edit" />
      <ActivityTimeline customerId={customerId} limit={8} onSeeAll={onSeeAllActivity} />
      <InteractionsPanel
        customerId={customerId}
        canLog={false}
        compact
        onSeeAll={onSeeAllInteractions}
      />
    </ErpStack>
  );

  return (
    <ErpStack>
      {receivablesOn || loyalty || membership ? (
        <SplitView
          inspectorTitle="Account"
          inspectorResetKeys={[customerId]}
          width="clamp(16rem, 28vw, 22rem)"
          inspector={
            <>
              {receivablesOn && <ReceivablesPanel customerId={customerId} />}
              {loyalty && <LoyaltySection customerId={customerId} loyalty={loyalty} />}
              {membership && <MembershipSection membership={membership} />}
            </>
          }
        >
          {main}
        </SplitView>
      ) : (
        main
      )}
      <p className={cn(chromeText.xs, 'flex items-center gap-1 text-ink3')}>
        <ReceiptText aria-hidden="true" className="size-3.5" />
        Balances are the server’s; orders, invoices, and sales open on their own screens.
      </p>
    </ErpStack>
  );
}
