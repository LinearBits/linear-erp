import type { StatementRow } from '../lib/payslips';

const ESCAPES: Readonly<Record<string, string>> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

function escape(value: string): string {
  return value.replace(/[&<>"']/g, (c) => ESCAPES[c] ?? c);
}

/** A payslip as a standalone, printable HTML document (every value escaped). */
export function payslipDocument(input: {
  readonly company: string;
  readonly employee: string;
  readonly period: string;
  readonly status: string;
  readonly rows: readonly StatementRow[];
  readonly money: (value: number) => string;
}): string {
  const section = (key: StatementRow['section'], title: string) => {
    const rows = input.rows.filter((r) => r.section === key);
    if (!rows.length) return '';
    return `<h2>${escape(title)}</h2><table>${rows
      .map(
        (r) =>
          `<tr class="${r.total ? 'total' : ''}"><td>${escape(r.label)}</td><td class="n">${escape(input.money(r.amount))}</td></tr>`,
      )
      .join('')}</table>`;
  };
  return `<!doctype html><html><head><meta charset="utf-8"><title>${escape(
    `Payslip ${input.employee} ${input.period}`,
  )}</title><style>
body{font:13px/1.45 system-ui,sans-serif;color:#111;margin:32px;max-width:640px}
h1{font-size:18px;margin:0 0 2px}p{margin:0;color:#555}h2{font-size:12px;text-transform:uppercase;letter-spacing:.04em;color:#555;margin:20px 0 6px}
table{width:100%;border-collapse:collapse}td{padding:5px 0;border-bottom:1px solid #e5e5e5}.n{text-align:end;font-variant-numeric:tabular-nums}
tr.total td{font-weight:600;border-bottom:2px solid #111}
</style></head><body><h1>${escape(input.company)}</h1><p>${escape(
    `Payslip · ${input.employee} · ${input.period} · ${input.status}`,
  )}</p>${section('earnings', 'Earnings')}${section('deductions', 'Deductions')}${section(
    'employer',
    'Paid by the employer',
  )}</body></html>`;
}
