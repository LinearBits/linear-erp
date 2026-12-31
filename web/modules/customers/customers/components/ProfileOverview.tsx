import type { ReactNode } from 'react';
import { BadgeCheckIcon, ContactIcon, ReceiptTextIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { RecordPanels, useHasRecordPanels } from '@erp/components/RecordExtensions';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ActivityTimeline } from './ActivityTimeline';
import { ConsentSection } from './ConsentSection';
import { ContactsSection } from './ContactsSection';
import { InteractionsPanel } from './InteractionsPanel';
import { ReceivablesPanel, useCustomerStatement } from './ReceivablesPanel';
import { customerDetails, text } from '../lib/customer360';
import { MEMBER_STATUSES, optionFor } from '../lib/documentStatuses';
import { DateText } from './ListParts';

export interface Membership {
  readonly member: ErpRecord;
  readonly tier: ErpRecord | null;
  readonly tierError?: string | undefined;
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
      icon={ContactIcon}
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

function MembershipSection({
  membership,
}: {
  readonly membership: ErpResource<Membership | null>;
}) {
  return (
    <ErpSection id="membership" title="Membership" icon={BadgeCheckIcon} level={3} flush padded>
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
            {membership.data.tier ? (
              pickRecordLabel(membership.data.tier)
            ) : membership.data.tierError ? (
              <span role="alert" className="text-warn">
                {membership.data.tierError}
              </span>
            ) : (
              ''
            )}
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
 * and the account (receivables, membership, and what other modules add, such
 * as loyalty points) in a side panel the viewer can hide.
 */
export function ProfileOverview({
  customerId,
  record,
  membership,
  onChanged,
  onSeeAllActivity,
  onSeeAllInteractions,
}: {
  readonly customerId: string;
  readonly record: ErpRecord;
  /** Null when the viewer cannot read memberships. */
  readonly membership: ErpResource<Membership | null> | null;
  /** A module's added panel changed something about the customer. */
  readonly onChanged: () => void;
  readonly onSeeAllActivity: () => void;
  readonly onSeeAllInteractions: () => void;
}) {
  const can = useErpCan();
  const statement = useCustomerStatement(customerId, can('invoices:view'));
  const receivablesOn = can('invoices:view') && statement.data !== null;
  const added = useHasRecordPanels('Customer');
  const main = (
    <ErpStack>
      <DetailsSection record={record} />
      <CustomFieldsSection entity="Customer" record={record} permission="customers:edit" />
      <ContactsSection customerId={customerId} record={record} />
      <ConsentSection customerId={customerId} record={record} />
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
      {receivablesOn || added || membership ? (
        <SplitView
          inspectorTitle="Account"
          inspectorResetKeys={[customerId]}
          width="clamp(16rem, 28vw, 22rem)"
          inspector={
            <>
              {receivablesOn && <ReceivablesPanel customerId={customerId} />}
              <RecordPanels entity="Customer" record={record} flush onChanged={onChanged} />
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
        <ReceiptTextIcon aria-hidden="true" className="size-3.5" />
        Balances are the server’s; orders, invoices, and sales open on their own screens.
      </p>
    </ErpStack>
  );
}
