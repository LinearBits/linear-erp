import type { FontToken, Mm, ResolvedTextPrimitive } from '../types';
import { getFont } from './fonts';
import { ptToMm } from './units';

/** Line height of a barcode or QR caption, on screen and in every export. */
export const CAPTION_LINE_HEIGHT = 1.1;

/** Tracking of a caption's digits in ems, on screen and in every export. */
export const CAPTION_TRACKING_EM = 0.12;

/**
 * Thickness of an underline or strike in ems: Chrome's auto thickness, which
 * the canvas draws and the exports copy. An underline is centred this far
 * below the baseline, a strike a third of the face's ascent above it.
 */
export const DECORATION_THICKNESS_EM = 0.1;

/**
 * Distance from the top of a CSS line box to its baseline. A unitless
 * line-height makes the box `lineHeight` ems tall with the face's ascent plus
 * descent centred in it, so the baseline sits half the leading below the top,
 * plus the ascent.
 */
export function baselineInLineBox(fontToken: FontToken, emMm: Mm, lineHeight: number): Mm {
  const { ascent, descent } = getFont(fontToken);
  return (emMm * (lineHeight + ascent - descent)) / 2;
}

/**
 * The baseline of each line of a text primitive, in label mm, the way
 * LabelCanvas lays the lines out: every run is a line box scaled with its
 * font size, runs on a line share one baseline, a line is as tall as its runs
 * reach above and below it, a blank line keeps a full line box, and the block
 * of lines is aligned inside the padded frame.
 */
export function textBaselines(
  p: Pick<ResolvedTextPrimitive, 'fontToken' | 'sizePt' | 'lineHeight' | 'lines' | 'valign'>,
  innerY: Mm,
  innerH: Mm,
): Mm[] {
  const emMm = ptToMm(p.sizePt);
  const above = baselineInLineBox(p.fontToken, emMm, p.lineHeight);
  const below = emMm * p.lineHeight - above;
  const boxes = p.lines.map((line) => {
    const scales = line.runs.filter((run) => run.text !== '').map((run) => run.scale);
    if (scales.length === 0) return { above, below };
    return {
      above: Math.max(...scales.map((scale) => scale * above)),
      below: Math.max(...scales.map((scale) => scale * below)),
    };
  });
  const blockH = boxes.reduce((sum, box) => sum + box.above + box.below, 0);
  let top =
    p.valign === 'top'
      ? innerY
      : p.valign === 'bottom'
        ? innerY + innerH - blockH
        : innerY + (innerH - blockH) / 2;
  return boxes.map((box) => {
    const baseline = top + box.above;
    top += box.above + box.below;
    return baseline;
  });
}
