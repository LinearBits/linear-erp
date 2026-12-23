import { useState, type ReactNode } from 'react';
import { IdCardIcon, MailIcon, PhoneIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { Monogram, StatusChip } from '@erp/components/CommerceBlocks';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ConfirmDialog } from '@erp/components/Sheet';
import { erpModulePath } from '@erp/erpPaths';
import { errorText } from '../../lib/errors';
import { text } from '../../lib/raw';
import { tenureLabel } from '../../lib/selfService';
import { EMPLOYMENT_STATUS, EMPLOYMENT_TYPE, optionOf } from '../../lib/statuses';
import { dayText } from '../format';
import { PrintableEmployeeCardSheet } from './PrintableEmployeeCardSheet';

function ContactLink({ href, children }: { readonly href: string; readonly children: ReactNode }) {
  return (
    <a
      href={href}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex items-center gap-1 rounded border border-edge bg-panel px-2 py-1 text-ink2 hover:text-ink [&>svg]:size-3.5',
      )}
    >
      {children}
    </a>
  );
}

/** The band on top of a profile: who, their status and tenure, and how to reach them. */
export function ProfileBanner({
  record,
  name,
  today,
  canCloseAccess,
  canSettle,
  onChanged,
}: {
  readonly record: ErpRecord;
  readonly name: string;
  readonly today: string;
  /** May end the employment (employees:edit). */
  readonly canCloseAccess: boolean;
  /** May see the final settlement (payroll_runs:view). */
  readonly canSettle: boolean;
  readonly onChanged: () => void;
}) {
  const toast = useToast();
  const [badgeOpen, setBadgeOpen] = useState(false);
  const [closing, setClosing] = useState(false);
  const [busy, setBusy] = useState(false);
  const closeAccess = async () => {
    setBusy(true);
    try {
      await callErpFunction('closeEmployeeAccess', { employee_id: text(record['id']) });
      toast.push(`${name} can no longer sign in.`, 'success');
      setClosing(false);
      onChanged();
    } catch (err) {
      toast.push(errorText(err, 'Could not close their access.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  const hire = isoDayOf(record['hire_date']);
  const tenure = tenureLabel(hire, today);
  const type = text(record['employment_type']);
  const leaving = text(record['leaving_status']);
  const lastDay = isoDayOf(record['termination_date']);
  const stayedOn =
    lastDay !== null &&
    lastDay < today &&
    !leaving &&
    !['terminated', 'resigned'].includes(text(record['employment_status']));
  const email = text(record['email']);
  const phone = text(record['phone']) || text(record['mobile']);
  return (
    <>
      <section
        aria-label="Employee"
        className="erp-band flex flex-wrap items-center gap-[var(--erp-section-gap,0.75rem)] rounded-[var(--radius)] border px-[var(--erp-panel-pad,0.75rem)] py-2.5"
      >
        <Monogram name={name} size="lg" />
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-2">
            <span className={cn(chromeText.title, 'truncate text-ink')}>{name}</span>
            <StatusChip option={optionOf(EMPLOYMENT_STATUS, record['employment_status'])} />
            {leaving && (
              <StatusChip
                option={{
                  value: leaving,
                  label: leaving === 'resigned' ? 'Resigned, working notice' : 'Leaving, on notice',
                  tone: 'warn',
                }}
              />
            )}
            {type && (
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {optionOf(EMPLOYMENT_TYPE, type).label}
              </span>
            )}
          </p>
          <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
            {hire
              ? hire > today
                ? `Starts ${dayText(hire)}`
                : `Hired ${dayText(hire)}${tenure ? ` · ${tenure}` : ''}`
              : 'No hire date'}
            {lastDay && ` · last day ${dayText(lastDay)}`}
          </p>
          {stayedOn && (
            <p className={cn(chromeText.xs, 'mt-0.5 text-warn')}>
              Their last day has passed, but they can still sign in. Mark them terminated or
              resigned, or clear the last day if they stayed.
            </p>
          )}
        </div>
        <div className="flex flex-wrap gap-1.5">
          {email && (
            <ContactLink href={`mailto:${email}`}>
              <MailIcon aria-hidden="true" />
              Email
            </ContactLink>
          )}
          {phone && (
            <ContactLink href={`tel:${phone}`}>
              <PhoneIcon aria-hidden="true" />
              {phone}
            </ContactLink>
          )}
          <button
            tabIndex={0}
            type="button"
            onClick={() => setBadgeOpen(true)}
            className={cn(
              chromeText.xs,
              focusRing,
              'inline-flex items-center gap-1 rounded border border-edge bg-panel px-2 py-1 font-medium text-ink2 hover:border-[var(--eh-line)] hover:text-ink [&>svg]:size-3.5',
            )}
          >
            <IdCardIcon aria-hidden="true" />
            ID badge
          </button>
          {isoDayOf(record['termination_date']) && canSettle && (
            <ButtonLink
              size="sm"
              to={`${erpModulePath('payroll', 'final-settlement')}?employee=${encodeURIComponent(text(record['id']))}`}
            >
              Final settlement
            </ButtonLink>
          )}
          {leaving && canCloseAccess && (
            <Btn size="sm" variant="danger" onClick={() => setClosing(true)}>
              Close access now
            </Btn>
          )}
        </div>
      </section>
      <ConfirmDialog
        open={closing}
        title={`Close ${name}'s access now?`}
        body={`Their login, till PIN and badge stop working at once instead of after ${dayText(record['termination_date'])}. They are still paid until that day.`}
        confirmLabel="Close access now"
        busy={busy}
        onConfirm={() => void closeAccess()}
        onClose={() => setClosing(false)}
      />
      <PrintableEmployeeCardSheet
        open={badgeOpen}
        onClose={() => setBadgeOpen(false)}
        record={record}
        name={name}
      />
    </>
  );
}
