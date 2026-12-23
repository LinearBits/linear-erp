import { PAYSLIP_SECTION_TITLES, payslipSections, type PayslipRow } from './payslip';

/**
 * The printable payslip: a standalone document (printed from a hidden frame,
 * so the app around the page never prints with it). Every value is escaped.
 */

interface PayslipStatement {
  readonly company: string;
  readonly employee: string;
  readonly period: string;
  readonly payDate: string;
  readonly status: string;
  readonly runNumber: string;
  readonly rows: readonly PayslipRow[];
  readonly money: (amount: number) => string;
  readonly issued: string;
}

export function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function rowsHtml(statement: PayslipStatement): string {
  return payslipSections(statement.rows)
    .map(
      ({ section, rows }) =>
        `<tr class="section"><th colspan="2">${PAYSLIP_SECTION_TITLES[section]}</th></tr>${rows
          .map(
            (row) =>
              `<tr${row.total ? ' class="total"' : ''}><td>${escapeHtml(row.label)}</td><td class="amount">${escapeHtml(statement.money(row.amount))}</td></tr>`,
          )
          .join('')}`,
    )
    .join('');
}

interface StatementPage {
  /** What the document is: "Payslip". */
  readonly kind: string;
  readonly company: string;
  readonly employee: string;
  readonly period: string;
  readonly meta: readonly (readonly [string, string])[];
  /** Table rows, already escaped. */
  readonly rowsHtml: string;
  /** Below the table, already escaped. */
  readonly afterHtml?: string;
  readonly issued: string;
}

/** The page every printed pay statement shares. */
export function statementPageHtml(page: StatementPage): string {
  const e = escapeHtml;
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"/>
<title>${e(`${page.kind} ${page.employee} ${page.period}`)}</title>
<style>
body{font-family:system-ui,-apple-system,sans-serif;color:#111827;margin:0;padding:32px;font-size:13px}
header{display:flex;justify-content:space-between;gap:24px;margin-bottom:24px}
h1{font-size:22px;margin:0 0 2px}
.sub{color:#6b7280}
dl{display:grid;grid-template-columns:auto auto;gap:2px 12px;margin:0;text-align:end}
dt{color:#9ca3af;text-transform:uppercase;font-size:10px;letter-spacing:.5px;align-self:center}
dd{margin:0}
table{width:100%;border-collapse:collapse}
td{padding:6px 10px;border-bottom:1px solid #e5e7eb}
.amount{text-align:end;font-variant-numeric:tabular-nums;white-space:nowrap}
tr.section th{text-align:start;background:#f3f4f6;padding:6px 10px;font-size:10px;text-transform:uppercase;letter-spacing:.5px;color:#6b7280}
tr.total td{font-weight:700;border-bottom:2px solid #111827}
footer{margin-top:32px;padding-top:10px;border-top:1px solid #e5e7eb;color:#9ca3af;font-size:11px}
</style></head><body>
<header><div><h1>${e(page.company)}</h1><div class="sub">${e(page.kind)}</div><div class="sub">${e(page.period)}</div></div>
<dl>${page.meta.map(([k, v]) => `<dt>${e(k)}</dt><dd>${e(v)}</dd>`).join('')}</dl></header>
<table><tbody>${page.rowsHtml}</tbody></table>${page.afterHtml ?? ''}
<footer>${e(page.issued)}</footer>
</body></html>`;
}

export function buildPayslipHtml(statement: PayslipStatement): string {
  const meta: [string, string][] = [
    ['Employee', statement.employee],
    ['Pay period', statement.period],
    ['Pay date', statement.payDate],
    ['Status', statement.status],
  ];
  if (statement.runNumber) meta.push(['Payroll run', statement.runNumber]);
  return statementPageHtml({ ...statement, kind: 'Payslip', meta, rowsHtml: rowsHtml(statement) });
}
