import { useRef } from 'react';
import { IdCard, Printer } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { Monogram, StatusChip } from '@erp/components/CommerceBlocks';
import { printElement } from '@erp/components/printFrame';
import { Sheet } from '@erp/components/Sheet';
import { text } from '../../lib/raw';
import { EMPLOYMENT_STATUS, optionOf } from '../../lib/statuses';
import { dayText } from '../format';

/**
 * Print-ready Employee ID Badge Card sheet (ported from archived linear-erp
 * `PrintableEmployeeCard.tsx`) showing company header, monogram, name, role,
 * badge/employee code, status, hire date, and visual ID strip.
 */
export function PrintableEmployeeCardSheet({
  open,
  onClose,
  record,
  name,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly record: ErpRecord;
  readonly name: string;
}) {
  const cardRef = useRef<HTMLDivElement>(null);
  const company = useErpCompany();
  const title = text(record['job_title']) || text(record['position']) || 'Team member';
  const code =
    text(record['badge_id']) ||
    text(record['employee_number']) ||
    text(record['employee_code']) ||
    String(record.id ?? '')
      .slice(0, 8)
      .toUpperCase();
  const email = text(record['email']);
  const hire = isoDayOf(record['hire_date']);

  return (
    <Sheet
      open={open}
      onClose={onClose}
      title="Employee ID badge"
      subtitle="Print-ready workplace identification card"
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          <Btn
            variant="primary"
            icon={<Printer className="size-3.5" />}
            onClick={() => {
              if (cardRef.current) printElement(cardRef.current, `${name} — Employee badge`);
            }}
          >
            Print badge
          </Btn>
        </>
      }
    >
      <div
        ref={cardRef}
        className="mx-auto max-w-xs overflow-hidden rounded-2xl border border-edge bg-panel text-ink shadow-md"
      >
        <div
          className="flex items-center justify-between border-b border-border-default bg-surface-75 px-4 py-3 text-foreground"
        >
          <span className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
            <IdCard aria-hidden="true" className="size-4 text-accent" />
            <span>{company?.name ?? 'Workspace ID'}</span>
          </span>
          <span className="rounded-[var(--radius)] border border-border-default bg-surface-100 px-2 py-0.5 font-mono text-[11px] font-medium text-foreground-light">
            {code || 'EMP'}
          </span>
        </div>

        <div className="flex flex-col items-center px-5 py-5 text-center">
          <Monogram name={name} size="lg" />
          <h3 className="mt-3 text-base font-bold text-ink">{name}</h3>
          <p className={cn(chromeText.xs, 'mt-0.5 font-medium text-ink2')}>{title}</p>
          <div className="mt-2">
            <StatusChip option={optionOf(EMPLOYMENT_STATUS, record['employment_status'])} />
          </div>
        </div>

        <dl className="grid grid-cols-2 gap-2 border-t border-edge/70 bg-panel2/50 px-4 py-3 text-start">
          <div>
            <dt className={cn(chromeText.xs, 'text-ink3')}>Badge ID</dt>
            <dd className={cn(chromeText.xs, 'm-0 font-mono font-semibold text-ink')}>
              {code || '—'}
            </dd>
          </div>
          <div>
            <dt className={cn(chromeText.xs, 'text-ink3')}>Joined</dt>
            <dd className={cn(chromeText.xs, 'm-0 font-medium text-ink tabular-nums')}>
              {hire ? dayText(hire) : '—'}
            </dd>
          </div>
          {email && (
            <div className="col-span-2">
              <dt className={cn(chromeText.xs, 'text-ink3')}>Work email</dt>
              <dd className={cn(chromeText.xs, 'm-0 truncate text-ink2')}>{email}</dd>
            </div>
          )}
        </dl>
      </div>
    </Sheet>
  );
}
