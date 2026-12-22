import { PrinterIcon } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { Sheet } from '@erp/components/Sheet';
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

  return (
    <Sheet
      open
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
            onClick={() => window.print()}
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
        <div className="mx-auto flex max-w-xs flex-col items-center gap-3 rounded-[var(--radius)] border border-border-default bg-surface-100 p-5 text-center">
          <div className="rounded-[var(--radius)] border border-border-default bg-white p-3">
            <QRCodeSVG
              value={payload}
              size={168}
              level="M"
              includeMargin={false}
              bgColor="#ffffff"
              fgColor="#0a0a0a"
            />
          </div>
          <div className="space-y-1">
            <p className="text-base font-semibold text-ink">{member.name}</p>
            <div className="flex flex-wrap items-center justify-center gap-1.5">
              <Chip tone="default" icon={null}>
                {tillRoleName(member.role)}
              </Chip>
              <span className="font-mono text-xs text-ink2">{badgeId}</span>
            </div>
          </div>
          <div className="flex items-center gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2 py-1">
            <code className="font-mono text-[0.6875rem] text-ink3">{payload}</code>
            <CopyButton value={payload} label="Copy badge QR payload" />
          </div>
        </div>
      )}
    </Sheet>
  );
}
