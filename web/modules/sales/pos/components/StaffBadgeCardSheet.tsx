import { useRef, useState } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpSwitch } from '@erp/components/PageKit';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { printElement } from '@erp/components/printFrame';
import { QrSvg } from '@erp/components/QrSvg';
import { tillRoleName, type TillStaffMember } from '../lib/tillStaff';

/**
 * Printable QR staff badge sheet for a till member. Encodes `lb-badge:<id>`
 * so camera QR scanners and barcode wedges both resolve the cashier directly.
 */
export function StaffBadgeCardSheet({
  member,
  onClose,
}: {
  readonly member: TillStaffMember;
  readonly onClose: () => void;
}) {
  const badgeId = member.badgeId.trim();
  const payload = badgeId ? `lb-badge:${badgeId}` : '';
  const cardRef = useRef<HTMLDivElement>(null);
  const [showRole, setShowRole] = useState(true);
  const [showPayload, setShowPayload] = useState(true);

  const handlePrint = () => {
    if (cardRef.current && printElement(cardRef.current, `${member.name} QR badge`)) return;
    window.print();
  };

  return (
    <ErpDialog
      open
      size={badgeId ? 'large' : 'small'}
      hue="emerald"
      onClose={onClose}
      title="Staff QR badge"
      subtitle="Scan at the paired till, then enter the PIN"
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          <Btn
            variant="primary"
            icon={<PrinterIcon className="size-3.5" />}
            disabled={!badgeId}
            onClick={handlePrint}
          >
            Print badge
          </Btn>
        </>
      }
    >
      {!badgeId ? (
        <p className={cn(chromeText.sm, 'text-ink2')}>
          Add a badge number to {member.name} first to generate a printable QR staff card.
        </p>
      ) : (
        <div className="grid items-start gap-5 @xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div data-print="hide" className="flex flex-col gap-3">
            <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5')}>
              <dt className="text-ink3">Staff member</dt>
              <dd className="m-0 font-medium text-ink">{member.name}</dd>
              <dt className="text-ink3">Role</dt>
              <dd className="m-0 text-ink2">{tillRoleName(member.role)}</dd>
              <dt className="text-ink3">Badge ID</dt>
              <dd className="m-0 font-mono text-ink">{badgeId}</dd>
            </dl>
            <div className="flex items-center gap-1 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-1.5">
              <code className="min-w-0 flex-1 truncate font-mono text-[12px] text-ink2">
                {payload}
              </code>
              <CopyButton value={payload} label="Copy the badge code" />
            </div>
            <div className="flex flex-col gap-2 border-t border-edge pt-3">
              <ErpSwitch label="Show role on badge" checked={showRole} onChange={setShowRole} />
              <ErpSwitch
                label="Show encoded payload"
                checked={showPayload}
                onChange={setShowPayload}
              />
            </div>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              Only the badge card on the right is printed.
            </p>
          </div>
          <PrintPreviewPanel badge="Badge card" hint="Scan at the till camera or barcode reader.">
            <div
              ref={cardRef}
              data-paper
              className="mx-auto flex w-full max-w-xs flex-col items-center gap-3 rounded-xl border border-neutral-200 bg-white p-5 text-center text-neutral-900 shadow-sm"
            >
              <div className="rounded-lg border border-neutral-200 bg-white p-3">
                <QrSvg
                  value={payload}
                  size={168}
                  level="M"
                  label={`QR badge for ${member.name}`}
                />
              </div>
              <div className="space-y-1">
                <p className="text-base font-semibold text-neutral-900">{member.name}</p>
                <div className="flex flex-wrap items-center justify-center gap-1.5">
                  {showRole ? (
                    <Chip tone="default" icon={null}>
                      {tillRoleName(member.role)}
                    </Chip>
                  ) : null}
                  <span className="font-mono text-xs text-neutral-600">{badgeId}</span>
                </div>
              </div>
              {showPayload ? (
                <code className="rounded border border-neutral-200 bg-neutral-50 px-2 py-1 font-mono text-[12px] text-neutral-700">
                  {payload}
                </code>
              ) : null}
            </div>
          </PrintPreviewPanel>
        </div>
      )}
    </ErpDialog>
  );
}
