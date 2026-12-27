import type { TemplateOption, TemplateVariable } from '@linearbits/shared/templates';
import { countOf, formatQuantity } from '@erp/kit/format';
import { finiteNumber, objects, record, text } from './value';

/**
 * The key values of a built-in workflow template: a limit, a number of days,
 * who decides. The server checks and fills them in; here they are asked for
 * and shown inside the template's own sentences.
 */

const SETTING_KINDS = ['amount', 'count', 'percent', 'days', 'hour', 'role'] as const;
type SettingKind = (typeof SETTING_KINDS)[number];

export interface TemplateSetting {
  readonly key: string;
  readonly label: string;
  readonly help: string;
  readonly kind: SettingKind;
  readonly defaultValue: string;
  readonly min: number;
  readonly max: number;
}

/** A template's texts with `[[key]]` where a setting's value goes. */
export interface SettingTexts {
  readonly description: string;
  readonly steps: Readonly<Record<string, string>>;
  /** The setting that picks who a step addresses, by step id. */
  readonly roles: Readonly<Record<string, string>>;
}

export type SettingValues = Readonly<Record<string, string | undefined>>;

const WHOLE: ReadonlySet<SettingKind> = new Set(['count', 'days', 'hour']);

const ROLE_OPTIONS: readonly TemplateOption[] = [
  { value: 'supervisor', label: 'Supervisor' },
  { value: 'manager', label: 'Manager' },
  { value: 'company_admin', label: 'Company admin' },
];

const isKind = (value: string): value is SettingKind =>
  (SETTING_KINDS as readonly string[]).includes(value);

export function parseTemplateSettings(value: unknown): TemplateSetting[] {
  return objects<Record<string, unknown>>(value).flatMap((row) => {
    const key = text(row['key']);
    const kind = text(row['kind']);
    if (!key || !isKind(kind)) return [];
    return [
      {
        key,
        kind,
        label: text(row['label']) || key,
        help: text(row['help']),
        defaultValue: text(row['default']),
        min: finiteNumber(row['min']) ?? 0,
        max: finiteNumber(row['max']) ?? Number.MAX_SAFE_INTEGER,
      },
    ];
  });
}

const textMap = (value: unknown) =>
  Object.fromEntries(Object.entries(record(value)).map(([key, item]) => [key, text(item)]));

export function parseSettingTexts(value: unknown): SettingTexts {
  const row = record(value);
  return {
    description: text(row['description']),
    steps: textMap(row['steps']),
    roles: textMap(row['roles']),
  };
}

const RANGE_KINDS: ReadonlySet<SettingKind> = new Set(['count', 'percent', 'days', 'hour']);

function helpOf(setting: TemplateSetting): string {
  if (!RANGE_KINDS.has(setting.kind) || setting.kind === 'hour') return setting.help;
  return `${setting.help} From ${formatQuantity(setting.min)} to ${formatQuantity(setting.max)}.`.trim();
}

const COMMON_VALUES: Partial<Readonly<Record<SettingKind, readonly number[]>>> = {
  days: [1, 2, 3, 7, 14, 30, 60, 90],
  percent: [5, 10, 15, 20, 25, 30],
  hour: [7, 9, 12, 18, 21, 23],
};
const AMOUNT_STEPS = [0.5, 1, 2, 5, 10] as const;

/** Ready answers around the default, each one a value the setting takes. */
function suggestions(setting: TemplateSetting): TemplateOption[] {
  const start = Number(setting.defaultValue);
  const values =
    COMMON_VALUES[setting.kind] ??
    AMOUNT_STEPS.map((step) => start * step).filter((value) => value > 0);
  return values
    .filter((value) => settingProblem(setting, String(value)) === null)
    .map((value) => ({ value: String(value), label: readable(setting, String(value)) }));
}

/** The settings as questions of the shared fill-in form. */
export function settingVariables(settings: readonly TemplateSetting[]): TemplateVariable[] {
  return settings.map((setting) => ({
    key: setting.key,
    label: setting.label,
    help: helpOf(setting),
    defaultValue: setting.defaultValue,
    ...(setting.kind === 'role'
      ? { type: 'choice' as const, options: ROLE_OPTIONS }
      : {
          type: 'number' as const,
          placeholder: setting.defaultValue,
          options: suggestions(setting),
        }),
  }));
}

/** Why the server would refuse a value, in words for under the field. */
export function settingProblem(setting: TemplateSetting, value: string): string | null {
  const answer = value.trim();
  if (setting.kind === 'role') {
    return ROLE_OPTIONS.some((option) => option.value === answer) ? null : 'Pick one of the roles';
  }
  const number = answer ? Number(answer) : Number.NaN;
  if (!Number.isFinite(number)) return 'Enter a number';
  if (number < setting.min || number > setting.max) {
    return setting.max > 1_000_000
      ? `Enter ${formatQuantity(setting.min)} or more`
      : `Enter a number from ${formatQuantity(setting.min)} to ${formatQuantity(setting.max)}`;
  }
  return WHOLE.has(setting.kind) && !Number.isInteger(number) ? 'Enter a whole number' : null;
}

const ROLE_NAMES: Readonly<Record<string, { readonly one: string; readonly many: string }>> = {
  supervisor: { one: 'a supervisor', many: 'the supervisors' },
  manager: { one: 'a manager', many: 'the managers' },
  company_admin: { one: 'a company admin', many: 'the company admins' },
};

/** A role inside a sentence: one of them, or everyone with it. */
export function roleInSentence(role: string, form: 'one' | 'many'): string {
  const known = ROLE_NAMES[role];
  if (known) return known[form];
  const name = role.replace(/[_-]+/g, ' ').trim();
  return form === 'one' ? `someone with the role ${name}` : `everyone with the role ${name}`;
}

function readable(setting: TemplateSetting, value: string): string {
  if (setting.kind === 'role') return roleInSentence(value.trim(), 'one');
  const number = Number(value);
  if (setting.kind === 'days') return countOf(number, 'day');
  if (setting.kind === 'hour') return `${String(number).padStart(2, '0')}:00`;
  return formatQuantity(number);
}

/** The text with each setting's value in place; one that cannot be used yet reads as its default. */
export function fillSettingText(
  source: string,
  settings: readonly TemplateSetting[],
  values: SettingValues,
): string {
  return source.replace(/\[\[([a-z_]+)\]\]/g, (token, key: string) => {
    const setting = settings.find((item) => item.key === key);
    if (!setting) return token;
    const value = values[key] ?? '';
    return readable(setting, settingProblem(setting, value) ? setting.defaultValue : value);
  });
}
