import { useMemo, useState } from 'react';
import { ShieldCheckIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import type { ApprovalNeed } from '../lib/approval';
import type { TaxExemptOverride } from '../lib/cart';
import { ManagerApproval } from './ManagerApproval';

const REASON_PRESETS = [
  'Diplomatic / Embassy exemption',
  'Registered charity / NGO',
  'Reseller / Wholesale certificate',
  'Export / Duty-free',
  'Government entity',
] as const;

/**
 * Manager-approved order-level tax-exempt override dialog.
 * Always requires verified Manager PIN / remote approval (`tax_exempt_override`)
 * before applying, matching backend enforcement in `processSaleTransaction`.
 */
export function TaxExemptDialog({
  open,
  session,
  currentOverride,
  currentTaxAmount,
  money,
  onApply,
  onClear,
  onClose,
}: {
  readonly open: boolean;
  readonly session: ErpRecord;
  readonly currentOverride: TaxExemptOverride | null;
  readonly currentTaxAmount: number;
  readonly money: (n: number) => string;
  readonly onApply: (override: TaxExemptOverride) => void;
  readonly onClear: () => void;
  readonly onClose: () => void;
}) {
  const [reason, setReason] = useState(currentOverride?.reason ?? '');
  const [certificate, setCertificate] = useState(currentOverride?.certificate ?? '');
  const sessionId = String(session.id ?? '');

  const need = useMemo<ApprovalNeed>(
    () => ({
      action: 'tax_exempt_override',
      resourceId: sessionId,
      amount: currentTaxAmount > 0 ? currentTaxAmount : null,
      discountPct: null,
      message: 'A manager PIN or remote approval is required to make this order tax-exempt.',
      rule: null,
      refused: false,
      tokenField: 'tax_exempt_approval_token',
      title: 'Approve tax-exempt override',
    }),
    [sessionId, currentTaxAmount],
  );

  const reasonReady = reason.trim().length >= 3;

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      title="Order tax-exempt override"
      subtitle="Requires manager PIN approval · recorded on sale & receipt"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <ShieldCheckIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <ErpDialogCancel>Close</ErpDialogCancel>
          {currentOverride && (
            <Btn
              size="sm"
              variant="danger"
              icon={<Trash2Icon className="size-3.5" />}
              onClick={() => {
                onClear();
                onClose();
              }}
            >
              Remove exemption
            </Btn>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {currentOverride ? (
          <div className="rounded-[var(--radius)] border border-good/40 bg-goodbg/60 p-3">
            <p className={cn(chromeText.sm, 'm-0 font-semibold text-good')}>
              Tax-exempt override active on this order
            </p>
            <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink')}>
              Reason: <strong>{currentOverride.reason}</strong>
              {currentOverride.certificate ? ` · Cert #${currentOverride.certificate}` : ''}
            </p>
          </div>
        ) : (
          <>
            {currentTaxAmount > 0 && (
              <div className="flex items-center justify-between rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)]/50 px-3 py-2">
                <span className={cn(chromeText.xs, 'text-ink2')}>Tax to waive on this order</span>
                <strong className={cn(chromeText.sm, 'erp-num text-[var(--eh-ink)]')}>
                  {money(currentTaxAmount)}
                </strong>
              </div>
            )}

            <div className="flex flex-wrap gap-1.5" role="group" aria-label="Exemption reasons">
              {REASON_PRESETS.map((preset) => (
                <button
                  tabIndex={0}
                  key={preset}
                  type="button"
                  onClick={() => setReason(preset)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'h-7 rounded-full border px-2.5 font-medium transition-colors active:scale-[0.97]',
                    reason === preset
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                      : 'border-edge bg-panel2/50 text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
                  )}
                >
                  {preset}
                </button>
              ))}
            </div>

            <Field
              dense
              label="Exemption reason"
              required
              hint="Printed on the receipt & audit log."
            >
              <TextInput
                autoFocus
                autoComplete="off"
                placeholder="Enter reason (e.g. Diplomatic exemption)"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>

            <Field dense label="Tax-exempt certificate # (optional)">
              <TextInput
                autoComplete="off"
                placeholder="e.g. EX-2026-9941"
                value={certificate}
                onChange={(e) => setCertificate(e.target.value)}
              />
            </Field>

            {reasonReady ? (
              <ManagerApproval
                need={need}
                session={session}
                reason={[reason.trim(), certificate.trim() ? `Cert #${certificate.trim()}` : '']
                  .filter(Boolean)
                  .join(' · ')}
                money={money}
                onApproved={(token) => {
                  onApply({
                    reason: reason.trim(),
                    certificate: certificate.trim(),
                    approvalToken: token,
                  });
                  onClose();
                }}
              />
            ) : (
              <p
                className={cn(
                  chromeText.xs,
                  'm-0 rounded-[var(--radius)] border border-dashed border-edge bg-panel2/30 px-3 py-2.5 text-ink3',
                )}
              >
                Select or enter an exemption reason above to unlock Manager PIN verification.
              </p>
            )}
          </>
        )}
      </div>
    </ErpDialog>
  );
}
