import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { usePointsBalance } from '../lib/loyaltyApi';
import {
  ADJUST_REASONS,
  adjustBody,
  adjustDraft,
  adjustPath,
  draftChanged,
  errorText,
  formatPoints,
  newAdjustKey,
  type AdjustDraft,
  type AdjustField,
} from '../lib/loyaltyHub';

/**
 * Award or take back points by hand, with the reason the ledger records
 * (`reference_type`) and an optional reference (a ticket number). The loyalty
 * routes keep `sale` and `return` for checkout's own postings. Taking back is
 * a correction: it lowers lifetime earnings too, so the tier follows. Each
 * adjustment is sent under its own key, kept while it is retried, so a second
 * grant is never mistaken for a retry of the first.
 */
export function AdjustPointsSheet({
  open,
  onClose,
  onSaved,
  customerId: initialCustomer = '',
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly onSaved?: (() => void) | undefined;
  readonly customerId?: string | undefined;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLElement>(null);
  const [start, setStart] = useState(() => adjustDraft(initialCustomer));
  const [draft, setDraft] = useState(start);
  const [invalid, setInvalid] = useState<{
    readonly field: AdjustField;
    readonly error: string;
  } | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const writing = useRef(false);
  const attemptKey = useRef<string | null>(null);
  const { kind, customerId, points, reason, reference } = draft;
  const balance = usePointsBalance(customerId, open);
  const balanceError = balance.error ?? balance.lastError;
  const current = balance.data ?? null;
  const amount = Number(points);
  const after =
    current !== null && Number.isFinite(amount)
      ? current + (kind === 'award' ? amount : -amount)
      : null;
  const { guard, prompt } = useUnsavedChanges(open && draftChanged(draft, start), {
    body: 'The points change you entered has not been recorded.',
  });

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  useEffect(() => {
    if (open) return;
    const fresh = adjustDraft(initialCustomer);
    attemptKey.current = null;
    setStart(fresh);
    setDraft(fresh);
    setInvalid(null);
    setError(null);
  }, [initialCustomer, open]);

  const edit = (patch: Partial<AdjustDraft>) => {
    setDraft((now) => ({ ...now, ...patch }));
    setError(null);
    setInvalid(null);
  };
  const fieldError = (field: AdjustField) => (invalid?.field === field ? invalid.error : undefined);
  const close = () =>
    guard(() => {
      attemptKey.current = null;
      setDraft(start);
      setInvalid(null);
      setError(null);
      onClose();
    });

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (
      writing.current ||
      (kind === 'take-back' && (balance.loading || balanceError || current === null))
    )
      return;
    attemptKey.current ??= newAdjustKey();
    const result = adjustBody({ ...draft, balance: current, key: attemptKey.current });
    if (!result.ok) {
      setError(null);
      setInvalid({ field: result.field, error: result.error });
      setFailedTries((n) => n + 1);
      return;
    }
    writing.current = true;
    setSaving(true);
    try {
      await erpRequest(adjustPath(kind), { method: 'POST', body: result.body });
      attemptKey.current = null;
      toast.push(
        `${kind === 'award' ? 'Awarded' : 'Took back'} ${countOf(amount, 'point')}`,
        'success',
      );
      invalidateErpResources('entity:Loyalty');
      invalidateErpResources('loyalty:');
      invalidateErpResources('customers:');
      onSaved?.();
      const kept = { ...draft, reference: '' };
      setDraft(kept);
      setStart(kept);
      onClose();
    } catch (err) {
      setError(errorText(err, 'The points did not change.'));
    } finally {
      writing.current = false;
      setSaving(false);
    }
  };

  return (
    <>
      <Sheet
        open={open}
        onClose={saving ? () => undefined : close}
        title="Adjust points"
        subtitle="Recorded in the points ledger with its reason."
        footer={
          <>
            <DialogShortcutHint
              label={kind === 'award' ? 'to give' : 'to take back'}
              className="me-auto"
            />
            <Btn variant="quiet" onClick={close} disabled={saving}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              loading={saving}
              disabled={
                !customerId ||
                (kind === 'take-back' &&
                  (balance.loading || Boolean(balanceError) || current === null))
              }
            >
              {kind === 'award' ? 'Give points' : 'Take points back'}
            </Btn>
          </>
        }
      >
        <ErpStack as="form" id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
          <fieldset disabled={saving} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
            <Segments<AdjustDraft['kind']>
              label="Direction"
              value={kind}
              onChange={(next) => edit({ kind: next })}
              options={[
                { value: 'award', label: 'Give points' },
                { value: 'take-back', label: 'Take points back' },
              ]}
            />
            <Field label="Customer" required error={fieldError('customer')}>
              <RefPicker
                entity="Customer"
                name="customer_id"
                label="Customer"
                value={customerId}
                onChange={(id) => edit({ customerId: id })}
                required
              />
            </Field>
            {customerId && balanceError ? (
              <LoadFailed
                quiet
                what="their balance"
                error={balanceError}
                onRetry={balance.reload}
              />
            ) : customerId ? (
              <p className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                {balance.loading && balance.data === undefined
                  ? 'Reading their balance…'
                  : current === null
                    ? 'Not enrolled yet: giving points opens their account.'
                    : `Holds ${formatPoints(current)} ${current === 1 ? 'point' : 'points'}${after !== null && amount > 0 ? ` · ${formatPoints(after)} after this` : ''}`}
              </p>
            ) : null}
            {kind === 'take-back' &&
              !balance.loading &&
              !balanceError &&
              current !== null &&
              current >= 1 && (
                <Btn
                  variant="quiet"
                  size="xs"
                  disabled={saving}
                  onClick={() => edit({ points: String(Math.floor(current)) })}
                >
                  Use available whole points
                </Btn>
              )}
            <Field
              label="Points"
              required
              afterLabel={<SyntaxClauseChip>{kind === 'award' ? '+pts' : '−pts'}</SyntaxClauseChip>}
              error={fieldError('points')}
              quickFill={
                <QuickFillChips
                  label="Point presets"
                  activeValue={points}
                  onPick={(value) => edit({ points: value })}
                  options={['10', '25', '50', '100', '250', '500'].map((val) => ({
                    label: val,
                    value: val,
                  }))}
                />
              }
            >
              <TextInput
                placeholder="100"
                type="number"
                inputMode="numeric"
                min="1"
                step="1"
                disabled={saving}
                value={points}
                onChange={(e) => edit({ points: e.target.value })}
              />
            </Field>
            <div className="flex flex-col gap-1">
              <span
                id="adjust-points-why-label"
                className={cn(chromeText.xs, 'font-medium text-ink2')}
              >
                Why
              </span>
              <PillChoiceGroup
                aria-labelledby="adjust-points-why-label"
                value={reason}
                onChange={(value) => edit({ reason: value })}
                showIndicator={false}
                options={ADJUST_REASONS.map((r) => ({ value: r.value, label: r.label }))}
              />
              {fieldError('reason') ? (
                <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
                  {fieldError('reason')}
                </p>
              ) : null}
            </div>
            <Field label="Reference" hint="Optional: a ticket or case number the entry points to.">
              <TextInput
                placeholder="Receipt 1042"
                disabled={saving}
                value={reference}
                maxLength={60}
                autoComplete="off"
                onChange={(e) => edit({ reference: e.target.value })}
              />
            </Field>
          </fieldset>
          {error && <ErpFormError>{error}</ErpFormError>}
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
