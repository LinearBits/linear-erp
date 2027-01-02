import { useEffect, useMemo, useRef, useState } from 'react';
import {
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
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency, useErpRole } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { ErpSwitch } from '@erp/components/PageKit';
import { approvalNeedFrom, type ApprovalNeed } from '../lib/approval';
import { currencyDecimals, parseAmount } from '../lib/checkout';
import { countedTotal, type DenominationCount } from '../lib/denominations';
import { errorText } from '../lib/errors';
import { openTill } from '../lib/posApi';
import { evaluatePosSessionOpenPolicy } from '../lib/posPolicies';
import { fetchPosUsers } from '../lib/posRegisterApi';
import { tillStaffMember } from '../lib/tillStaff';
import { invalidateTills, useAttemptKey } from '../lib/usePos';
import { DenominationCounter, FloatPresets } from './DenominationCounter';
import { useFieldErrors } from './focusHelpers';
import { ManagerApproval } from './ManagerApproval';

function formatOpenTillError(message: string): string {
  if (/not linked to an employee/i.test(message)) {
    return `${message}. Link your account to an active employee in HR → Employees, or ask an administrator.`;
  }
  return message;
}

export function TillCommandOpenForm({
  formId,
  registers,
  registersError,
  initialRegisterId,
  terminalRegisterId,
  onOpened,
  onBusyChange,
  onApprovalChange,
}: {
  readonly formId: string;
  readonly registers: readonly ErpRecord[];
  readonly registersError: string | null;
  readonly initialRegisterId: string;
  readonly terminalRegisterId?: string | undefined;
  readonly onOpened: (session: ErpRecord) => void;
  readonly onBusyChange: (busy: boolean) => void;
  readonly onApprovalChange: (hasApproval: boolean, clearApproval: () => void) => void;
}) {
  const can = useErpCan();
  const currency = useErpCurrency();
  const role = useErpRole();
  const toast = useToast();
  const decimals = currencyDecimals(currency);
  const canPickCashier = !terminalRegisterId && can('pos:admin');
  const posUsers = useErpResource(canPickCashier ? 'pos:users' : null, fetchPosUsers);
  const staff = useMemo(
    () => (posUsers.data ?? []).map((row) => tillStaffMember(row)).filter((m) => m.employeeId),
    [posUsers.data],
  );
  const selfStaff = useMemo(() => staff.find((m) => m.isYou), [staff]);
  const [registerId, setRegisterId] = useState(initialRegisterId);
  const [cashierId, setCashierId] = useState('');
  const [floatText, setFloatText] = useState(() => {
    const reg = registers.find((r) => String(r.id ?? '') === initialRegisterId);
    const preset = Number(reg?.['opening_balance']);
    return Number.isFinite(preset) && preset > 0 ? String(preset) : '';
  });
  const [byDenom, setByDenom] = useState(false);
  const [denomCount, setDenomCount] = useState<DenominationCount>({});
  const [notes, setNotes] = useState('');
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const openingRef = useRef(false);
  const attempt = useAttemptKey('open-till-cmd');
  const fields = useFieldErrors<'register' | 'cashier' | 'float'>();

  useEffect(() => {
    if (!canPickCashier || cashierId || selfStaff || staff.length !== 1) return;
    setCashierId(staff[0]!.employeeId);
  }, [canPickCashier, cashierId, selfStaff, staff]);

  useEffect(() => {
    if (initialRegisterId && initialRegisterId !== registerId) {
      setRegisterId(initialRegisterId);
      const reg = registers.find((r) => String(r.id ?? '') === initialRegisterId);
      const preset = Number(reg?.['opening_balance']);
      setFloatText(Number.isFinite(preset) && preset > 0 ? String(preset) : '');
      setByDenom(false);
    }
  }, [initialRegisterId, registerId, registers]);

  useEffect(() => {
    if (registerId || registers.length === 0) return;
    const closed = registers.filter(
      (r) => r['status'] !== 'open' || String(r.id ?? '') === terminalRegisterId,
    );
    if (closed.length === 1 && typeof closed[0]?.id === 'string') {
      const id = closed[0].id;
      setRegisterId(id);
      const preset = Number(closed[0]['opening_balance']);
      if (Number.isFinite(preset) && preset > 0) setFloatText(String(preset));
    }
  }, [registerId, registers, terminalRegisterId]);

  useEffect(() => {
    onBusyChange(busy);
  }, [busy, onBusyChange]);

  useEffect(() => {
    onApprovalChange(approval !== null, () => setApproval(null));
  }, [approval, onApprovalChange]);

  const selectedReg = registers.find((r) => String(r.id ?? '') === registerId);
  const defaultFloatNum = Number(selectedReg?.['opening_balance']);
  const defaultFloat =
    Number.isFinite(defaultFloatNum) && defaultFloatNum > 0 ? defaultFloatNum : undefined;

  const parsedFloat = byDenom
    ? countedTotal(denomCount, currency)
    : floatText.trim() === ''
      ? 0
      : parseAmount(floatText, decimals);

  const effectiveCashierId = cashierId || selfStaff?.employeeId || '';
  const showCashierPicker = canPickCashier && staff.length > 0 && (!selfStaff || staff.length > 1);
  const needsCashierChoice =
    canPickCashier && posUsers.data !== undefined && !selfStaff && staff.length > 0;

  const openPolicy = useErpResource(
    registerId && parsedFloat !== null
      ? `pos:session-open-policy:cmd:${registerId}:${parsedFloat}:${role ?? ''}:${effectiveCashierId}`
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

  const submitOpen = async (approvalToken?: string) => {
    if (openingRef.current) return;
    if (!registerId) return fields.fail('register', 'Choose a register.');
    if (needsCashierChoice && !cashierId) {
      return fields.fail('cashier', 'Choose the cashier working this till.');
    }
    if (parsedFloat === null) return fields.fail('float', 'Enter the opening cash as an amount.');
    openingRef.current = true;
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    try {
      const signature = JSON.stringify([
        registerId,
        cashierId,
        parsedFloat,
        notes.trim(),
        approvalToken ?? '',
      ]);
      const session = cashierId
        ? await openTill(
            registerId,
            parsedFloat,
            notes,
            approvalToken,
            attempt.keyFor(signature),
            cashierId,
          )
        : await openTill(registerId, parsedFloat, notes, approvalToken, attempt.keyFor(signature));
      attempt.done();
      invalidateTills();
      toast.push('Till opened', 'success');
      onOpened(session);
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
    <form
      id={formId}
      ref={fields.formRef}
      noValidate
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (!busy && !approval) void submitOpen();
      }}
    >
      {(error ?? registersError) && <ErpFormError>{error ?? registersError}</ErpFormError>}
      {approval && (
        <ManagerApproval
          need={approval}
          session={{ register_id: registerId, register_name: selectedReg?.['name'] }}
          reason={notes}
          money={(n) => formatMoney(n, currency)}
          onApproved={(token) => void submitOpen(token)}
        />
      )}
      <div inert={approval ? true : undefined} className="flex flex-col gap-3">
        <Field label="Register" required error={fields.errorOf('register')}>
          <select
            className={INPUT_CLS}
            value={registerId}
            required
            onChange={(e) => {
              const id = e.target.value;
              setRegisterId(id);
              const reg = registers.find((r) => String(r.id ?? '') === id);
              const preset = Number(reg?.['opening_balance']);
              setFloatText(Number.isFinite(preset) && preset > 0 ? String(preset) : '');
              setByDenom(false);
            }}
          >
            <option value="">Choose a register…</option>
            {registers.map((row) => (
              <option key={String(row.id)} value={String(row.id)}>
                {pickRecordLabel(row)}
                {row['status'] === 'open' ? ' (open)' : ''}
              </option>
            ))}
          </select>
        </Field>
        {showCashierPicker && (
          <Field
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
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Opening float</span>
            <ErpSwitch checked={byDenom} onChange={setByDenom} label="Count by notes & coins" />
          </div>
          {!byDenom && (
            <FloatPresets
              currency={currency}
              defaultFloat={defaultFloat}
              active={parsedFloat}
              onPick={(amount) => setFloatText(amount === 0 ? '' : String(amount))}
            />
          )}
          {byDenom ? (
            <DenominationCounter currency={currency} count={denomCount} onChange={setDenomCount} />
          ) : (
            <Field label="Opening cash" error={fields.errorOf('float')} dense>
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                value={floatText}
                placeholder={formatMoney(0, currency)}
                onChange={(e) => setFloatText(e.target.value)}
              />
            </Field>
          )}
        </div>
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
                  ? 'Opening policy requires manager PIN verification for this float.'
                  : 'Session opening is restricted by store policy.')}
            </span>
            <LogicFlowInlineLink
              target={{ kind: 'rule', id: 'pos.session.open', title: 'Till open policy' }}
            >
              View rule flow
            </LogicFlowInlineLink>
          </p>
        )}
        <Field label="Shift note" dense>
          <TextArea
            rows={2}
            placeholder="Optional handover or float note"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </Field>
      </div>
    </form>
  );
}
