import type { CSSProperties, ReactNode, Ref } from 'react';
import type { Letterhead } from '../lib/letterFacts';
import { letterBlocks, letterDirection, letterPieces } from '../lib/letterText';
import type { LetterPayload } from '../lib/letters/letterParts';

/**
 * The letter on an A4 sheet. Styles are inline because the sheet prints
 * through a frame without the app's CSS, and paper stays black on white.
 */
const INK = '#1a1a1a';
const MUTED = '#5c5c5c';
const RULE = '#d8d8d8';

const S = {
  paper: {
    background: '#fff',
    color: INK,
    fontFamily:
      'Charter, "Bitstream Charter", Cambria, "Times New Roman", "Noto Naskh Arabic", serif',
    fontSize: 14,
    lineHeight: 1.6,
    width: '100%',
    maxWidth: '210mm',
    minHeight: '260mm',
    margin: '0 auto',
    padding: 'clamp(20px, 6%, 18mm)',
    boxSizing: 'border-box',
    boxShadow: '0 1px 2px rgba(0,0,0,.08), 0 8px 24px rgba(0,0,0,.08)',
    borderRadius: 2,
    overflowWrap: 'anywhere',
  },
  head: {
    display: 'flex',
    alignItems: 'center',
    gap: 16,
    borderBottom: `2px solid ${INK}`,
    paddingBottom: 12,
    marginBottom: 28,
  },
  small: {
    color: MUTED,
    fontSize: 12,
    lineHeight: 1.45,
    margin: 0,
    fontFamily: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", Arial, sans-serif',
  },
  block: { margin: '0 0 14px', whiteSpace: 'pre-line' },
  cell: { padding: '5px 0', borderBottom: `1px solid ${RULE}`, verticalAlign: 'top' },
  blank: {
    font: 'inherit',
    color: '#7a4b00',
    background: '#fff1d6',
    border: 0,
    borderBottom: '1px solid #b87400',
    padding: '0 4px',
    cursor: 'pointer',
  },
  sign: { width: '45%', minWidth: 180, borderTop: `1px solid ${INK}`, paddingTop: 6 },
} satisfies Record<string, CSSProperties>;

/** On paper a blank is an empty line to write on. */
const PRINT_BLANKS =
  '@media print{[data-blank]{color:transparent!important;background:none!important;border-bottom:1px solid #1a1a1a!important;min-width:40mm;display:inline-block}}';

export function LetterPaper({
  letter,
  date,
  reference,
  head,
  showHead,
  onPickBlank,
  ref,
}: {
  readonly letter: LetterPayload;
  readonly date: string;
  readonly reference: string;
  readonly head: Letterhead;
  /** Off for paper that already carries the company's letterhead. */
  readonly showHead: boolean;
  readonly onPickBlank?: ((label: string) => void) | undefined;
  readonly ref?: Ref<HTMLDivElement> | undefined;
}) {
  const say = (text: string): ReactNode =>
    letterPieces(text).map((piece, index) =>
      !piece.blank ? (
        piece.text
      ) : onPickBlank ? (
        <button
          key={index}
          tabIndex={0}
          type="button"
          data-blank=""
          style={S.blank}
          onClick={() => onPickBlank(piece.text)}
        >
          {piece.text}
        </button>
      ) : (
        <span key={index} data-blank="" style={{ ...S.blank, cursor: 'inherit' }}>
          {piece.text}
        </span>
      ),
    );
  return (
    <div ref={ref} data-paper="" dir={letterDirection(letter)} style={S.paper}>
      <style>{PRINT_BLANKS}</style>
      {showHead ? (
        <div style={S.head}>
          {head.logoUrl && (
            <img src={head.logoUrl} alt="" style={{ maxHeight: 56, maxWidth: 150 }} />
          )}
          <div>
            <p dir="auto" style={{ margin: 0, fontSize: 19, fontWeight: 700, lineHeight: 1.3 }}>
              {head.name}
            </p>
            {head.lines.map((line) => (
              <p key={line} dir="auto" style={S.small}>
                {line}
              </p>
            ))}
          </div>
        </div>
      ) : (
        <div aria-hidden="true" style={{ height: '35mm' }} />
      )}
      <p style={{ ...S.block, textAlign: 'end' }}>
        <bdi>{date}</bdi>
        {reference && (
          <>
            <br />
            <bdi style={{ color: MUTED, fontSize: 13 }}>{`Ref: ${reference}`}</bdi>
          </>
        )}
      </p>
      {letter.to.trim() && <p style={{ ...S.block, marginBottom: 20 }}>{say(letter.to)}</p>}
      {letter.subject.trim() && (
        <h2 style={{ fontSize: 17, lineHeight: 1.35, margin: '0 0 16px' }}>
          {say(letter.subject)}
        </h2>
      )}
      {letterBlocks(letter.body).map((block, index) =>
        block.kind === 'list' ? (
          <ul key={index} style={{ margin: '0 0 14px', paddingInlineStart: 22 }}>
            {block.items.map((item, at) => (
              <li key={at} style={{ listStyle: 'disc', marginBottom: 3 }}>
                {say(item)}
              </li>
            ))}
          </ul>
        ) : block.kind === 'facts' ? (
          <table
            key={index}
            style={{ width: '100%', borderCollapse: 'collapse', margin: '0 0 16px' }}
          >
            <tbody>
              {block.rows.map(([label, value], at) => (
                <tr key={at} style={{ breakInside: 'avoid' }}>
                  <th
                    scope="row"
                    style={{
                      ...S.cell,
                      width: '38%',
                      textAlign: 'start',
                      fontWeight: 400,
                      color: MUTED,
                      paddingInlineEnd: 12,
                    }}
                  >
                    {say(label)}
                  </th>
                  <td style={{ ...S.cell, fontWeight: 600 }}>
                    <bdi dir={letterDirection({ ...letter, subject: value, body: '' })}>
                      {say(value)}
                    </bdi>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p key={index} style={S.block}>
            {say(block.text)}
          </p>
        ),
      )}
      {letter.signature.trim() && (
        <div style={{ breakInside: 'avoid', paddingTop: 44 }}>
          <p style={{ ...S.sign, margin: 0, whiteSpace: 'pre-line' }}>{say(letter.signature)}</p>
        </div>
      )}
      {letter.acceptance.trim() && (
        <div
          style={{
            breakInside: 'avoid',
            marginTop: 32,
            padding: 16,
            border: `1px solid ${RULE}`,
          }}
        >
          <p style={{ ...S.block, marginBottom: 40 }}>{say(letter.acceptance)}</p>
          <div style={{ display: 'flex', gap: 24, ...S.small }}>
            <span style={{ flex: 2, borderTop: `1px solid ${INK}`, paddingTop: 4 }}>
              {letterDirection(letter) === 'rtl' ? 'التوقيع' : 'Signature'}
            </span>
            <span style={{ flex: 1, borderTop: `1px solid ${INK}`, paddingTop: 4 }}>
              {letterDirection(letter) === 'rtl' ? 'التاريخ' : 'Date'}
            </span>
          </div>
        </div>
      )}
    </div>
  );
}
