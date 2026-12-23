/** Which scheme a salary component belongs to by law (`salary_components.statutory_code`). */
export const STATUTORY_CODES = [
  { value: 'social_insurance', label: 'Social insurance' },
  { value: 'pension', label: 'Pension' },
  { value: 'health_insurance', label: 'Health insurance' },
  { value: 'unemployment_insurance', label: 'Unemployment insurance' },
  { value: 'other', label: 'Other scheme' },
] as const;

export function statutoryLabel(code: string): string {
  return STATUTORY_CODES.find((c) => c.value === code)?.label ?? code;
}
