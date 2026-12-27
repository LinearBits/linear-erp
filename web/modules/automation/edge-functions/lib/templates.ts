import type { TemplateDefinition } from '@linearbits/shared/templates';
import { STARTER_DEFINITIONS } from './starters';
import type { StarterCategory, StarterDefinition, StarterSetting } from './starterTypes';

export const DEFAULT_BODY = `function handle(input) {\n  return {\n    ok: true,\n    received: input,\n    timestamp: new Date().toISOString(),\n  };\n}`;

export const DEFAULT_PAYLOAD = '{\n  "hello": "world"\n}';

export interface StarterTemplate extends TemplateDefinition<readonly string[]> {
  readonly label: string;
  readonly name: string;
  readonly description: string;
  readonly category: StarterCategory;
  readonly steps: readonly string[];
  readonly settings: readonly StarterSetting[];
  readonly handler: string;
  /** The finished code, with the settings as they come. */
  readonly body: string;
  /** The sample input and its result, as JSON text. */
  readonly sample: string;
  readonly result: string;
}

const NUMERIC: ReadonlySet<StarterSetting['type']> = new Set(['number', 'money', 'percent']);

/** A typed number; `1,200` is read as 1200. */
const numberIn = (answer: string): number => Number(answer.replace(/,(?=\d{3}(?!\d))/g, ''));

/** What is wrong with an answer, or null. The code is written only from answers that pass. */
export function settingProblem(setting: StarterSetting, value: string): string | null {
  const answer = value.trim();
  if (!answer) return `Fill in “${setting.label}”.`;
  if (setting.pattern && !setting.pattern.test.test(answer)) return setting.pattern.message;
  if (NUMERIC.has(setting.type)) {
    const number = numberIn(answer);
    if (!Number.isFinite(number)) return 'Enter a number, such as 10 or 2.5.';
    if (number < 0) return 'Enter 0 or more.';
    if (setting.type === 'percent' && number > 100) return 'Enter 100 or less.';
  }
  if (setting.type === 'time' && !/^([01]\d|2[0-3]):[0-5]\d$/.test(answer)) {
    return 'Enter a 24-hour time, such as 09:00.';
  }
  if (setting.type === 'choice' && !setting.options?.some((option) => option.value === answer)) {
    return 'Choose one of the answers.';
  }
  return null;
}

function literal(setting: StarterSetting, value: string): string {
  const answer = settingProblem(setting, value) ? setting.defaultValue : value.trim();
  if (NUMERIC.has(setting.type)) return String(numberIn(answer));
  if (setting.type === 'toggle') return String(answer === 'true');
  return JSON.stringify(answer);
}

/**
 * The code of a starter with these answers. Every answer goes in as a plain
 * number, true or false, or quoted text, so none can become code.
 */
export function starterBody(
  starter: Pick<StarterDefinition, 'settings' | 'handler'>,
  values: Readonly<Record<string, string | undefined>> = {},
): string {
  if (starter.settings.length === 0) return starter.handler;
  const lines = starter.settings.map(
    (setting) =>
      `  // ${setting.label}\n  ${setting.property}: ${literal(setting, values[setting.key] ?? setting.defaultValue)},`,
  );
  return `const settings = {\n${lines.join('\n')}\n};\n\n${starter.handler}`;
}

export const STARTER_TEMPLATES: readonly StarterTemplate[] = STARTER_DEFINITIONS.map((starter) => ({
  ...starter,
  id: starter.name,
  title: starter.label,
  // The fill-in form asks for the variables its text names.
  payload: starter.settings.map((setting) => `{{${setting.key}}}`),
  variables: starter.settings,
  body: starterBody(starter),
  sample: JSON.stringify(starter.sample, null, 2),
  result: JSON.stringify(starter.result, null, 2),
}));

/** The same starter with the person's own values in its code. */
export function withSettings(
  starter: StarterTemplate,
  values: Readonly<Record<string, string | undefined>>,
): StarterTemplate {
  return { ...starter, body: starterBody(starter, values) };
}

/** Whether a test payload came with the studio, so a starter may replace it with its own sample. */
export function isReadyPayload(payload: string): boolean {
  const text = payload.trim();
  return (
    !text || text === DEFAULT_PAYLOAD || STARTER_TEMPLATES.some((item) => item.sample === text)
  );
}
