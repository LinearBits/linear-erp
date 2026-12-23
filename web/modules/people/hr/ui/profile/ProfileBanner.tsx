import { useState, type ReactNode } from 'react';
import { IdCardIcon, MailIcon, PhoneIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { Monogram, StatusChip } from '@erp/components/CommerceBlocks';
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
}: {
  readonly record: ErpRecord;
  readonly name: string;
  readonly today: string;
}) {
  const [badgeOpen, setBadgeOpen] = useState(false);
  const hire = isoDayOf(record['hire_date']);
  const tenure = tenureLabel(hire, today);
  const type = text(record['employment_type']);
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
            {isoDayOf(record['termination_date']) &&
              ` · last day ${dayText(record['termination_date'])}`}
          </p>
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
        </div>
      </section>
      <PrintableEmployeeCardSheet
        open={badgeOpen}
        onClose={() => setBadgeOpen(false)}
        record={record}
        name={name}
      />
    </>
  );
}
