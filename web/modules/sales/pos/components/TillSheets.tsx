import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDownToLineIcon,
  ArrowUpFromLineIcon,
  CalculatorIcon,
  DoorOpenIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency, useErpRole } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { approvalNeedFrom, type ApprovalNeed } from '../lib/approval';
import { currencyDecimals, parseAmount } from '../lib/checkout';
import { countedTotal, type DenominationCount } from '../lib/denominations';
import { evaluatePosSessionOpenPolicy } from '../lib/posPolicies';
import { openTill, recordDrawerCash } from '../lib/posApi';
import { fetchPosUsers } from '../lib/posRegisterApi';
import { tillStaffMember } from '../lib/tillStaff';
import { invalidateTills, useAttemptKey, useRegisters } from '../lib/usePos';
import { errorText } from '../lib/errors';
import { DenominationCounter, FloatPresets } from './DenominationCounter';
import { useFieldErrors } from './focusHelpers';
import { SheetForm, tillLabel } from './TillSheetParts';

export { CloseTillSheet } from './CloseTillSheet';
export { tillLabel } from './TillSheetParts';

function formatOpenTillError(message: string): string {
  if (/not linked to an employee/i.test(message)) {
    return `${message}. Link your account to an active employee in HR → Employees, or ask an administrator.`;
  }
  return message;
}

/** Opens a till on a register with quick float presets and optional bill/coin count. */
export function OpenTillSheet({
  onClose,
  onOpened,
  terminalRegisterId,
}: {
  readonly onClose: () => void;
  readonly onOpened?: ((session: ErpRecord) => void) | undefined;
  readonly terminalRegisterId?: string | undefined;
}) {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const role = useErpRole();
  const decimals = currencyDecimals(currency);
  const canPickCashier = !terminalRegisterId && can('pos:admin');
  const posUsers = useErpResource(canPickCashier ? 'pos:users' : null, fetchPosUsers);
  const staff = useMemo(
    () => (posUsers.data ?? []).map((row) => tillStaffMember(row)).filter((m) => m.employeeId),
    [posUsers.data],
  );
  const selfStaff = useMemo(() => staff.find((m) => m.isYou), [staff]);
  const registers = useRegisters();
  const allRows = registers.data?.items ?? [];
  const ownRows = allRows.filter((r) => r.id === terminalRegisterId);
  const rows = ownRows.length > 0 ? ownRows : allRows;
  const [registerId, setRegisterId] = useState('');
  const [cashierId, setCashierId] = useState('');
  const [float, setFloat] = useState('');
  const [showDenoms, setShowDenoms] = useState(false);
  const [denoms, setDenoms] = useState<DenominationCount>({});
  const [autoDefaults, setAutoDefaults] = useState({ registerId: '', float: '' });
  const autoPickedRegister = useRef(false);
  const attempt = useAttemptKey('open-till');
  const [notes, setNotes] = useState('');
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);
  const [busy, setBusy] = useState(false);
  const openingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'register' | 'cashier' | 'float'>();
  const parsedFloat = float.trim() === '' ? 0 : parseAmount(float, decimals);
  const effectiveCashierId = cashierId || selfStaff?.employeeId || '';
  const showCashierPicker = canPickCashier && staff.length > 0 && (!selfStaff || staff.length > 1);
  const needsCashierChoice =
    canPickCashier && posUsers.data !== undefined && !selfStaff && staff.length > 0;

  useEffect(() => {
    if (!canPickCashier || cashierId || selfStaff || staff.length !== 1) return;
    setCashierId(staff[0]!.employeeId);
  }, [canPickCashier, cashierId, selfStaff, staff]);

  const openPolicy = useErpResource(
    registerId && parsedFloat !== null
      ? `pos:session-open-policy:${registerId}:${parsedFloat}:${role ?? ''}:${effectiveCashierId}`
      : null,
    (signal) =>
      evaluatePosSessionOpenPolicy(
        {
          registerId,
          ...(effectiveCashierId ? { cashierId: effectiveCashierId } : {}),
          cashierRole: role ?? 'cashier',
          openingFloat: parsedFloat ?? 0,
        },
        signal,
      ),
  );

  const pickRegister = (id: string) => {
    setRegisterId(id);
    const preset = Number(rows.find((r) => r.id === id)?.['opening_balance']);
    if (Number.isFinite(preset) && preset > 0) setFloat(String(preset));
  };

  useEffect(() => {
    if (autoPickedRegister.current || registerId !== '') return;
    const unlocked = rows.filter(
      (r) => (r['status'] !== 'open' || r.id === terminalRegisterId) && typeof r.id === 'string',
    );
    if (unlocked.length === 1 && typeof unlocked[0]?.id === 'string') {
      autoPickedRegister.current = true;
      const id = unlocked[0].id;
      const preset = Number(unlocked[0]['opening_balance']);
      const presetFloat = Number.isFinite(preset) && preset > 0 ? String(preset) : '';
      setAutoDefaults({ registerId: id, float: presetFloat });
      setRegisterId(id);
      if (presetFloat) setFloat(presetFloat);
    }
  }, [registerId, rows, terminalRegisterId]);

  const inUse = rows.find((r) => r.id === registerId)?.['status'] === 'open';

  const submit = async (approvalToken?: string) => {
    if (openingRef.current) return;
    const amount = float.trim() === '' ? 0 : parseAmount(float, decimals);
    if (!registerId) return fields.fail('register', 'Choose a register.');
    if (needsCashierChoice && !cashierId) {
      return fields.fail('cashier', 'Choose the cashier working this till.');
    }
    if (amount === null) return fields.fail('float', 'Enter the opening cash as an amount.');
    openingRef.current = true;
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    try {
      const signature = JSON.stringify([
        registerId,
        cashierId,
        amount,
        notes.trim(),
        approvalToken ?? '',
      ]);
      const session = cashierId
        ? await openTill(
            registerId,
            amount,
            notes,
            approvalToken,
            attempt.keyFor(signature),
            cashierId,
          )
        : await openTill(registerId, amount, notes, approvalToken, attempt.keyFor(signature));
      attempt.done();
      invalidateTills();
      toast.push('Till opened', 'success');
      onOpened?.(session);
      onClose();
    } catch (err) {
      const need = approvalNeedFrom(err);
      if (need?.action === 'open_session') setApproval(need);
      else setError(formatOpenTillError(errorText(err, 'The till did not open.')));
    } finally {
      openingRef.current = false;
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      size={showDenoms ? 'large' : 'medium'}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <DoorOpenIcon className="size-4" aria-hidden="true" />
        </span>
      }
      approval={
        approval
          ? {
              need: approval,
              session: {
                register_id: registerId,
                register_name: rows.find((r) => r.id === registerId)?.['name'],
              },
              reason: notes,
              money: (n) => formatMoney(n, currency),
              onApproved: (token) => void submit(token),
              onEdit: () => setApproval(null),
            }
          : undefined
      }
      title="Open a till"
      subtitle="Starts your cashier session on a register"
      submitLabel="Open till"
      busy={busy}
      dirty={
        registerId !== autoDefaults.registerId ||
        cashierId !== '' ||
        float.trim() !== autoDefaults.float ||
        notes.trim() !== ''
      }
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      {(error ?? registers.error) && <ErpFormError>{error ?? registers.error}</ErpFormError>}
      <Field
        dense
        label="Register"
        required
        error={fields.errorOf('register')}
        {...(registers.data && rows.length === 0
          ? { hint: 'No active register yet.' }
          : inUse
            ? {
                hint: 'Someone already has this register open. They, or a manager from Open tills, must close it before you can open it.',
              }
            : {})}
      >
        <select
          className={INPUT_CLS}
          value={registerId}
          required
          onChange={(e) => pickRegister(e.target.value)}
        >
          <option value="">Choose…</option>
          {rows.map((row) => (
            <option key={String(row.id)} value={String(row.id)}>
              {pickRecordLabel(row)}
              {row['status'] === 'open' ? ' (open)' : ''}
            </option>
          ))}
        </select>
      </Field>
      {showCashierPicker && (
        <Field
          dense
          label="Cashier"
          required={needsCashierChoice}
          error={fields.errorOf('cashier')}
          hint={
            needsCashierChoice
              ? 'Your account is not linked to an employee in this company. Choose the cashier working this till.'
              : 'Defaults to you, or pick another active cashier to open on their behalf.'
          }
        >
          <select
            className={INPUT_CLS}
            value={cashierId}
            required={needsCashierChoice}
            onChange={(e) => setCashierId(e.target.value)}
          >
            {selfStaff ? (
              <option value="">{selfStaff.name} (You)</option>
            ) : (
              <option value="">Choose a cashier…</option>
            )}
            {staff
              .filter((m) => !selfStaff || m.employeeId !== selfStaff.employeeId)
              .map((m) => (
                <option key={m.employeeId} value={m.employeeId}>
                  {m.name}
                  {m.employeeNumber ? ` (${m.employeeNumber})` : ''}
                </option>
              ))}
          </select>
        </Field>
      )}
      <div className="flex flex-col gap-2">
        <div className="flex items-end gap-2">
          <Field
            dense
            label="Opening cash"
            hint="The float counted into the drawer."
            error={fields.errorOf('float')}
            className="flex-1"
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={float}
              placeholder={formatMoney(0, currency)}
              onChange={(e) => setFloat(e.target.value)}
            />
          </Field>
          <Btn
            size="sm"
            variant={showDenoms ? 'primary' : 'ghost'}
            className="mb-5 shrink-0"
            icon={<CalculatorIcon className="size-3.5" />}
            onClick={() => setShowDenoms((v) => !v)}
          >
            Bills
          </Btn>
        </div>
        <FloatPresets
          currency={currency}
          active={parsedFloat}
          onPick={(amount) => {
            setFloat(String(amount));
            setDenoms({});
          }}
        />
        {showDenoms && (
          <DenominationCounter
            currency={currency}
            count={denoms}
            compact
            onChange={(next) => {
              setDenoms(next);
              const sum = countedTotal(next, currency);
              setFloat(sum > 0 ? String(sum) : '0');
            }}
          />
        )}
      </div>
      <Field dense label="Notes">
        <TextArea rows={2} value={notes} onChange={(e) => setNotes(e.target.value)} />
      </Field>
      {openPolicy.data && (!openPolicy.data.allowed || openPolicy.data.requireManager) && (
        <p
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center gap-x-2 gap-y-1',
            openPolicy.data.allowed ? 'text-warn' : 'text-bad',
          )}
        >
          <span>
            {openPolicy.data.rejectionReason ||
              (openPolicy.data.requireManager
                ? 'Opening policy requires manager verification for this float.'
                : 'Session opening is restricted by store policy.')}
          </span>
          <LogicFlowInlineLink
            target={{ kind: 'rule', id: 'pos.session.open', title: 'Till open policy' }}
          >
            View rule flow
          </LogicFlowInlineLink>
        </p>
      )}
    </SheetForm>
  );
}

const REASON_TYPE = { in: 'cash_in', out: 'cash_out' } as const;
const OTHER = '__other';

/** Pay in (float from safe) or pay out (safe drop) with optional bill/coin count. */
export function CashSheet({
  session,
  direction,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly direction: 'in' | 'out';
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const decimals = currencyDecimals(currency);
  const attempt = useAttemptKey('cashmove');
  const reasons = useErpResource('entity:CashTransactionReason:pos-active', (s) =>
    listEntities('CashTransactionReason', {
      filter: { is_active: true },
      sort: 'display_order',
      size: 100,
      fields: ['id', 'label', 'name', 'reason_type'],
      signal: s,
    }),
  );
  const options = (reasons.data?.items ?? []).filter((r) => {
    const type = String(r['reason_type'] ?? 'both');
    return type === 'both' || type === REASON_TYPE[direction];
  });
  const [amount, setAmount] = useState('');
  const [showDenoms, setShowDenoms] = useState(false);
  const [denoms, setDenoms] = useState<DenominationCount>({});
  const [reasonId, setReasonId] = useState('');
  const [autoReasonId, setAutoReasonId] = useState('');
  const autoPickedReason = useRef(false);
  const [other, setOther] = useState('');
  const [notes, setNotes] = useState('');
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);
  const [busy, setBusy] = useState(false);
  const submittingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'amount' | 'reason' | 'other'>();

  useEffect(() => {
    if (autoPickedReason.current || reasonId !== '') return;
    const first = options[0];
    if (first && typeof first.id === 'string') {
      autoPickedReason.current = true;
      setAutoReasonId(first.id);
      setReasonId(first.id);
    }
  }, [options, reasonId]);

  const submit = async (approvalToken?: string) => {
    if (submittingRef.current) return;
    const value = parseAmount(amount, decimals);
    const chosen = options.find((r) => r.id === reasonId);
    const reason = reasonId === OTHER ? other.trim() : chosen ? pickRecordLabel(chosen) : '';
    if (value === null || value <= 0) return fields.fail('amount', 'Enter an amount above zero.');
    if (!reason) {
      return fields.fail(reasonId === OTHER ? 'other' : 'reason', 'Say why the cash moves.');
    }
    submittingRef.current = true;
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    try {
      const signature = JSON.stringify([session.id, direction, value, reason, notes.trim()]);
      await recordDrawerCash({
        session,
        direction,
        amount: value,
        reason,
        notes,
        idempotencyKey: attempt.keyFor(signature),
        approvalToken,
      });
      invalidateTills();
      toast.push(direction === 'in' ? 'Cash paid in' : 'Cash paid out', 'success');
      onClose();
    } catch (err) {
      const need = approvalNeedFrom(err);
      if (need?.action === 'cash_out') setApproval(need);
      else setError(errorText(err, 'The cash movement was not recorded.'));
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      size={showDenoms ? 'large' : 'medium'}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          {direction === 'in' ? (
            <ArrowDownToLineIcon className="size-4" aria-hidden="true" />
          ) : (
            <ArrowUpFromLineIcon className="size-4" aria-hidden="true" />
          )}
        </span>
      }
      approval={
        approval
          ? {
              need: approval,
              session,
              reason: [
                reasonId === OTHER ? other : options.find((r) => r.id === reasonId)?.['label'],
                notes,
              ]
                .filter(Boolean)
                .join(' · '),
              money: (n) => formatMoney(n, currency),
              onApproved: (token) => void submit(token),
              onEdit: () => setApproval(null),
            }
          : undefined
      }
      title={direction === 'in' ? 'Pay in' : 'Pay out'}
      subtitle={tillLabel(session)}
      submitLabel={direction === 'in' ? 'Pay in' : 'Pay out'}
      busy={busy}
      dirty={amount.trim() !== '' || reasonId !== autoReasonId || notes.trim() !== ''}
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {direction === 'in'
          ? 'Cash added to the drawer from the safe.'
          : 'Cash taken from the drawer to the safe (safe drop).'}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      {reasons.error && (
        <LoadFailed
          quiet
          what="cash movement reasons"
          error={reasons.error}
          onRetry={reasons.reload}
        />
      )}
      <div className="flex flex-col gap-2">
        <div className="flex items-end gap-2">
          <Field dense label="Amount" required error={fields.errorOf('amount')} className="flex-1">
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={amount}
              required
              placeholder={formatMoney(0, currency)}
              onChange={(e) => setAmount(e.target.value)}
            />
          </Field>
          <Btn
            size="sm"
            variant={showDenoms ? 'primary' : 'ghost'}
            className="shrink-0"
            icon={<CalculatorIcon className="size-3.5" />}
            onClick={() => setShowDenoms((v) => !v)}
          >
            Count bills
          </Btn>
        </div>
        {showDenoms && (
          <DenominationCounter
            currency={currency}
            count={denoms}
            compact
            onChange={(next) => {
              setDenoms(next);
              const sum = countedTotal(next, currency);
              setAmount(sum > 0 ? String(sum) : '');
            }}
          />
        )}
      </div>
      <Field dense label="Reason" required error={fields.errorOf('reason')}>
        <select
          className={INPUT_CLS}
          value={reasonId}
          required
          onChange={(e) => setReasonId(e.target.value)}
        >
          <option value="">Choose…</option>
          {options.map((r) => (
            <option key={String(r.id)} value={String(r.id)}>
              {pickRecordLabel(r)}
            </option>
          ))}
          <option value={OTHER}>Other…</option>
        </select>
      </Field>
      {reasonId === OTHER && (
        <Field dense label="Other reason" required error={fields.errorOf('other')}>
          <TextInput
            placeholder="Change for the parking meter"
            value={other}
            required
            onChange={(e) => setOther(e.target.value)}
          />
        </Field>
      )}
      <Field dense label="Notes">
        <TextArea rows={2} value={notes} onChange={(e) => setNotes(e.target.value)} />
      </Field>
    </SheetForm>
  );
}
