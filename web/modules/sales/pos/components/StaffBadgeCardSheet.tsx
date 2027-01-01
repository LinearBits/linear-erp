import { PrinterIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpDialog } from '@erp/components/ErpDialog';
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

  return (
    <ErpDialog
      open
      size="small"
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
            <QrSvg value={payload} size={168} level="M" label={`QR badge for ${member.name}`} />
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
            <code className="font-mono text-[12px] text-ink3">{payload}</code>
            <CopyButton value={payload} label="Copy the badge code" />
          </div>
        </div>
      )}
    </ErpDialog>
  );
}
