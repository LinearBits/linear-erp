import type { TemplateVariable } from '@linearbits/shared/templates';

export const STARTER_CATEGORIES = [
  { id: 'pricing', label: 'Pricing' },
  { id: 'customers', label: 'Customers' },
  { id: 'money', label: 'Money' },
  { id: 'stock', label: 'Stock' },
  { id: 'data', label: 'Reshape data' },
  { id: 'checks', label: 'Checks' },
] as const;

export type StarterCategory = (typeof STARTER_CATEGORIES)[number]['id'];

/** A value people set before the code is written, kept in `settings` at its top. */
export interface StarterSetting extends TemplateVariable {
  readonly type: 'text' | 'number' | 'money' | 'percent' | 'time' | 'choice' | 'toggle';
  readonly defaultValue: string;
  /** Its name in the code: `settings.freeFrom`. */
  readonly property: string;
  readonly pattern?: { readonly test: RegExp; readonly message: string } | undefined;
}

export interface StarterDefinition {
  readonly label: string;
  readonly name: string;
  readonly category: StarterCategory;
  readonly description: string;
  /** What it does, in the order it does it. */
  readonly steps: readonly string[];
  readonly settings: readonly StarterSetting[];
  /** The code after the settings. */
  readonly handler: string;
  readonly sample: Readonly<Record<string, unknown>>;
  /** What `sample` gives with the settings as they come. */
  readonly result: Readonly<Record<string, unknown>>;
}
