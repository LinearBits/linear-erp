export interface SelectOption {
  readonly value: string | number;
  readonly label: string;
}

/** `[value, label]` pairs as a select field's options. */
export function opts(pairs: readonly (readonly [string | number, string])[]): SelectOption[] {
  return pairs.map(([value, label]) => ({ value, label }));
}
