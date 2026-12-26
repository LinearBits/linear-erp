import type { CSSProperties } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { dayMediumLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import type { WithholdingRow } from '../lib/withholding';

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

const S = {
  paper: {
    background: '#fff',
    color: '#1a1a1a',
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, Arial, sans-serif',
    fontSize: 13,
    lineHeight: 1.5,
    padding: 24,
    borderRadius: 2,
  },
  title: { fontSize: 20, fontWeight: 700, margin: 0 },
  muted: { color: '#666', margin: 0, whiteSpace: 'pre-line' },
  parties: { display: 'flex', flexWrap: 'wrap', gap: 24, margin: '20px 0' },
  party: { flex: '1 1 200px' },
  table: { width: '100%', borderCollapse: 'collapse' },
  label: { textAlign: 'start', padding: '7px 0', borderBottom: '1px solid #e3e3e3', color: '#666' },
  value: { textAlign: 'end', padding: '7px 0', borderBottom: '1px solid #e3e3e3' },
  total: { textAlign: 'end', padding: '9px 0', fontWeight: 700, fontSize: 15 },
  sign: { marginTop: 56, width: 220, borderTop: '1px solid #1a1a1a', paddingTop: 6 },
} satisfies Record<string, CSSProperties>;

/**
 * The certificate a supplier gets for the tax deducted from its payment.
 * Styles are inline: it is printed through a frame without the app's CSS.
 */
export function WithholdingCertificate({
  row,
  company,
  companyName,
  currency,
}: {
  readonly row: WithholdingRow;
  readonly company: ErpRecord | null | undefined;
  readonly companyName: string;
  readonly currency: string | undefined;
}) {
  const address = [text(company?.['address']), text(company?.['city']), text(company?.['country'])]
    .filter(Boolean)
    .join(', ');
  const lines: readonly (readonly [string, string])[] = [
    ['Payment', `${row.payment_number}, ${dayMediumLabel(row.date)}`],
    ...(row.document_number ? [['Bill', row.document_number] as const] : []),
    ['Tax', row.type_name || row.type_code],
    ['Amount before VAT', formatMoney(row.base, currency)],
    ['Rate', `${row.rate}%`],
  ];
  return (
    <div data-paper style={S.paper}>
      <h2 style={S.title}>Withholding tax certificate</h2>
      <p style={S.muted}>
        {`No. ${row.certificate_number}, ${dayMediumLabel(row.certificate_date || row.date)}`}
      </p>
      <div style={S.parties}>
        <div style={S.party}>
          <p style={S.muted}>Deducted by</p>
          <strong>{text(company?.['legal_name']) || text(company?.['name']) || companyName}</strong>
          <p style={S.muted}>
            {[address, text(company?.['tax_id']) && `Tax number ${text(company?.['tax_id'])}`]
              .filter(Boolean)
              .join('\n')}
          </p>
        </div>
        <div style={S.party}>
          <p style={S.muted}>Deducted from</p>
          <strong>{row.party_name}</strong>
          <p style={S.muted}>{row.party_tax_id ? `Tax number ${row.party_tax_id}` : ''}</p>
        </div>
      </div>
      <table style={S.table}>
        <tbody>
          {lines.map(([label, value]) => (
            <tr key={label}>
              <th scope="row" style={{ ...S.label, fontWeight: 400 }}>
                {label}
              </th>
              <td style={S.value}>{value}</td>
            </tr>
          ))}
          <tr>
            <th scope="row" style={{ ...S.total, textAlign: 'start' }}>
              Tax deducted
            </th>
            <td style={S.total}>{formatMoney(row.withheld, currency)}</td>
          </tr>
        </tbody>
      </table>
      <p style={S.sign}>Signature and stamp</p>
    </div>
  );
}
