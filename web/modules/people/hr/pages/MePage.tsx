import { useState } from 'react';
import { UserRoundIcon, UserRoundXIcon } from 'lucide-react';
import { Btn, chromeText, cn, Notice, Skeleton } from '@linearbits/sdk/ui';
import { readTimeOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpGrid, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Monogram, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { profileLink } from '../lib/links';
import { readMyProfile } from '../lib/selfService';
import { ClockCard } from '../components/ClockCard';
import { loadMyClock, useMyReads } from '../components/me/loaders';
import { MyDetailsPanel } from '../components/me/MyDetailsPanel';
import { MyDocumentsPanel } from '../components/me/MyDocumentsPanel';
import { MyLeavePanel } from '../components/me/MyLeavePanel';
import { MyLoansPanel } from '../components/me/MyLoansPanel';
import { MyNumbers } from '../components/me/MyNumbers';
import { MyPayslipsPanel } from '../components/me/MyPayslipsPanel';
import { MyReviewsPanel, MyShiftsPanel, MyTrainingPanel } from '../components/me/MyWorkPanels';
import { PinSheet } from '../components/me/PinSheet';

const MY_KEYS = [
  'hr:my-profile',
  'hr:my-leave',
  'hr:my-clock',
  'hr:my-shifts',
  'hr:my-payslips',
  'hr:my-loans',
  'hr:my-reviews',
  'hr:my-training',
  'entity:EmployeeDocument:',
  'entity:EmploymentContract:',
] as const;

/**
 * `/erp/hr/me` (linear-erp My Profile: `MyLeaveSection`, `MyPayslipsSection`,
 * `MyShiftsSection`, `MyReviewsSection`, `MyTrainingCard`): the signed-in
 * member's own leave, time clock, shifts, payslips, reviews and training.
 * Every read is a `getMy*` function the server answers only for the caller's
 * own employee record in this company, so no HR permission is needed.
 */
export default function MePage() {
  const on = useBackendModuleOn();
  const can = useErpCan();
  const [pinOpen, setPinOpen] = useState(false);
  const profile = useErpResource('hr:my-profile', async (signal) =>
    readMyProfile(await callErpFunction<unknown>('getMyEmployeeProfile', {}, signal)),
  );
  const me = profile.data;
  const clock = useErpResource(me ? 'hr:my-clock' : null, loadMyClock);
  const { leave, shifts, payslips, reviews, training } = useMyReads(Boolean(me));
  const refresh = () => {
    for (const key of MY_KEYS) invalidateErpResources(key);
  };

  return (
    <ErpPage
      icon={UserRoundIcon}
      eyebrow="HR"
      title="Me"
      description="Your own time clock, leave, shifts, payslips, reviews, and training."
      actions={
        <>
          {can('sale:create') && (
            <Btn size="sm" variant="quiet" onClick={() => setPinOpen(true)}>
              Change POS PIN
            </Btn>
          )}
          <RefreshButton
            loading={profile.loading}
            onClick={refresh}
            updatedAt={[
              profile.updatedAt,
              ...[clock, leave, shifts, payslips, reviews, training].map(readTimeOf),
            ]}
          />
        </>
      }
    >
      {profile.error && profile.data === undefined ? (
        <LoadFailed
          title="Could not load your employee record."
          error={profile.error}
          onRetry={profile.reload}
        />
      ) : profile.data === undefined ? (
        <ErpStack role="status" aria-label="Loading your record">
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-48 w-full" />
        </ErpStack>
      ) : !me ? (
        <Notice
          badge="Not linked"
          badgeTone="warning"
          media={<UserRoundXIcon className="size-5" />}
          title="Your account has no employee record in this company"
          description="HR links your LinearBits account from your employee record (its Login field). Once linked, your leave, pay, shifts and training show here."
        />
      ) : (
        <ErpStack>
          {profile.data && profile.lastError && (
            <RefreshFailed
              quiet
              what="your employee record"
              error={profile.lastError}
              onRetry={profile.reload}
            />
          )}
          <section
            aria-label="You"
            className="erp-band flex flex-wrap items-center gap-[var(--erp-section-gap,0.75rem)] rounded-[var(--radius)] border px-[var(--erp-panel-pad,0.75rem)] py-2.5"
          >
            <Monogram name={me.name} size="lg" />
            <div className="min-w-0 flex-1">
              <p className={cn(chromeText.title, 'truncate text-ink')}>{me.name}</p>
              <p className={cn(chromeText.xs, 'truncate text-ink3')}>
                {[me.jobTitle, me.employeeNumber && `#${me.employeeNumber}`, me.email]
                  .filter(Boolean)
                  .join(' · ') || 'Employee'}
              </p>
            </div>
            {can('employees:view') && (
              <ButtonLink to={profileLink(me.id)} icon={<UserRoundIcon className="size-3.5" />}>
                Full profile
              </ButtonLink>
            )}
          </section>

          <ErpColumns template="minmax(18rem, 24rem) minmax(0, 1fr)">
            <ClockCard />
            <MyNumbers />
          </ErpColumns>

          <ErpGrid min="30rem" align="start">
            <MyLeavePanel />
            {on('scheduling') && <MyShiftsPanel />}
            {on('payroll') && <MyPayslipsPanel name={me.name} />}
            {on('payroll') && <MyLoansPanel />}
            {on('performance') && <MyReviewsPanel />}
            {on('training') && <MyTrainingPanel />}
            {can('employeedocument:view') && <MyDocumentsPanel employeeId={me.id} />}
            <MyDetailsPanel
              key={`${me.phone}|${me.emergencyName}|${me.emergencyPhone}`}
              profile={me}
            />
          </ErpGrid>
        </ErpStack>
      )}
      <PinSheet open={pinOpen} onClose={() => setPinOpen(false)} />
    </ErpPage>
  );
}
