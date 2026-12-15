import type { Edge, Node } from '@xyflow/react';
import { daysOred, describeField, FIELDS, tokenize, type FieldId, type Parsed } from './cron';

/**
 * The whole reading zone as ONE canvas, three quiet layers:
 *
 *   MEANING  ←  INPUT  →(five token wires)→  five field columns
 *
 * The typeable input IS a canvas node — still a real <input>, still the single
 * source of truth — and each of its five tokens is wired to the field it feeds.
 * A field is ONE borderless column (label · value · reading), not a box of
 * boxes: chrome appears only as state — hover, caret, error — never as
 * structure. The caret lights its wire, its column, nothing else.
 *
 * Every coordinate is DERIVED from the text on every render — no stored
 * positions; that defect class made the original node graph unlayoutable.
 * Columns wrap onto more rows on narrow screens instead of scaling below the
 * 12px legibility floor.
 *
 * No edges run between fields: cron is a conjunction, not a pipeline. The one
 * cross edge that can appear is real — dom OR dow, cron's most famous trap.
 *
 * No `extent: 'parent'` anywhere: it only constrains dragging (off here) and
 * clamps into the parent's MEASURED box, which is 0x0 before first measurement
 * — collapsing every node onto the origin.
 */

const MONO_RATIO = 0.604; // Geist Mono advance per em
const LABEL_CH = 7.4; // uppercase 12px semibold + 0.06em tracking
const PHRASE_CH = 6.4; // 12px sans average advance
const VALUE_FONT = 18; // --m-lg — the field value is the loudest thing in a column

const FIELD_H = 72; // pad 4 + label 16 + 4 + value 24 + 4 + reading 16 + pad 4
const FIELD_PAD_X = 8;
const FIELD_MIN_W = 76;
const FIELD_GAP = 8;
const ROW_GAP = 8;

const OR_EDGE_DROP = 28; // vertical room the OR edge needs under the columns
export const PAD = 10; // gutter between the graph and the stage edge

const MEANING_H = 48; // two lines + bottom pad; fixed so typing never shifts rows
const MEANING_CH = 9; // 18px sans semibold average advance
const MEANING_GAP = 8; // edge room between the sentence and the input
const INPUT_H = 44;
const INPUT_GAP = 16; // room for the five token wires to fan out
const INPUT_PAD_X = 14;
const INPUT_COPY_W = 40; // inline copy button clearance
const INPUT_MAX_FONT = 18;
const INPUT_MIN_FONT = 13;

type ExpressionIO = {
  inputRef: React.RefObject<HTMLInputElement | null>;
  onChange: React.ChangeEventHandler<HTMLInputElement>;
  onKeyDown: React.KeyboardEventHandler<HTMLInputElement>;
  onCaret: () => void;
  onCopy: () => void;
};

export type ExpressionCanvasProps = {
  expression: string;
  parsed: Parsed;
  caretToken: number | null;
  caret: number;
  errorFields: Set<FieldId>;
  meaning: string;
  stale: boolean;
  invalid: boolean;
  copied: boolean;
  io: ExpressionIO;
  onPickField: (id: FieldId) => void;
};

export type FieldNodeData = {
  id: FieldId;
  slot: string;
  label: string;
  raw: string;
  phrase: string;
  active: boolean;
  invalid: boolean;
};

export type MeaningNodeData = { text: string; stale: boolean };

export type InputNodeData = {
  expression: string;
  tokens: { raw: string; start: number; end: number }[];
  badSpans: [number, number][];
  caretToken: number | null;
  fontPx: number;
  handleXs: number[];
  invalid: boolean;
  copied: boolean;
  io: ExpressionIO;
};

/** Every node and edge of the reading zone, laid out against `availableW`. */
export function buildGraph(props: ExpressionCanvasProps, availableW: number) {
  const { expression, parsed, caretToken, errorFields, meaning, stale, invalid, copied, io } =
    props;

  const nodes: Node[] = [];
  const edges: Edge[] = [];
  const fieldsPresent = parsed.kind === 'fields';
  const badSpans: [number, number][] = fieldsPresent ? parsed.errors.map((e) => e.span) : [];
  const toks = tokenize(expression);

  // ── Measure the five columns; everything else hangs off their widths. ──
  const measured = FIELDS.map((meta, i) => {
    const parsedField = fieldsPresent ? parsed.fields[meta.id] : null;
    const raw = parsedField?.raw ?? '';
    const phrase = parsedField && !parsedField.error ? describeField(parsedField) : '—';
    const width = Math.max(
      FIELD_MIN_W,
      Math.ceil(
        Math.max(
          meta.slot.length * LABEL_CH,
          raw.length * VALUE_FONT * MONO_RATIO,
          phrase.length * PHRASE_CH,
        ) +
          FIELD_PAD_X * 2,
      ),
    );
    return { meta, i, raw, phrase, width };
  });

  // Wrap into rows that fit at scale 1 rather than shrinking to fit: scaling a
  // long expression down renders text below the legibility floor.
  const budget = Math.max(160, availableW);
  const rows: (typeof measured)[] = [];
  let row: typeof measured = [];
  let rowW = 0;
  for (const m of measured) {
    const next = rowW ? rowW + FIELD_GAP + m.width : m.width;
    if (row.length && next > budget) {
      rows.push(row);
      row = [m];
      rowW = m.width;
    } else {
      row.push(m);
      rowW = next;
    }
  }
  if (row.length) rows.push(row);

  const rowWidth = (r: typeof measured) =>
    r.reduce((a, m) => a + m.width, 0) + FIELD_GAP * (r.length - 1);
  const fieldsW = Math.max(...rows.map(rowWidth));

  // ── The shared column: sentence, input and fields align on one axis. ──
  const columnW = Math.max(fieldsW, 280);

  // Input hugs the expression (plus copy clearance), centred under the sentence —
  // never stretched to the full field-row width.
  const fitLen = Math.max(expression.length, 9);
  let fontPx = INPUT_MAX_FONT;
  const naturalInputW = Math.ceil(fitLen * fontPx * MONO_RATIO) + INPUT_PAD_X * 2 + INPUT_COPY_W;
  const inputW = Math.min(columnW, Math.max(200, naturalInputW));
  // Only shrink type if a long expression still overflows the column.
  if (inputW >= columnW) {
    fontPx = Math.min(
      INPUT_MAX_FONT,
      Math.floor((columnW - INPUT_PAD_X * 2 - INPUT_COPY_W) / (fitLen * MONO_RATIO)),
    );
  }
  const scrolls = fontPx < INPUT_MIN_FONT;
  if (scrolls) fontPx = INPUT_MIN_FONT;
  const charW = fontPx * MONO_RATIO;
  const wireTokens = !scrolls && toks.length === 5;
  const handleXs = wireTokens ? toks.map((t) => INPUT_PAD_X + ((t.start + t.end) / 2) * charW) : [];

  const meaningW = Math.min(columnW, Math.max(180, Math.ceil(meaning.length * MEANING_CH) + 32));
  const inputY = MEANING_H + MEANING_GAP;
  const fieldsY = inputY + INPUT_H + INPUT_GAP;
  const inputX = (columnW - inputW) / 2;

  nodes.push({
    id: 'meaning',
    type: 'meaning',
    position: { x: (columnW - meaningW) / 2, y: 0 },
    draggable: false,
    selectable: false,
    width: meaningW,
    height: MEANING_H,
    style: { width: meaningW, height: MEANING_H },
    data: { text: meaning, stale } satisfies MeaningNodeData,
  });

  nodes.push({
    id: 'input',
    type: 'exprInput',
    position: { x: inputX, y: inputY },
    draggable: false,
    selectable: false,
    width: inputW,
    height: INPUT_H,
    // width/height as node properties, not just style: React Flow needs the
    // size in the store before its own measurement pass runs.
    style: { width: inputW, height: INPUT_H },
    data: {
      expression,
      tokens: toks,
      badSpans,
      caretToken,
      fontPx,
      handleXs,
      invalid,
      copied,
      io,
    } satisfies InputNodeData,
  });

  // The sentence is derived from the string — one quiet edge states that.
  edges.push({
    id: 'reads',
    source: 'input',
    sourceHandle: 'reads',
    target: 'meaning',
    targetHandle: 'in',
    type: 'straight',
    className: 'cv-desc-edge',
    selectable: false,
    focusable: false,
  });

  rows.forEach((r, rowIndex) => {
    // Centre each row on the shared axis.
    let x = (columnW - rowWidth(r)) / 2;
    const y = fieldsY + rowIndex * (FIELD_H + ROW_GAP);
    for (const m of r) {
      const fieldId = `f-${m.meta.id}`;
      nodes.push({
        id: fieldId,
        type: 'field',
        position: { x, y },
        draggable: false,
        selectable: false,
        width: m.width,
        height: FIELD_H,
        style: { width: m.width, height: FIELD_H },
        data: {
          id: m.meta.id,
          slot: m.meta.slot,
          label: m.meta.label,
          raw: m.raw,
          phrase: m.phrase,
          active: caretToken === m.i,
          invalid: errorFields.has(m.meta.id),
        } satisfies FieldNodeData,
      });

      // Each input token is wired to the field it feeds; the caret's wire lights.
      if (wireTokens) {
        edges.push({
          id: `tok-${m.i}`,
          source: 'input',
          sourceHandle: `tok-${m.i}`,
          target: fieldId,
          targetHandle: 'from-input',
          type: 'default',
          className: `cv-tok-edge ${caretToken === m.i ? 'is-active' : ''}`,
          selectable: false,
          focusable: false,
        });
      }

      x += m.width + FIELD_GAP;
    }
  });

  // The only relationship in cron that an edge can honestly assert: when neither
  // day-of-month nor day-of-week starts with *, cron ORs them.
  if (fieldsPresent && !parsed.errors.length && daysOred(parsed.fields)) {
    edges.push({
      id: 'or-trap',
      source: 'f-dom',
      sourceHandle: 'or',
      target: 'f-dow',
      targetHandle: 'or-in',
      type: 'smoothstep',
      label: 'or',
      className: 'cv-or-edge',
      selectable: false,
      focusable: false,
    });
  }

  // The OR edge drops below the columns and loops back up; reserve its room.
  const rowsH = rows.length * FIELD_H + (rows.length - 1) * ROW_GAP;
  const contentH = fieldsY + rowsH + (edges.some((e) => e.id === 'or-trap') ? OR_EDGE_DROP : 0);

  return { nodes, edges, columnW, contentH };
}
