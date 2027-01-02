import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { CalendarPlusIcon, SendIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Sheet,
  SheetCancel,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { plural } from '@/lib/utils/plural';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf, formatQuantity } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { RefPicker } from '@erp/components/RefPicker';
import { errorText } from '../lib/errors';
import type { MyLeaveType } from '../lib/selfService';
import { loadMyLeave } from '../components/me/loaders';

interface LeavePreview {
  readonly days?: number;
  readonly working_days?: number;
  readonly balance_before?: number;
  readonly balance_after?: number;
  readonly paid_days?: number;
  readonly unpaid_days?: number;
  readonly warnings?: readonly string[];
}

/**
 * Request leave: `createLeaveRequest` books the working days and routes the
 * request to its approvers. A blank employee requests the caller's own leave;
 * HR may book it for anyone. `?employee=` and `?type=` prefill the form;
 * `?from=me|profile` returns there once sent. Staff who cannot read HR records
 * pick their type from their own `getMyLeave`, which lists the active types.
 */
export default function RequestLeavePage() {
  const toast = useToast();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const from = params.get('from');
  // The server lets only HR book somebody else's leave (`leaveSubject`).
  const can = useErpCan();
  const hr = can('employees:edit');
  const formId = useId();
  const ownLeave = useReviewResource(hr ? null : 'hr:my-leave', loadMyLeave);
  const [initial] = useState(() => ({
    employeeId: hr ? (params.get('employee') ?? '') : '',
    leaveTypeId: params.get('type') ?? '',
    startDate: '',
    endDate: '',
  }));
  const [pickedEmployee, setEmployeeId] = useState(initial.employeeId);
  const employeeId = hr ? pickedEmployee : '';
  const [leaveTypeId, setLeaveTypeId] = useState(initial.leaveTypeId);
  const [autoLeaveTypeId, setAutoLeaveTypeId] = useState(initial.leaveTypeId);
  const leaveTypeInteracted = useRef(false);
  const autoLeavePicked = useRef(false);
  const [startDate, setStartDate] = useState(initial.startDate);
  const [endDate, setEndDate] = useState(initial.endDate);
  const [reason, setReason] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [dateError, setDateError] = useState<string | null>(null);
  const submitting = useRef(false);
  const retry = useRef(createRetryKey());
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const validDates = isIsoDay(startDate) && isIsoDay(endDate) && endDate >= startDate;
  const typeAvailable = Boolean(
    leaveTypeId &&
    (hr || (!ownLeave.error && ownLeave.data?.leaveTypes.some((type) => type.id === leaveTypeId))),
  );
  const previewable = validDates && typeAvailable;
  const calendarDays = validDates
    ? (Date.parse(endDate) - Date.parse(startDate)) / 86400000 + 1
    : 0;
  const pickDates = (start: string, end: string) => {
    setDateError(null);
    setError(null);
    setStartDate(start);
    setEndDate(end);
  };
  useEffect(() => {
    if (hr || autoLeavePicked.current || leaveTypeId !== '') return;
    const types = ownLeave.data?.leaveTypes ?? [];
    if (types.length === 1 && types[0]?.id) {
      autoLeavePicked.current = true;
      setAutoLeaveTypeId(types[0].id);
      setLeaveTypeId(types[0].id);
    }
  }, [hr, leaveTypeId, ownLeave.data]);

  const typeLabel = (type: MyLeaveType) => {
    if (!type.paid) return `${type.name} (unpaid)`;
    const left = ownLeave.data?.balances.find((b) => b.typeId === type.id)?.available;
    return left === undefined
      ? type.name
      : `${type.name} (${formatQuantity(left)} ${plural(left, 'day')} left in ${ownLeave.data!.year})`;
  };

  const dirty =
    !sent &&
    (employeeId !== initial.employeeId ||
      leaveTypeId !== autoLeaveTypeId ||
      startDate !== initial.startDate ||
      endDate !== initial.endDate ||
      reason.trim() !== '');
  const backTo = (employee: string) =>
    from === 'me' || !can('employees:view')
      ? erpModulePath('hr', 'me')
      : from === 'profile' && employee
        ? `${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(employee)}&tab=leave`
        : erpModulePath('hr', 'leave-requests');

  const [debouncedKey, setDebouncedKey] = useState('');
  useEffect(() => {
    if (!previewable) {
      setDebouncedKey('');
      return undefined;
    }
    const nextKey = JSON.stringify([employeeId, leaveTypeId, startDate, endDate]);
    const timer = window.setTimeout(() => setDebouncedKey(nextKey), 250);
    return () => window.clearTimeout(timer);
  }, [previewable, employeeId, leaveTypeId, startDate, endDate]);

  const currentKey = previewable
    ? JSON.stringify([employeeId, leaveTypeId, startDate, endDate])
    : '';
  const previewActive = Boolean(previewable && debouncedKey && debouncedKey === currentKey);
  const previewQuery = useReviewResource<LeavePreview>(
    previewActive ? `hr:leave-preview:${debouncedKey}` : null,
    (signal) => {
      const [emp = '', typeId = '', start = '', end = ''] = JSON.parse(debouncedKey) as string[];
      return callErpFunction<LeavePreview>(
        'previewLeaveRequest',
        {
          ...(emp ? { employee_id: emp } : {}),
          leave_type_id: typeId,
          start_date: `${start}T00:00:00Z`,
          end_date: `${end}T00:00:00Z`,
        },
        signal,
      );
    },
  );
  const shownPreview =
    previewActive && !previewQuery.error && !previewQuery.loading
      ? (previewQuery.data ?? null)
      : null;
  const shownRefusal =
    previewActive && previewQuery.error
      ? errorText(new Error(previewQuery.error), 'These dates could not be checked.')
      : null;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (sending || sent || submitting.current) return;
    if (!typeAvailable) {
      setError(
        leaveTypeId
          ? 'The selected leave type is not available. Choose another leave type.'
          : 'Choose a leave type.',
      );
      return;
    }
    if (!isIsoDay(startDate) || !isIsoDay(endDate)) {
      setDateError('Choose a valid first and last day.');
      return;
    }
    if (endDate < startDate) {
      setDateError('The leave cannot end before it starts.');
      requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    submitting.current = true;
    setSending(true);
    setError(null);
    setDateError(null);
    const payload = {
      ...(employeeId ? { employee_id: employeeId } : {}),
      leave_type_id: leaveTypeId,
      start_date: `${startDate}T00:00:00Z`,
      end_date: `${endDate}T00:00:00Z`,
      reason: reason.trim(),
    };
    try {
      const booked = await callErpFunction<{ readonly status?: string } | undefined>(
        'createLeaveRequest',
        payload,
        undefined,
        { idempotencyKey: retry.current.keyFor(JSON.stringify(payload)) },
      );
      retry.current.settle();
      setSent(true);
      invalidateErpResources('entity:LeaveRequest:');
      invalidateErpResources('entity:LeaveBalance:');
      invalidateErpResources('hr:my-leave');
      let next = 'Leave requested. Your approvers will decide it next.';
      if (employeeId) next = 'Leave requested. It now waits for an approver to decide.';
      if (booked?.status === 'approved')
        next = 'Leave approved. Your approval rule asks nobody to decide it.';
      toast.push(next, 'success');
      void navigate(backTo(employeeId));
    } catch (err) {
      retry.current.settle(err);
      setError(errorText(err, 'Could not send the request.'));
    } finally {
      submitting.current = false;
      setSending(false);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={CalendarPlusIcon}
      eyebrow="HR"
      title="Request leave"
      description="Weekends and public holidays are not counted as leave days."
    >
      <Sheet
        open
        size="lg"
        title="Request leave"
        subtitle="Weekends and public holidays are not counted as leave days."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <CalendarPlusIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        dirty={dirty}
        busy={sending}
        onClose={() => void navigate(backTo(initial.employeeId))}
        footer={
          <>
            <SheetCancel />
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              icon={<SendIcon className="size-3.5" />}
              disabled={!typeAvailable || sent}
              loading={sending}
            >
              Send request
            </Btn>
          </>
        }
      >
        <form
          id={formId}
          ref={formRef}
          onSubmit={(e) => void submit(e)}
          className="flex flex-col gap-4"
        >
          {error && error !== shownRefusal && <ErpFormError>{error}</ErpFormError>}
          <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
            {hr && (
              <Field label="Employee" hint="Leave empty to request for yourself.">
                <RefPicker
                  entity="Employee"
                  name="employee_id"
                  value={employeeId}
                  onChange={(value) => {
                    if (!sending) {
                      setEmployeeId(value);
                      setError(null);
                    }
                  }}
                />
              </Field>
            )}
            <div
              onPointerDownCapture={() => {
                leaveTypeInteracted.current = true;
              }}
              onChangeCapture={() => {
                leaveTypeInteracted.current = true;
              }}
            >
              <Field
                label="Leave type"
                required
                {...(ownLeave.error ? { error: 'Your leave types could not be loaded.' } : {})}
              >
                {hr ? (
                  <RefPicker
                    entity="LeaveType"
                    name="leave_type_id"
                    filter={{ is_active: true }}
                    autoSelect="sole"
                    value={leaveTypeId}
                    onChange={(id) => {
                      if (sending) return;
                      setError(null);
                      if (!leaveTypeInteracted.current && leaveTypeId === '' && id !== '') {
                        setAutoLeaveTypeId(id);
                      }
                      setLeaveTypeId(id);
                    }}
                    required
                  />
                ) : (
                  <select
                    name="leave_type_id"
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={leaveTypeId}
                    disabled={sending}
                    onChange={(e) => {
                      setLeaveTypeId(e.target.value);
                      setError(null);
                    }}
                    required
                  >
                    <option value="">Choose a leave type</option>
                    {(ownLeave.data?.leaveTypes ?? []).map((type) => (
                      <option key={type.id} value={type.id}>
                        {typeLabel(type)}
                      </option>
                    ))}
                  </select>
                )}
              </Field>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Btn
              variant="quiet"
              size="sm"
              disabled={sending}
              onClick={() => {
                const today = localIsoDay();
                pickDates(today, today);
              }}
            >
              Today
            </Btn>
            <Btn
              variant="quiet"
              size="sm"
              disabled={sending}
              onClick={() => {
                const tomorrow = addDays(localIsoDay(), 1);
                pickDates(tomorrow, tomorrow);
              }}
            >
              Tomorrow
            </Btn>
            <Btn
              variant="quiet"
              size="sm"
              disabled={sending || !isIsoDay(startDate)}
              onClick={() => pickDates(startDate, addDays(startDate, 6))}
            >
              One week
            </Btn>
            <Btn
              variant="quiet"
              size="sm"
              disabled={sending || (!startDate && !endDate)}
              onClick={() => pickDates('', '')}
            >
              Clear dates
            </Btn>
          </div>
          <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
            <Field label="First day" required>
              <TextInput
                type="date"
                value={startDate}
                disabled={sending}
                onChange={(e) => {
                  setError(null);
                  setDateError(null);
                  setStartDate(e.target.value);
                  if (!endDate || endDate < e.target.value) setEndDate(e.target.value);
                }}
                required
              />
            </Field>
            <Field label="Last day" required {...(dateError ? { error: dateError } : {})}>
              <TextInput
                type="date"
                value={endDate}
                disabled={sending}
                min={startDate || undefined}
                onChange={(e) => {
                  setError(null);
                  setEndDate(e.target.value);
                  setDateError(null);
                }}
                required
              />
            </Field>
          </div>
          {validDates && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {countOf(calendarDays, 'calendar day')}
            </p>
          )}
          <Field label="Reason">
            <TextArea
              disabled={sending}
              rows={3}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
          <div
            role="status"
            aria-live="polite"
            className={shownPreview || shownRefusal ? undefined : 'sr-only'}
          >
            {shownRefusal && <p className={cn(chromeText.xs, 'text-warn')}>{shownRefusal}</p>}
            {shownPreview && (
              <div className="rounded-[var(--radius)] border border-edge bg-surface-75 px-3 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className={cn(chromeText.xs, 'font-semibold text-ink tabular-nums')}>
                    {`Working days: ${formatQuantity(shownPreview.working_days ?? shownPreview.days ?? 0)}`}
                  </span>
                  {shownPreview.balance_before !== undefined && (
                    <Chip
                      tone="default"
                      icon={null}
                    >{`Balance before: ${formatQuantity(shownPreview.balance_before)} d`}</Chip>
                  )}
                  {shownPreview.paid_days !== undefined && (
                    <Chip
                      tone="default"
                      icon={null}
                    >{`Paid: ${formatQuantity(shownPreview.paid_days)} d`}</Chip>
                  )}
                  {shownPreview.balance_after !== undefined && (
                    <Chip tone={shownPreview.balance_after < 0 ? 'warn' : 'good'} icon={null}>
                      {`Balance after: ${formatQuantity(shownPreview.balance_after)} d`}
                    </Chip>
                  )}
                  {(shownPreview.unpaid_days ?? 0) > 0 && (
                    <Chip tone="warn" icon={null}>
                      {`Unpaid: ${formatQuantity(shownPreview.unpaid_days ?? 0)} d`}
                    </Chip>
                  )}
                </div>
                {shownPreview.warnings && shownPreview.warnings.length > 0 && (
                  <p className={cn(chromeText.xs, 'mt-1 text-warn')}>
                    {shownPreview.warnings.join(' · ')}
                  </p>
                )}
              </div>
            )}
          </div>
        </form>
      </Sheet>
    </ErpPage>
  );
}
