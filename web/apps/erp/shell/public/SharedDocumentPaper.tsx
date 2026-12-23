import { forwardRef, type CSSProperties } from 'react';
import { QrSvg } from '@erp/components/QrSvg';
import type {
  SharedDocument,
  SharedParty,
  SharedTable,
  SharedTotal,
} from '@erp/platform/sharedDocumentApi';
import './sharedDocument.css';

/*
 * The document exactly as the company's PDF words it, on a white sheet. Styles
 * are inline because the sheet is printed through a bare frame that loads none
 * of the app's CSS; `sharedDocument.css` only refits it to a narrow screen.
 */

const INK = '#1a1a1a';
const MUTED = '#5f5f5f';
const RULE = '#e3e3e3';

const S = {
  paper: {
    background: '#fff',
    color: INK,
    colorScheme: 'light',
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, Arial, sans-serif',
    fontSize: 13,
    lineHeight: 1.45,
    boxSizing: 'border-box',
    padding: '12mm 11mm',
    border: `1px solid ${RULE}`,
    borderRadius: 4,
    overflowWrap: 'anywhere',
  },
  head: { display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: 24 },
  text: { margin: 0, whiteSpace: 'pre-line' },
  small: { margin: 0, color: MUTED, fontSize: 12, whiteSpace: 'pre-line' },
  label: { margin: '0 0 2px', color: MUTED, fontSize: 11, fontWeight: 600 },
  title: { margin: 0, fontSize: 20, fontWeight: 700 },
  mark: {
    display: 'inline-block',
    margin: '4px 0 0',
    padding: '1px 8px',
    border: `1.5px solid ${INK}`,
    borderRadius: 4,
    fontSize: 12,
    fontWeight: 700,
  },
  table: { width: '100%', borderCollapse: 'collapse', marginTop: 20 },
  th: {
    padding: 6,
    borderBottom: `1.5px solid ${INK}`,
    color: MUTED,
    fontSize: 11,
    fontWeight: 600,
    textAlign: 'start',
  },
  td: { padding: '7px 6px', borderBottom: `1px solid ${RULE}`, verticalAlign: 'top' },
  number: { textAlign: 'end', fontVariantNumeric: 'tabular-nums', whiteSpace: 'nowrap' },
  sums: { display: 'flex', flexWrap: 'wrap', alignItems: 'flex-start', gap: 16, marginTop: 14 },
  totals: { width: 'min(100%, 20rem)', margin: 0, marginInlineStart: 'auto' },
  total: { display: 'flex', justifyContent: 'space-between', gap: 16, padding: '4px 6px' },
} satisfies Record<string, CSSProperties>;

function Party({ party }: { readonly party: SharedParty }) {
  return (
    <div style={{ minWidth: 0 }}>
      {party.label && <p style={S.label}>{party.label}</p>}
      <p dir="auto" style={{ ...S.text, fontWeight: 600 }}>
        {party.name}
      </p>
      {party.details?.map((line, index) => (
        <p key={index} dir="auto" style={S.small}>
          {line}
        </p>
      ))}
    </div>
  );
}

function Lines({ table }: { readonly table: SharedTable }) {
  const side = (index: number): CSSProperties => (table.columns[index]?.number ? S.number : {});
  return (
    <table className="erp-shared-lines" style={S.table}>
      <thead>
        <tr>
          {table.columns.map((column, index) => (
            <th key={index} scope="col" style={{ ...S.th, ...side(index) }}>
              {column.title}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {table.rows.length === 0 && (
          <tr>
            <td colSpan={table.columns.length} style={{ ...S.td, color: MUTED }}>
              {table.empty}
            </td>
          </tr>
        )}
        {table.rows.map((row, index) => (
          <tr key={index} style={{ breakInside: 'avoid', fontWeight: row.strong ? 600 : 400 }}>
            {row.cells.map((cell, at) => (
              <td
                key={at}
                data-label={table.columns[at]?.title}
                data-blank={cell.text ? undefined : ''}
                style={{ ...S.td, ...side(at) }}
              >
                <span dir="auto">{cell.text}</span>
                {cell.detail && (
                  <span dir="auto" style={{ ...S.small, display: 'block', fontWeight: 400 }}>
                    {cell.detail}
                  </span>
                )}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Totals({ totals }: { readonly totals: readonly SharedTotal[] }) {
  return (
    <dl style={S.totals}>
      {totals.map((total, index) => (
        <div
          key={index}
          style={{
            ...S.total,
            ...(total.strong
              ? { borderTop: `1.5px solid ${INK}`, fontWeight: 700, fontSize: 15 }
              : {}),
          }}
        >
          <dt style={{ color: total.strong ? INK : MUTED }}>{total.label}</dt>
          <dd style={{ ...S.number, margin: 0 }}>{total.amount}</dd>
        </div>
      ))}
    </dl>
  );
}

export const SharedDocumentPaper = forwardRef<HTMLElement, { readonly document: SharedDocument }>(
  function SharedDocumentPaper({ document: doc }, ref) {
    const totals = [...(doc.totals ?? []), ...(doc.settled ?? [])];
    return (
      <article
        ref={ref}
        data-paper=""
        aria-label={`${doc.title} ${doc.number}`}
        className="erp-shared-paper"
        style={S.paper}
      >
        <div style={S.head}>
          <div style={{ minWidth: 0 }}>
            {doc.logo_url && (
              <img
                src={doc.logo_url}
                alt=""
                style={{
                  display: 'block',
                  maxWidth: 160,
                  maxHeight: 48,
                  objectFit: 'contain',
                  marginBottom: 8,
                }}
              />
            )}
            <Party party={doc.seller} />
          </div>
          <div className="erp-shared-facts" style={{ textAlign: 'end' }}>
            <h2 style={S.title}>{doc.title}</h2>
            <p style={{ ...S.text, fontWeight: 600 }}>{doc.number}</p>
            {doc.mark && <p style={S.mark}>{doc.mark}</p>}
            {doc.facts?.map((fact) => (
              <p key={fact.label} style={S.small}>
                {`${fact.label}: `}
                <span dir="auto" style={{ color: INK }}>
                  {fact.value}
                </span>
              </p>
            ))}
          </div>
        </div>
        {doc.parties && doc.parties.length > 0 && (
          <div style={{ ...S.head, marginTop: 22, justifyContent: 'flex-start' }}>
            {doc.parties.map((party, index) => (
              <Party key={index} party={party} />
            ))}
          </div>
        )}
        <Lines table={doc.lines} />
        {(doc.qr || totals.length > 0) && (
          <div style={S.sums}>
            {doc.qr && (
              <QrSvg value={doc.qr} size={113} label="Seller, tax number, time, total and tax" />
            )}
            {totals.length > 0 && <Totals totals={totals} />}
          </div>
        )}
        {doc.after?.map((table, index) => (
          <Lines key={index} table={table} />
        ))}
        {doc.sections?.map((section, index) => (
          <div key={index} style={{ marginTop: 18 }}>
            <p style={S.label}>{section.title}</p>
            <p dir="auto" style={S.text}>
              {section.text}
            </p>
          </div>
        ))}
        {doc.pay && (
          <div style={{ marginTop: 18, borderTop: `1px solid ${RULE}`, paddingTop: 12 }}>
            <p style={S.label}>{`How to pay ${doc.pay.amount}`}</p>
            <p dir="auto" style={S.text}>
              {doc.pay.instructions}
            </p>
          </div>
        )}
        {doc.footer && (
          <p dir="auto" style={{ ...S.small, marginTop: 24 }}>
            {doc.footer}
          </p>
        )}
      </article>
    );
  },
);
