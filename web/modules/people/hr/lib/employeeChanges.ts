import { humanize } from '@erp/kit/entity';
import { list, num, obj, text } from './raw';
import { EMPLOYMENT_TYPE, optionOf } from './statuses';

/** Pay and job changes of an employee with their dates (`getEmployeeChanges`). */

export type ChangeKind = 'pay' | 'job';

export interface EmployeeChange {
  readonly id: string;
  readonly kind: ChangeKind;
  /** Typed into the record: it corrects a value and has no date of its own. */
  readonly correction: boolean;
  readonly from: string;
  readonly status: 'scheduled' | 'applied' | 'cancelled';
  readonly changes: Readonly<Record<string, unknown>>;
  readonly previous: Readonly<Record<string, unknown>>;
  readonly reason: string;
  readonly problem: string;
  readonly by: string;
}

export interface EmployeeChanges {
  readonly changes: readonly EmployeeChange[];
  readonly payHidden: boolean;
  /** The caller's own record: somebody else changes their pay. */
  readonly ownPay: boolean;
  readonly names: Readonly<Record<string, string>>;
}

export function employeeChanges(raw: unknown): EmployeeChanges {
  const body = obj(raw) ?? {};
  const names: Record<string, string> = {};
  for (const [id, name] of Object.entries(obj(body['names']) ?? {})) names[id] = text(name);
  return {
    payHidden: body['pay_hidden'] === true,
    ownPay: body['own_pay'] === true,
    names,
    changes: list(body['changes']).map((c) => ({
      id: text(c['id']),
      kind: c['kind'] === 'job' ? 'job' : 'pay',
      correction: c['source'] === 'edit',
      from: text(c['effective_from']),
      status: c['status'] === 'scheduled' || c['status'] === 'cancelled' ? c['status'] : 'applied',
      changes: obj(c['changes']) ?? {},
      previous: obj(c['previous']) ?? {},
      reason: text(c['reason']),
      problem: text(c['problem']),
      by: text(c['created_by_name']),
    })),
  };
}

const FIELD_LABELS: Readonly<Record<string, string>> = {
  salary: 'Salary',
  salary_type: 'Pay basis',
  hourly_rate: 'Hourly rate',
  job_title: 'Job title',
  department_id: 'Department',
  manager_id: 'Manager',
  employment_type: 'Employment type',
};
const FIELD_ORDER = Object.keys(FIELD_LABELS);

export interface ChangedField {
  readonly field: string;
  readonly label: string;
  /** Undefined until the change took effect: what it replaces is not known yet. */
  readonly before: string | undefined;
  readonly after: string;
}

/** What a change changes, in words; a field sent along unchanged is left out. */
export function changedFields(
  change: EmployeeChange,
  names: Readonly<Record<string, string>>,
  money: (value: number) => string,
): readonly ChangedField[] {
  const say = (field: string, value: unknown): string => {
    if (value === null || value === undefined || value === '') return 'none';
    if (field === 'salary' || field === 'hourly_rate') return money(num(value));
    if (field === 'department_id' || field === 'manager_id')
      return names[text(value)] || 'someone or something no longer here';
    if (field === 'employment_type') return optionOf(EMPLOYMENT_TYPE, value).label;
    return field === 'salary_type' ? humanize(text(value)) : text(value);
  };
  const known = Object.keys(change.previous).length > 0;
  return FIELD_ORDER.filter((field) => field in change.changes)
    .map((field) => ({
      field,
      label: FIELD_LABELS[field] ?? humanize(field),
      before: known ? say(field, change.previous[field]) : undefined,
      after: say(field, change.changes[field]),
    }))
    .filter((field) => field.before !== field.after);
}
