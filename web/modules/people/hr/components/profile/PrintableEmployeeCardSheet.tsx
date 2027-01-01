import { useState } from 'react';
import { IdCardIcon, PrinterIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { Monogram, StatusChip } from '@erp/components/CommerceBlocks';
import { ErpColumns, ErpSwitch } from '@erp/components/PageKit';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { text } from '../../lib/raw';
import { EMPLOYMENT_STATUS, optionOf } from '../../lib/statuses';
import { dayText } from '../format';

/**
 * Print-ready Employee ID Badge Card sheet with badge display controls on the
 * left and a live print preview of the identification card on the right.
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

  const [showStatus, setShowStatus] = useState(true);
  const [showJoinDate, setShowJoinDate] = useState(true);
  const [showEmail, setShowEmail] = useState(true);

  return (
    <Sheet
      open={open}
      size="xl"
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
            icon={<PrinterIcon className="size-3.5" />}
            onClick={() => window.print()}
          >
            Print badge
          </Btn>
        </>
      }
    >
      <ErpColumns from="md" align="start" template="minmax(0,0.85fr) minmax(0,1.15fr)">
        <div data-print="hide" className="flex flex-col gap-3">
          <p className={cn(chromeText.xs, 'm-0 font-semibold tracking-wide text-ink3 uppercase')}>
            Badge options
          </p>
          <div className="flex flex-col gap-2">
            <ErpSwitch label="Show employment status" checked={showStatus} onChange={setShowStatus} />
            <ErpSwitch label="Show join date" checked={showJoinDate} onChange={setShowJoinDate} />
            {email ? (
              <ErpSwitch label="Show work email" checked={showEmail} onChange={setShowEmail} />
            ) : null}
          </div>
          <p className={cn(chromeText.xs, 'm-0 border-t border-edge pt-3 text-ink3')}>
            Only the badge preview on the right is printed.
          </p>
        </div>

        <PrintPreviewPanel badge="ID badge">
          <div className="mx-auto w-full max-w-xs overflow-hidden rounded-2xl border border-neutral-200 bg-white text-neutral-900 shadow-sm print:border-neutral-300 print:shadow-none">
            <div className="flex items-center justify-between border-b border-neutral-200 bg-neutral-50 px-4 py-3 text-neutral-900">
              <span className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
                <IdCardIcon aria-hidden="true" className="size-4 text-emerald-600" />
                <span>{company?.name ?? 'Workspace ID'}</span>
              </span>
              <span
                className={cn(
                  chromeText.xs,
                  'rounded-[var(--radius)] border border-neutral-200 bg-white px-2 py-0.5 font-mono font-medium text-neutral-700',
                )}
              >
                {code || 'EMP'}
              </span>
            </div>

            <div className="flex flex-col items-center px-5 py-5 text-center">
              <Monogram name={name} size="lg" />
              <h3 className="mt-3 text-base font-bold text-neutral-900">{name}</h3>
              <p className={cn(chromeText.xs, 'mt-0.5 font-medium text-neutral-600')}>{title}</p>
              {showStatus ? (
                <div className="mt-2">
                  <StatusChip option={optionOf(EMPLOYMENT_STATUS, record['employment_status'])} />
                </div>
              ) : null}
            </div>

            <dl className="grid grid-cols-2 gap-2 border-t border-neutral-200 bg-neutral-50/70 px-4 py-3 text-start">
              <div>
                <dt className={cn(chromeText.xs, 'text-neutral-500')}>Badge ID</dt>
                <dd className={cn(chromeText.xs, 'm-0 font-mono font-semibold text-neutral-900')}>
                  {code || '—'}
                </dd>
              </div>
              {showJoinDate ? (
                <div>
                  <dt className={cn(chromeText.xs, 'text-neutral-500')}>Joined</dt>
                  <dd
                    className={cn(
                      chromeText.xs,
                      'm-0 font-medium text-neutral-900 tabular-nums',
                    )}
                  >
                    {hire ? dayText(hire) : '—'}
                  </dd>
                </div>
              ) : null}
              {showEmail && email && (
                <div className="col-span-2">
                  <dt className={cn(chromeText.xs, 'text-neutral-500')}>Work email</dt>
                  <dd className={cn(chromeText.xs, 'm-0 truncate text-neutral-700')}>{email}</dd>
                </div>
              )}
            </dl>
          </div>
        </PrintPreviewPanel>
      </ErpColumns>
    </Sheet>
  );
}
