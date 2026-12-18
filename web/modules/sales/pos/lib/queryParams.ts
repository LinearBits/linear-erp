/** A report window in days (up to 5-year multi-year historical archives). */
export type Span = '7' | '30' | '90' | '365' | '1825';

export const SPANS: readonly { readonly value: Span; readonly label: string }[] = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
  { value: '1825', label: '5 years' },
];

/** The windows `?span=` accepts; any other value reads as `DEFAULT_SPAN`. */
export const SPAN_VALUES: readonly Span[] = SPANS.map((span) => span.value);

export const DEFAULT_SPAN: Span = '30';
