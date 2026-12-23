import { useState } from 'react';
import { cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { RefPicker } from '@erp/components/RefPicker';
import { SaveSheet } from '@erp/components/SaveSheet';
import { num, text } from '../../lib/raw';
import { EMPLOYMENT_TYPE } from '../../lib/statuses';

const PAY_BASIS = [
  { value: 'monthly', label: 'Monthly salary' },
  { value: 'annual', label: 'Annual salary' },
  { value: 'hourly', label: 'Hourly (approved timesheet hours)' },
];

interface ChangeSheetProps {
  readonly record: ErpRecord;
  readonly name: string;
  readonly onClose: () => void;
  readonly onDone: () => void;
}

const savedText = (from: string) =>
  from > localIsoDay() ? 'Planned. It takes effect on its day.' : 'Changed.';

const amountText = (value: unknown) => (num(value) > 0 ? String(num(value)) : '');

/** What someone is paid from a day on; payroll pays each day at the pay of that day. */
export function ChangePaySheet({ record, name, onClose, onDone }: ChangeSheetProps) {
  const [initial] = useState(() => ({
    from: localIsoDay(),
    basis: text(record['salary_type']) || 'monthly',
    salary: amountText(record['salary']),
    rate: amountText(record['hourly_rate']),
  }));
  const [from, setFrom] = useState(initial.from);
  const [basis, setBasis] = useState(initial.basis);
  const [salary, setSalary] = useState(initial.salary);
  const [rate, setRate] = useState(initial.rate);
  const [reason, setReason] = useState('');
  const [checked, setChecked] = useState(false);
  const [saving, setSaving] = useState(false);
  const hourly = basis === 'hourly';
  const amount = hourly ? rate : salary;
  const amountOk = Number(amount) > 0;
  return (
    <SaveSheet
      title={`Change pay: ${name}`}
      subtitle="Each day is paid at the pay of that day. Periods already paid are not calculated again: add a one-off pay item for the difference."
      saveLabel={from > localIsoDay() ? 'Plan the change' : 'Change pay'}
      saved={savedText(from)}
      changed={
        from !== initial.from ||
        basis !== initial.basis ||
        salary !== initial.salary ||
        rate !== initial.rate ||
        reason !== ''
      }
      saving={saving}
      setSaving={setSaving}
      check={() => {
        setChecked(true);
        return Boolean(from) && amountOk && reason.trim() !== '';
      }}
      save={() =>
        callErpFunction('changeEmployeePay', {
          employee_id: text(record['id']),
          effective_from: from,
          salary_type: basis,
          ...(hourly ? { hourly_rate: Number(rate) } : { salary: Number(salary) }),
          reason: reason.trim(),
        })
      }
      onClose={onClose}
      onDone={onDone}
    >
      <Field
        label="From"
        required
        hint="The first day at the new pay."
        error={checked && !from ? 'Enter the first day.' : undefined}
      >
        <TextInput
          type="date"
          value={from}
          required
          disabled={saving}
          onChange={(e) => setFrom(e.target.value)}
        />
      </Field>
      <Field label="Pay basis" required>
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={basis}
          disabled={saving}
          onChange={(e) => setBasis(e.target.value)}
        >
          {PAY_BASIS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </Field>
      <Field
        label={hourly ? 'Hourly rate' : basis === 'annual' ? 'Salary a year' : 'Salary a month'}
        required
        error={checked && !amountOk ? 'Enter an amount above 0.' : undefined}
      >
        <TextInput
          type="number"
          inputMode="decimal"
          min={0}
          step="any"
          value={amount}
          required
          disabled={saving}
          onChange={(e) => (hourly ? setRate : setSalary)(e.target.value)}
        />
      </Field>
      <Field
        label="Reason"
        required
        hint="Kept in the pay history."
        error={checked && !reason.trim() ? 'Say why the pay changes.' : undefined}
      >
        <TextInput
          value={reason}
          maxLength={500}
          required
          disabled={saving}
          placeholder="Yearly review"
          onChange={(e) => setReason(e.target.value)}
        />
      </Field>
    </SaveSheet>
  );
}

const JOB_FIELDS = ['job_title', 'department_id', 'manager_id', 'employment_type'] as const;
type JobField = (typeof JOB_FIELDS)[number];

/** Someone's title, department, manager and employment type from a day on. */
export function ChangeJobSheet({ record, name, onClose, onDone }: ChangeSheetProps) {
  const [initial] = useState(() => ({
    from: localIsoDay(),
    job: Object.fromEntries(JOB_FIELDS.map((f) => [f, text(record[f])])) as Record<
      JobField,
      string
    >,
  }));
  const [from, setFrom] = useState(initial.from);
  const [job, setJob] = useState(initial.job);
  const [reason, setReason] = useState('');
  const [checked, setChecked] = useState(false);
  const [saving, setSaving] = useState(false);
  const set = (field: JobField) => (value: string) => setJob((now) => ({ ...now, [field]: value }));
  const changed = JOB_FIELDS.filter((f) => job[f].trim() !== initial.job[f].trim());
  return (
    <SaveSheet
      title={`Change job: ${name}`}
      subtitle="Until the day comes, reports, approvals and the org chart keep the current job."
      saveLabel={from > localIsoDay() ? 'Plan the change' : 'Change job'}
      saved={savedText(from)}
      changed={from !== initial.from || changed.length > 0 || reason !== ''}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        setChecked(true);
        return Boolean(from) && changed.length > 0;
      }}
      save={() =>
        callErpFunction('changeEmployeeJob', {
          employee_id: text(record['id']),
          effective_from: from,
          ...Object.fromEntries(changed.map((f) => [f, job[f].trim()])),
          reason: reason.trim(),
        })
      }
      onClose={onClose}
      onDone={onDone}
    >
      <Field
        label="From"
        required
        hint="The first day in the new job."
        error={checked && !from ? 'Enter the first day.' : undefined}
      >
        <TextInput
          type="date"
          value={from}
          required
          disabled={saving}
          onChange={(e) => setFrom(e.target.value)}
        />
      </Field>
      <Field
        label="Job title"
        error={checked && changed.length === 0 ? 'Change at least one of these.' : undefined}
      >
        <TextInput
          value={job.job_title}
          maxLength={200}
          disabled={saving}
          onChange={(e) => set('job_title')(e.target.value)}
        />
      </Field>
      <Field label="Department">
        <RefPicker
          entity="Department"
          name="department_id"
          label="Department"
          value={job.department_id}
          onChange={set('department_id')}
          allowCreate={false}
        />
      </Field>
      <Field label="Manager">
        <RefPicker
          entity="Employee"
          name="manager_id"
          label="Manager"
          value={job.manager_id}
          onChange={set('manager_id')}
          allowCreate={false}
        />
      </Field>
      <Field label="Employment type">
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={job.employment_type}
          disabled={saving}
          onChange={(e) => set('employment_type')(e.target.value)}
        >
          {!initial.job.employment_type && <option value="">Not set</option>}
          {EMPLOYMENT_TYPE.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Reason">
        <TextInput
          value={reason}
          maxLength={500}
          disabled={saving}
          onChange={(e) => setReason(e.target.value)}
        />
      </Field>
    </SaveSheet>
  );
}
