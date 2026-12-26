export type RuleValue = boolean | number | string;

export interface StoreRule {
  readonly key: string;
  readonly label: string;
  readonly type: 'boolean' | 'number' | 'integer' | 'digits' | 'printer';
  readonly defaultValue: RuleValue;
  readonly hint?: string | undefined;
  readonly min?: number | undefined;
  readonly max?: number | undefined;
  /** For `digits`: the longest prefix the server accepts. */
  readonly maxLength?: number | undefined;
  /** A number the form shows blank: the rule is off, and a blank input keeps it off. */
  readonly unsetValue?: number | undefined;
}

export interface RuleSection {
  readonly title: string;
  readonly rules: readonly StoreRule[];
}

export interface RuleGroup {
  readonly category: 'inventory' | 'purchasing' | 'pos';
  readonly title: string;
  readonly description: string;
  /** ERP backend module codes; the group shows when any one is enabled. */
  readonly backendModules: readonly string[];
  readonly sections: readonly RuleSection[];
}
