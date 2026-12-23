import type { SelectOption } from './selectOptions';

export type SettingValue = boolean | number | string;

interface FieldBase {
  readonly key: string;
  readonly label: string;
  readonly hint?: string | undefined;
}

export type SettingField = FieldBase &
  (
    | { readonly type: 'boolean'; readonly defaultValue: boolean }
    | {
        readonly type: 'integer' | 'number';
        readonly defaultValue: number;
        readonly min: number;
        readonly max: number;
        /** Shown after the label: "days", "hours", "%", "×". */
        readonly unit?: string | undefined;
        /** What 0 means, shown in summaries in place of the number. */
        readonly zeroLabel?: string | undefined;
      }
    | {
        readonly type: 'select';
        readonly defaultValue: string | number;
        readonly options: readonly SelectOption[];
      }
    | {
        readonly type: 'text';
        readonly defaultValue: string;
        readonly maxLength: number;
        readonly pattern?: RegExp | undefined;
        readonly patternHint?: string | undefined;
        readonly required?: boolean | undefined;
      }
    | { readonly type: 'longtext'; readonly defaultValue: string; readonly maxLength: number }
    /** `HH:MM`, or empty for off. */
    | { readonly type: 'time'; readonly defaultValue: string }
    /** A Warehouse id, or empty for the company default. */
    | { readonly type: 'warehouse'; readonly defaultValue: string }
    /** An income account's id, or empty while none is chosen. */
    | { readonly type: 'income-account'; readonly defaultValue: string }
  );

export interface SettingsSection {
  readonly title: string;
  readonly fields: readonly SettingField[];
}

export interface ModuleSettingsSchema {
  /** The `system_settings` category (`saveModuleSettings` accepts it). */
  readonly category: string;
  readonly title: string;
  readonly description: string;
  /** ERP backend module codes; the schema shows when any one is enabled. */
  readonly backendModules: readonly string[];
  readonly sections: readonly SettingsSection[];
}
