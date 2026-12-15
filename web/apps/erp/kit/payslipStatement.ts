export type PayslipSection = 'earnings' | 'deductions' | 'employer';

export interface StatementLine {
  readonly id?: string;
  readonly type: string;
  readonly name?: string;
  readonly amount: number;
}

export interface StatementRow {
  readonly key: string;
  readonly section: PayslipSection;
  readonly label: string;
  readonly amount: number;
  readonly total: boolean;
}

const DEDUCTIONS = new Set(['deduction', 'benefit_pre_tax', 'benefit_post_tax', 'tax']);
const EMPLOYER = new Set(['employer_benefit', 'employer_contribution']);
const NAMES = new Map([
  ['base', 'Base pay'],
  ['tax', 'Income tax'],
  ['benefit_pre_tax', 'Benefits (pre-tax)'],
  ['benefit_post_tax', 'Benefits'],
  ['employer_benefit', 'Employer benefit contribution'],
]);

export function buildPayslipStatement(
  totals: { readonly gross: number; readonly net: number },
  lines: readonly StatementLine[],
  fallbackDeductions: readonly StatementLine[] = [],
): StatementRow[] {
  const groups: Record<PayslipSection, StatementRow[]> = {
    earnings: [],
    deductions: [],
    employer: [],
  };
  const prefix = { earnings: 'e', deductions: 'd', employer: 'r' };
  function add(line: StatementLine, index: number) {
    const section = DEDUCTIONS.has(line.type)
      ? 'deductions'
      : EMPLOYER.has(line.type)
        ? 'employer'
        : 'earnings';
    const key = line.id ?? prefix[section] + index;
    groups[section].push({
      key,
      section,
      label: NAMES.get(line.type) ?? (line.name || 'Line'),
      amount:
        section === 'deductions' || line.type === 'unpaid_leave'
          ? -Math.abs(line.amount)
          : line.amount,
      total: false,
    });
  }
  lines.forEach(add);
  if (!groups.deductions.length) fallbackDeductions.forEach(add);
  return [
    ...groups.earnings,
    { key: 'gross', section: 'earnings', label: 'Gross pay', amount: totals.gross, total: true },
    ...groups.deductions,
    { key: 'net', section: 'deductions', label: 'Net pay', amount: totals.net, total: true },
    ...groups.employer,
  ];
}
