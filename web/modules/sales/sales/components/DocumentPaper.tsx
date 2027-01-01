import { forwardRef, type CSSProperties, type ReactNode } from 'react';
import type { OrderDeposits } from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { Barcode } from '@erp/components/Barcode';
import { QrSvg } from '@erp/components/QrSvg';
import {
  documentLines,
  documentNumber,
  documentTotals,
  num,
  pricesIncludeTax,
  statusOptionOf,
  text,
  type DocumentSpec,
} from '../lib/documents';
import { askedDeposit } from '../lib/deposits';
import { mediumDay, paymentTermsLabel } from '../lib/format';

/**
 * The document as the customer receives it, on an A4 sheet. Styles are
 * inline on purpose: the sheet is printed through a bare frame that loads
 * none of the app's CSS, and paper stays black on white in either theme.
 */

const INK = '#1a1a1a';
const MUTED = '#666';
const RULE = '#e3e3e3';

const S = {
  paper: {
    background: '#fff',
    color: INK,
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, Arial, sans-serif',
    fontSize: 12,
    lineHeight: 1.45,
    width: '100%',
    maxWidth: '210mm',
    minHeight: '297mm',
    margin: '0 auto',
    padding: '14mm 13mm',
    boxSizing: 'border-box',
    boxShadow: '0 1px 2px rgba(0,0,0,.08), 0 8px 24px rgba(0,0,0,.08)',
    borderRadius: 2,
    position: 'relative',
  },
  row: { display: 'flex', justifyContent: 'space-between', gap: 24, alignItems: 'flex-start' },
  company: { fontSize: 15, fontWeight: 700, margin: 0 },
  small: { color: MUTED, fontSize: 11, margin: 0, whiteSpace: 'pre-line' },
  docTitle: { fontSize: 22, fontWeight: 700, margin: 0, textAlign: 'end', letterSpacing: 0.2 },
  label: {
    color: MUTED,
    fontSize: 10,
    textTransform: 'uppercase',
    letterSpacing: 0.6,
    margin: '0 0 2px',
  },
  table: { width: '100%', borderCollapse: 'collapse', marginTop: 20 },
  th: {
    textAlign: 'start',
    fontSize: 10,
    color: MUTED,
    textTransform: 'uppercase',
    letterSpacing: 0.5,
    fontWeight: 600,
    padding: '6px 6px',
    borderBottom: `1.5px solid ${INK}`,
  },
  td: { padding: '7px 6px', borderBottom: `1px solid ${RULE}`, verticalAlign: 'top' },
  num: { textAlign: 'end', fontVariantNumeric: 'tabular-nums', whiteSpace: 'nowrap' },
  totals: {
    marginInlineStart: 'auto',
    marginTop: 14,
    width: '46%',
    minWidth: 220,
    borderCollapse: 'collapse',
  },
  stamp: {
    position: 'absolute',
    top: '38%',
    left: '50%',
    transform: 'translate(-50%, -50%) rotate(-18deg)',
    fontSize: 64,
    fontWeight: 800,
    letterSpacing: 6,
    color: 'rgba(200, 40, 40, .12)',
    border: '6px solid rgba(200, 40, 40, .12)',
    padding: '4px 24px',
    borderRadius: 8,
    pointerEvents: 'none',
    textTransform: 'uppercase',
  },
} satisfies Record<string, CSSProperties>;

/** The sheet's styles, for the other papers printed the same way. */
export { MUTED, RULE, S as PAPER };

export interface PaperCompany {
  readonly name: string;
  readonly legalName: string;
  readonly lines: readonly string[];
  readonly taxId: string;
  readonly logoUrl: string;
}

/** The company block from the Company record, or the workspace's name alone. */
export function paperCompany(
  record: ErpRecord | null | undefined,
  fallbackName: string,
): PaperCompany {
  const r = record ?? {};
  const cityLine = [text(r['postal_code']), text(r['city']), text(r['state'])]
    .filter(Boolean)
    .join(' ');
  return {
    name: text(r['name']) || fallbackName || 'Company',
    legalName: text(r['legal_name']),
    lines: [
      text(r['address']),
      [cityLine, text(r['country'])].filter(Boolean).join(', '),
      [text(r['phone']), text(r['email'])].filter(Boolean).join(' · '),
      text(r['website']),
    ].filter(Boolean),
    taxId: text(r['tax_id']) || text(r['registration_number']),
    logoUrl: /^https?:\/\//.test(text(r['logo_url'])) ? text(r['logo_url']) : '',
  };
}

export function Meta({
  label,
  children,
}: {
  readonly label: string;
  readonly children: ReactNode;
}) {
  if (!children) return null;
  return (
    <div style={{ textAlign: 'end' }}>
      <p style={S.label}>{label}</p>
      <p style={{ margin: 0, fontWeight: 600 }}>{children}</p>
    </div>
  );
}

function TotalRow({
  label,
  value,
  strong = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly strong?: boolean;
}) {
  const cell: CSSProperties = {
    padding: strong ? '8px 6px' : '4px 6px',
    borderTop: strong ? `1.5px solid ${INK}` : undefined,
    fontWeight: strong ? 700 : 400,
    fontSize: strong ? 14 : 12,
  };
  return (
    <tr>
      <td style={{ ...cell, color: strong ? INK : MUTED }}>{label}</td>
      <td style={{ ...cell, ...S.num }}>{value}</td>
    </tr>
  );
}

/** The sender on a printed document: logo, name, address and tax id. */
export function CompanyBlock({ company }: { readonly company: PaperCompany }) {
  return (
    <div style={{ minWidth: 0 }}>
      {company.logoUrl && (
        <img
          src={company.logoUrl}
          alt=""
          style={{ maxHeight: 44, maxWidth: 160, objectFit: 'contain', marginBottom: 8 }}
        />
      )}
      <p style={S.company}>{company.name}</p>
      {company.legalName && company.legalName !== company.name && (
        <p style={S.small}>{company.legalName}</p>
      )}
      {company.lines.map((line, index) => (
        <p key={index} style={S.small}>
          {line}
        </p>
      ))}
      {company.taxId && <p style={S.small}>{`Tax ID ${company.taxId}`}</p>}
    </div>
  );
}

export const DocumentPaper = forwardRef<
  HTMLDivElement,
  {
    readonly spec: DocumentSpec;
    readonly record: ErpRecord;
    readonly company: PaperCompany;
    /** The customer record, for the bill-to block of quotations and orders. */
    readonly customer: ErpRecord | null;
    readonly currency: string | undefined;
    /** What an order or a quotation holds, when the reader may see payments. */
    readonly deposits?: OrderDeposits | undefined;
    /** The text of the QR code beside the totals; none when the company prints none. */
    readonly qr?: string | undefined;
  }
>(function DocumentPaper({ spec, record, company, customer, currency, deposits, qr }, ref) {
  const code = text(record['currency']) || currency;
  const money = (value: number) => formatMoney(value, code);
  const lines = documentLines(record);
  const totals = documentTotals(spec, record);
  const asked =
    spec.kind === 'order' || spec.kind === 'quotation' ? askedDeposit(record, currency) : 0;
  const received = deposits ? deposits.held + deposits.paid : 0;
  const status = statusOptionOf(spec, record).value;
  const stamp =
    status === 'draft'
      ? 'Draft'
      : status === 'cancelled' || status === 'voided'
        ? status
        : status === 'paid' && spec.kind === 'invoice'
          ? 'Paid'
          : '';
  const billName = text(record['customer_name']) || (customer ? text(customer['full_name']) : '');
  const billLines = [
    text(record['customer_address']) ||
      (customer ? text(customer['billing_address']) || text(customer['address']) : ''),
    customer
      ? [
          text(customer['billing_city']) || text(customer['shipping_city']),
          text(customer['billing_country']),
        ]
          .filter(Boolean)
          .join(', ')
      : '',
    text(record['customer_email']) || (customer ? text(customer['email']) : ''),
    text(record['customer_phone']) || (customer ? text(customer['phone']) : ''),
    customer && text(customer['tax_id']) ? `Tax ID ${text(customer['tax_id'])}` : '',
  ].filter(Boolean);
  const showDiscount = lines.some((line) => line.discount > 0);
  const taxInPrice = pricesIncludeTax(lines, code);
  const notes = [text(record['terms']), text(record['terms_and_conditions'])].filter(Boolean);
  const paymentTerms = paymentTermsLabel(record['payment_terms']);
  const reference = text(record['reference']);

  return (
    <div ref={ref} data-paper="" style={S.paper}>
      {stamp && (
        <div aria-hidden="true" style={S.stamp}>
          {stamp}
        </div>
      )}
      <div style={S.row}>
        <CompanyBlock company={company} />
        <div style={{ display: 'flex', flexDirection: 'column', gap: 6, alignItems: 'flex-end' }}>
          <p style={S.docTitle}>{spec.title}</p>
          <Meta label="Number">{documentNumber(spec, record) || 'Not numbered yet'}</Meta>
          <Meta label="Date">{mediumDay(record[spec.dateField] ?? record['created_at'])}</Meta>
          {spec.dueField && <Meta label={spec.dueLabel}>{mediumDay(record[spec.dueField])}</Meta>}
          {reference && (
            <Meta label={spec.kind === 'credit-note' ? 'Credits invoice' : 'Reference'}>
              {reference}
            </Meta>
          )}
        </div>
      </div>

      <div style={{ ...S.row, marginTop: 26 }}>
        <div style={{ minWidth: 0 }}>
          <p style={S.label}>{spec.kind === 'credit-note' ? 'Credit to' : 'Bill to'}</p>
          <p style={{ margin: 0, fontWeight: 600, fontSize: 13 }}>{billName || 'Customer'}</p>
          {billLines.map((line, index) => (
            <p key={index} style={S.small}>
              {line}
            </p>
          ))}
        </div>
        {paymentTerms && (
          <div style={{ textAlign: 'end' }}>
            <p style={S.label}>Payment terms</p>
            <p style={{ margin: 0 }}>{paymentTerms}</p>
          </div>
        )}
      </div>

      <table style={S.table}>
        <thead>
          <tr>
            <th style={{ ...S.th, width: '44%' }}>Item</th>
            <th style={{ ...S.th, ...S.num }}>Qty</th>
            <th style={{ ...S.th, ...S.num }}>
              {taxInPrice ? 'Unit price incl. tax' : 'Unit price'}
            </th>
            {showDiscount && <th style={{ ...S.th, ...S.num }}>Discount</th>}
            <th style={{ ...S.th, ...S.num }}>{taxInPrice ? 'Before tax' : 'Amount'}</th>
          </tr>
        </thead>
        <tbody>
          {lines.length === 0 ? (
            <tr>
              <td
                colSpan={showDiscount ? 5 : 4}
                style={{ ...S.td, color: MUTED, textAlign: 'center' }}
              >
                No lines on this document.
              </td>
            </tr>
          ) : (
            lines.map((line) => (
              <tr key={line.key}>
                <td style={S.td}>
                  <span style={{ fontWeight: 600 }}>{line.name}</span>
                  {line.detail && (
                    <span style={{ display: 'block', color: MUTED, fontSize: 11 }}>
                      {line.detail}
                    </span>
                  )}
                </td>
                <td style={{ ...S.td, ...S.num }}>
                  {formatQuantity(line.quantity)}
                  {line.unit ? ` ${line.unit}` : ''}
                </td>
                <td style={{ ...S.td, ...S.num }}>{money(line.unitPrice)}</td>
                {showDiscount && (
                  <td style={{ ...S.td, ...S.num }}>
                    {line.discount > 0 ? `−${money(line.discount)}` : ''}
                  </td>
                )}
                <td style={{ ...S.td, ...S.num }}>{money(line.net)}</td>
              </tr>
            ))
          )}
        </tbody>
      </table>

      {qr && (
        <div style={{ float: 'inline-start', marginTop: 14 }}>
          <QrSvg value={qr} size={113} label="Seller, tax number, time, total and tax" />
        </div>
      )}
      <table style={S.totals}>
        <tbody>
          <TotalRow label="Subtotal" value={money(totals.subtotal)} />
          {totals.discount > 0 && (
            <TotalRow label="Discount" value={`−${money(totals.discount)}`} />
          )}
          <TotalRow label="Tax" value={money(totals.tax)} />
          <TotalRow label="Total" value={money(totals.total)} strong />
          {asked > 0 && (
            <TotalRow
              label={
                num(record['deposit_percent']) > 0
                  ? `Deposit asked (${num(record['deposit_percent'])}%)`
                  : 'Deposit asked'
              }
              value={money(asked)}
            />
          )}
          {deposits && received > 0 && (
            <>
              <TotalRow label="Received" value={`−${money(received)}`} />
              <TotalRow label="Left to pay" value={money(deposits.left_to_pay)} strong />
            </>
          )}
          {totals.paid !== null && totals.paid > 0 && spec.kind === 'invoice' && (
            <TotalRow label="Paid" value={`−${money(totals.paid)}`} />
          )}
          {totals.balance !== null && spec.kind === 'invoice' && (
            <TotalRow label="Balance due" value={money(totals.balance)} strong />
          )}
        </tbody>
      </table>

      {(notes.length > 0 || text(record['notes'])) && (
        <div
          style={{ clear: 'both', marginTop: 28, borderTop: `1px solid ${RULE}`, paddingTop: 10 }}
        >
          {text(record['notes']) && (
            <>
              <p style={S.label}>{spec.kind === 'credit-note' ? 'Reason' : 'Notes'}</p>
              <p style={{ ...S.small, color: INK, marginBottom: 8 }}>{text(record['notes'])}</p>
            </>
          )}
          {notes.length > 0 && (
            <>
              <p style={S.label}>Terms</p>
              {notes.map((note, index) => (
                <p key={index} style={S.small}>
                  {note}
                </p>
              ))}
            </>
          )}
        </div>
      )}
      <p
        style={{ ...S.small, clear: 'both', marginTop: 28, textAlign: 'center' }}
      >{`Thank you for your business — ${company.name}`}</p>
      {(() => {
        const docNum = documentNumber(spec, record);
        return docNum ? (
          <div style={{ marginTop: 14, textAlign: 'center' }}>
            <Barcode
              value={docNum}
              height={36}
              style={{ display: 'block', margin: '0 auto', maxWidth: 220, height: 36 }}
              title={`${spec.title} barcode ${docNum}`}
            />
            <p
              style={{
                margin: '4px 0 0',
                fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
                fontSize: 10,
                letterSpacing: 1,
                color: MUTED,
              }}
            >
              {docNum}
            </p>
          </div>
        ) : null;
      })()}
    </div>
  );
});
