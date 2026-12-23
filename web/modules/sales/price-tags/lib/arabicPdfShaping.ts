import type { FontWeight } from '../types';
import table from './cairoPdfShaping.json';

/**
 * Shapes text for the Cairo PDF faces the way HarfBuzz shapes Cairo on screen.
 *
 * jsPDF draws a string glyph by glyph through the cmap and cannot position
 * marks, so shaping happens here: joining forms, ccmp and rlig ligatures, and
 * GPOS mark anchors, all read from the font by
 * scripts/build-pdf-arabic-fonts.py. The shaped text holds codepoints the PDF
 * faces map straight to the glyphs HarfBuzz picks; jsPDF's own Arabic pass
 * leaves them alone. Marks that attach to a glyph come back separately, with
 * their anchor offset, for the caller to draw on top of it.
 */

type Anchor = readonly [number, number] | null;
type JoiningType = 'U' | 'L' | 'R' | 'D' | 'T';

interface LigatureLookup {
  ignoreMarks: boolean;
  rules: Record<string, ReadonlyArray<readonly [readonly number[], number]>>;
}

interface PositionStep {
  type: 'base' | 'ligature' | 'mark';
  /** Mark code → [anchor class, x, y]. */
  marks: Record<string, readonly [number, number, number]>;
  /** Base or mark code → anchor per class; ligature code → that per component. */
  bases: Record<string, readonly Anchor[] | readonly (readonly Anchor[])[]>;
  filter?: readonly number[] | undefined;
}

interface ShapingTable {
  ccmp: readonly LigatureLookup[];
  combiningClasses: Record<string, number>;
  compositions: ReadonlyArray<readonly [number, number, number]>;
  forms: Record<string, ReadonlyArray<number | null>>;
  joining: ReadonlyArray<readonly [number, number, string]>;
  /** First code → second code → a copy of the second glyph widened by the kern. */
  kerning: Record<string, Record<string, number>>;
  marks: readonly number[];
  positioning: Record<string, readonly PositionStep[]>;
  rlig: readonly LigatureLookup[];
  unitsPerEm: number;
}

interface PdfMark {
  /** UTF-16 offset in the shaped text of the glyph the mark attaches to. */
  base: number;
  text: string;
  /** Offset from that glyph's origin in em, y up. */
  x: number;
  y: number;
}

export interface PdfShapedText {
  text: string;
  marks: PdfMark[];
  /**
   * Logical text behind each code in `text` and `marks` that stands for other
   * characters: a positional form for its letter, a ligature for its letters
   * in logical order, a kerned copy for the glyph it copies.
   */
  toUnicode: ReadonlyMap<number, string>;
}

const DATA = table as unknown as ShapingTable;

function buildJoining(): ReadonlyMap<number, JoiningType> {
  const map = new Map<number, JoiningType>();
  for (const [start, end, type] of DATA.joining) {
    for (let cp = start; cp <= end; cp += 1) map.set(cp, type as JoiningType);
  }
  return map;
}

function buildCompositions(): ReadonlyMap<number, ReadonlyMap<number, number>> {
  const map = new Map<number, Map<number, number>>();
  for (const [base, mark, composed] of DATA.compositions) {
    const byMark = map.get(base) ?? new Map<number, number>();
    byMark.set(mark, composed);
    map.set(base, byMark);
  }
  return map;
}

const JOINING = buildJoining();
const COMBINING_CLASS = new Map(
  Object.entries(DATA.combiningClasses).map(([cp, cc]) => [Number(cp), cc]),
);
const COMPOSITIONS = buildCompositions();
const MARKS = new Set(DATA.marks);
/** HarfBuzz moves these hamza and madda modifiers ahead of other marks. */
const MODIFIER_MARKS = new Set([0x0654, 0x0655, 0x0658, 0x06dc, 0x06e3, 0x06e7, 0x06e8]);
const TRANSPARENT = /[\p{Mn}\p{Me}\p{Cf}]/u;
const NEEDS_SHAPING = /[\u0600-\u08ff\ufb50-\ufdff\ufe70-\ufeff]/;
const FORM_ISOLATED = 0;
const FORM_FINAL = 1;
const FORM_INITIAL = 2;
const FORM_MEDIAL = 3;

interface Slot {
  code: number;
  /** Codepoint the slot came from, which decides its joining type. */
  source: number;
  /** Characters the slot stands for, in logical order. */
  text: string;
  mark: boolean;
  /** Ligature a glyph forms or sits inside; 0 for neither. */
  ligId: number;
  /** Component of that ligature a mark follows, from 1. */
  ligComp: number;
}

interface Placement {
  attach: number;
  x: number;
  y: number;
}

function joiningType(cp: number): JoiningType {
  return JOINING.get(cp) ?? (TRANSPARENT.test(String.fromCodePoint(cp)) ? 'T' : 'U');
}

/** Canonical mark order with HarfBuzz's Arabic tweaks, then recomposition. */
function normalize(input: readonly number[]): number[] {
  const items = input.map((cp) => ({ cp, cc: COMBINING_CLASS.get(cp) ?? 0 }));
  for (let start = 0; start < items.length;) {
    if (items[start]!.cc === 0) {
      start += 1;
      continue;
    }
    let end = start;
    while (end < items.length && items[end]!.cc > 0) end += 1;
    const run = items.slice(start, end).sort((a, b) => a.cc - b.cc);
    let front = 0;
    let i = 0;
    for (const cc of [220, 230]) {
      while (i < run.length && run[i]!.cc < cc) i += 1;
      if (i === run.length) break;
      if (run[i]!.cc > cc) continue;
      let j = i;
      while (j < run.length && run[j]!.cc === cc && MODIFIER_MARKS.has(run[j]!.cp)) j += 1;
      if (i === j) continue;
      const moved = run.splice(i, j - i);
      for (const item of moved) item.cc = cc === 220 ? 22 : 26;
      run.splice(front, 0, ...moved);
      front += moved.length;
      i = j;
    }
    items.splice(start, end - start, ...run);
    start = end;
  }

  const out: Array<{ cp: number; cc: number }> = [];
  let starter = -1;
  for (const item of items) {
    if (starter >= 0 && item.cc > 0) {
      const unblocked = starter === out.length - 1 || out[out.length - 1]!.cc < item.cc;
      const composed = unblocked ? COMPOSITIONS.get(out[starter]!.cp)?.get(item.cp) : undefined;
      if (composed !== undefined) {
        out[starter] = { cp: composed, cc: 0 };
        continue;
      }
    }
    if (item.cc === 0) starter = out.length;
    out.push(item);
  }
  return out.map((item) => item.cp);
}

function ligate(slots: Slot[], lookup: LigatureLookup, nextLigId: () => number): void {
  for (let i = 0; i < slots.length; i += 1) {
    if (lookup.ignoreMarks && slots[i]!.mark) continue;
    const rules = lookup.rules[slots[i]!.code];
    if (!rules) continue;
    for (const [rest, ligature] of rules) {
      const positions = [i];
      for (const code of rest) {
        let j = positions[positions.length - 1]! + 1;
        while (lookup.ignoreMarks && j < slots.length && slots[j]!.mark) j += 1;
        if (j >= slots.length || slots[j]!.code !== code) break;
        positions.push(j);
      }
      if (positions.length !== rest.length + 1) continue;

      const allMarks = positions.every((p) => slots[p]!.mark);
      const baseWithMarks = !slots[i]!.mark && positions.slice(1).every((p) => slots[p]!.mark);
      const id = allMarks || baseWithMarks ? 0 : nextLigId();
      if (id) {
        for (let k = 1; k < positions.length; k += 1) {
          for (let m = positions[k - 1]! + 1; m < positions[k]!; m += 1) {
            slots[m]!.ligId = id;
            slots[m]!.ligComp = k;
          }
        }
      }
      slots[i] = {
        code: ligature,
        source: slots[i]!.source,
        text: positions.map((p) => slots[p]!.text).join(''),
        mark: MARKS.has(ligature),
        ligId: id,
        ligComp: 0,
      };
      for (let k = positions.length - 1; k > 0; k -= 1) {
        slots.splice(positions[k]!, 1);
      }
      break;
    }
  }
}

function applyJoining(slots: Slot[]): void {
  const types = slots.map((slot) => joiningType(slot.source));
  const joinsLeft = (type: JoiningType) => type === 'D' || type === 'L';
  const joinsRight = (type: JoiningType) => type === 'D' || type === 'R';
  let previous = -1;
  for (let i = 0; i < slots.length; i += 1) {
    const type = types[i];
    if (type === 'T') continue;
    let next = i + 1;
    while (next < slots.length && types[next] === 'T') next += 1;
    const right = joinsRight(type!) && previous >= 0 && joinsLeft(types[previous]!);
    const left = joinsLeft(type!) && next < slots.length && joinsRight(types[next]!);
    const form = right ? (left ? FORM_MEDIAL : FORM_FINAL) : left ? FORM_INITIAL : FORM_ISOLATED;
    const forms = DATA.forms[slots[i]!.source];
    if (forms) slots[i]!.code = forms[form] ?? forms[FORM_ISOLATED] ?? slots[i]!.code;
    previous = i;
  }
}

function position(slots: Slot[], weight: FontWeight): Array<Placement | null> {
  const placements: Array<Placement | null> = slots.map(() => null);
  const steps = DATA.positioning[weight] ?? DATA.positioning[400];
  for (const step of steps!) {
    const filter = step.filter ? new Set(step.filter) : null;
    for (let i = 0; i < slots.length; i += 1) {
      const slot = slots[i];
      const record = slot!.mark ? step.marks[slot!.code] : undefined;
      if (!record || (filter && !filter.has(slot!.code))) continue;
      const [markClass, markX, markY] = record;
      let j = i - 1;
      let anchor: Anchor | undefined;
      if (step.type === 'mark') {
        while (j >= 0 && slots[j]!.mark && filter && !filter.has(slots[j]!.code)) j -= 1;
        if (j < 0 || !slots[j]!.mark) continue;
        const other = slots[j];
        const sameBase =
          slot!.ligId === other!.ligId
            ? slot!.ligId === 0 || slot!.ligComp === other!.ligComp
            : (slot!.ligId > 0 && slot!.ligComp === 0) ||
              (other!.ligId > 0 && other!.ligComp === 0);
        if (!sameBase) continue;
        anchor = (step.bases[other!.code] as readonly Anchor[] | undefined)?.[markClass];
      } else {
        while (j >= 0 && slots[j]!.mark) j -= 1;
        if (j < 0) continue;
        const base = slots[j];
        if (step.type === 'base') {
          anchor = (step.bases[base!.code] as readonly Anchor[] | undefined)?.[markClass];
        } else {
          const components = step.bases[base!.code] as readonly (readonly Anchor[])[] | undefined;
          if (!components) continue;
          const component =
            base!.ligId && base!.ligId === slot!.ligId && slot!.ligComp > 0
              ? Math.min(components.length, slot!.ligComp) - 1
              : components.length - 1;
          anchor = components[component]?.[markClass];
        }
      }
      if (!anchor) continue;
      placements[i] = { attach: j, x: anchor[0] - markX, y: anchor[1] - markY };
    }
  }
  return placements;
}

export function shapeCairoForPdf(text: string, weight: FontWeight): PdfShapedText {
  if (!NEEDS_SHAPING.test(text)) return { text, marks: [], toUnicode: new Map() };

  const slots: Slot[] = normalize(Array.from(text, (ch) => ch.codePointAt(0)!)).map((code) => ({
    code,
    source: code,
    text: String.fromCodePoint(code),
    mark: MARKS.has(code),
    ligId: 0,
    ligComp: 0,
  }));
  let ligIds = 0;
  const nextLigId = () => (ligIds += 1);

  // ccmp only fuses marks, which joining treats as transparent anyway.
  for (const lookup of DATA.ccmp) ligate(slots, lookup, nextLigId);
  applyJoining(slots);
  for (const lookup of DATA.rlig) ligate(slots, lookup, nextLigId);

  const placements = position(slots, weight);
  const root = (i: number): { index: number; x: number; y: number } => {
    const placement = placements[i]!;
    const target = placements[placement.attach];
    if (!slots[placement.attach]!.mark || !target) {
      return { index: placement.attach, x: placement.x, y: placement.y };
    }
    const parent = root(placement.attach);
    return {
      index: parent.index,
      x: parent.x + placement.x,
      y: parent.y + placement.y,
    };
  };

  const codes = slots.map((slot) => slot.code);
  let previous = -1;
  slots.forEach((slot, i) => {
    if (slot.mark) return;
    const variant = previous >= 0 ? DATA.kerning[slots[previous]!.code]?.[slot.code] : undefined;
    if (variant !== undefined) codes[i] = variant;
    previous = i;
  });

  let shaped = '';
  const offsets: number[] = [];
  slots.forEach((slot, i) => {
    if (slot.mark && placements[i]) return;
    offsets[i] = shaped.length;
    shaped += String.fromCodePoint(codes[i]!);
  });
  const marks: PdfMark[] = [];
  const em = DATA.unitsPerEm;
  slots.forEach((slot, i) => {
    if (!slot.mark || !placements[i]) return;
    const { index, x, y } = root(i);
    marks.push({
      base: offsets[index]!,
      text: String.fromCodePoint(slot.code),
      x: x / em,
      y: y / em,
    });
  });
  const toUnicode = new Map<number, string>();
  slots.forEach((slot, i) => {
    if (slot.text !== String.fromCodePoint(codes[i]!)) {
      toUnicode.set(codes[i]!, slot.text);
    }
  });
  return { text: shaped, marks, toUnicode };
}
