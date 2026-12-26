import type { CSSProperties } from 'react';
import type {
  DropShadow,
  Frame,
  ResolvedImagePrimitive,
  ResolvedModulesPrimitive,
  ResolvedTextPrimitive,
  Stroke,
} from '../../lib/types';
import { containsArabic, getFont } from '../../lib/fonts';
import { cssFilterFor } from '../../lib/imageAdjust';
import { visualRuns } from '../../lib/runOrder';
import { CAPTION_LINE_HEIGHT, CAPTION_TRACKING_EM } from '../../lib/textLayout';
import { MM_TO_PX } from '../../lib/units';

export const px = (mm: number, scale: number) => mm * MM_TO_PX * scale;

function shadowCss(shadow: DropShadow | undefined, scale: number): string | undefined {
  if (!shadow) return undefined;
  return (
    `${px(shadow.dxMm, scale)}px ${px(shadow.dyMm, scale)}px ` +
    `${px(Math.max(0, shadow.blurMm), scale)}px ${shadow.color}`
  );
}

export function dropShadowFilter(
  shadow: DropShadow | undefined,
  scale: number,
): string | undefined {
  const value = shadowCss(shadow, scale);
  return value ? `drop-shadow(${value})` : undefined;
}

export function frameStyle(primitive: { frame: Frame }, scale: number): CSSProperties {
  const { frame } = primitive;
  const style: CSSProperties = {
    position: 'absolute',
    left: px(frame.xMm, scale),
    top: px(frame.yMm, scale),
    width: px(frame.wMm, scale),
    height: px(frame.hMm, scale),
  };
  if (frame.rotationDeg) {
    style.transform = `rotate(${frame.rotationDeg}deg)`;
    style.transformOrigin = 'center center';
  }
  return style;
}

export function TextPrimitive({
  primitive,
  scale,
}: {
  primitive: ResolvedTextPrimitive;
  scale: number;
}) {
  const font = getFont(primitive.fontToken);
  const fontSizePx = primitive.sizePt * (96 / 72) * scale;
  const justify =
    primitive.valign === 'top'
      ? 'flex-start'
      : primitive.valign === 'bottom'
        ? 'flex-end'
        : 'center';
  const alignItems =
    primitive.align === 'left'
      ? primitive.rtl
        ? 'flex-end'
        : 'flex-start'
      : primitive.align === 'right'
        ? primitive.rtl
          ? 'flex-start'
          : 'flex-end'
        : 'center';
  const arabic = primitive.lines.some((line) => line.runs.some((run) => containsArabic(run.text)));

  // text-shadow shadows the fill and the stroke one after the other, so the
  // fill's shadow lands on top of the stroke. A drop-shadow filter shadows the
  // outlined glyphs as one shape, the way the SVG and PDF exports do.
  const outlineShadow =
    primitive.stroke && primitive.shadow ? dropShadowFilter(primitive.shadow, scale) : undefined;

  const container: CSSProperties = {
    ...frameStyle(primitive, scale),
    display: 'flex',
    flexDirection: 'column',
    justifyContent: justify,
    alignItems,
    opacity: primitive.opacity,
    color: primitive.color,
    fontFamily: font.cssStack,
    fontWeight: primitive.weight,
    fontStyle: primitive.italic ? 'italic' : 'normal',
    fontSize: fontSizePx,
    // The PDF can draw neither ligatures nor contextual alternates, so Latin
    // text goes without them; Arabic keeps the forms its shaping needs.
    fontVariantLigatures: arabic ? undefined : 'none',
    lineHeight: primitive.lineHeight,
    letterSpacing: `${primitive.letterSpacing / 1000}em`,
    direction: primitive.rtl ? 'rtl' : 'ltr',
    unicodeBidi: 'isolate',
    whiteSpace: 'pre',
    overflow: 'visible',
    pointerEvents: 'none',
    textShadow: outlineShadow ? undefined : shadowCss(primitive.shadow, scale),
  };

  // An explicit colour keeps an outlined line's decoration a plain bar in the
  // text colour, which is what the exports draw; they never skip descenders.
  if (primitive.underline) {
    container.textDecoration = 'underline';
    container.textDecorationColor = primitive.color;
    container.textDecorationSkipInk = 'none';
  }

  if (primitive.stroke) {
    container.paintOrder = 'stroke';
    container.WebkitTextStrokeColor = primitive.stroke.color;
    container.WebkitTextStrokeWidth = `${px(primitive.stroke.widthMm, scale)}px`;
  }

  if (primitive.background) {
    container.background = primitive.background.fill;
    container.borderRadius = px(primitive.background.radiusMm, scale);
    container.padding = px(primitive.background.paddingMm, scale);
  }

  // Runs are separate flex items, so bidi never reorders them: visualRuns
  // fixes the left-to-right order the SVG and PDF exports draw too.
  const lines = primitive.lines.map((line, lineIndex) => (
    <span
      key={lineIndex}
      style={{
        display: 'inline-flex',
        alignItems: 'baseline',
        direction: 'ltr',
        // An empty flex line would collapse; a blank line keeps its line box.
        minHeight: line.runs.some((run) => run.text !== '')
          ? undefined
          : `${primitive.lineHeight}em`,
      }}
    >
      {visualRuns(line.runs, primitive.rtl).map(({ run, rtl }, runIndex) => (
        <span
          key={runIndex}
          style={{
            direction: rtl ? 'rtl' : 'ltr',
            fontSize: run.scale === 1 ? undefined : `${run.scale}em`,
            position: 'relative',
            bottom: run.riseP ? `${run.riseP / (primitive.sizePt * run.scale)}em` : undefined,
            textDecoration: run.strikethrough ? 'line-through' : undefined,
            textDecorationColor: run.strikethrough ? primitive.color : undefined,
          }}
        >
          {run.text}
        </span>
      ))}
    </span>
  ));

  return (
    <div style={container} dir={primitive.rtl ? 'rtl' : 'ltr'} lang={arabic ? 'ar' : undefined}>
      {outlineShadow ? (
        // The filter wraps the lines alone so a text background casts no shadow.
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            alignItems,
            filter: outlineShadow,
          }}
        >
          {lines}
        </div>
      ) : (
        lines
      )}
    </div>
  );
}

/**
 * Every bar and module as one path, in px from the frame's corner. Separate
 * boxes are anti-aliased one by one, so an edge two of them share on a
 * fractional pixel would show a light seam.
 */
function modulesPath(primitive: ResolvedModulesPrimitive, scale: number) {
  const at = (value: number) => String(Math.round(value * 1000) / 1000);
  return primitive.rects
    .map((rect) => {
      const left = px(rect.xMm - primitive.frame.xMm, scale);
      const right = Math.max(left + 0.5, px(rect.xMm + rect.wMm - primitive.frame.xMm, scale));
      const top = at(px(rect.yMm - primitive.frame.yMm, scale));
      const bottom = at(px(rect.yMm + rect.hMm - primitive.frame.yMm, scale));
      return `M${at(left)} ${top}H${at(right)}V${bottom}H${at(left)}Z`;
    })
    .join('');
}

export function ModulesPrimitive({
  primitive,
  scale,
}: {
  primitive: ResolvedModulesPrimitive;
  scale: number;
}) {
  const caption = primitive.caption;
  return (
    <div
      style={{
        ...frameStyle(primitive, scale),
        background: primitive.background,
        opacity: primitive.opacity,
        pointerEvents: 'none',
      }}
    >
      {primitive.error ? (
        <div className="label-canvas__code-error">{primitive.error}</div>
      ) : (
        <>
          {primitive.rects.length > 0 ? (
            <svg
              width={px(primitive.frame.wMm, scale)}
              height={px(primitive.frame.hMm, scale)}
              style={{
                position: 'absolute',
                left: 0,
                top: 0,
                overflow: 'visible',
              }}
            >
              <path d={modulesPath(primitive, scale)} fill={primitive.color} />
            </svg>
          ) : null}
          {caption ? (
            <div
              style={{
                // Centred on the bars however wide the digits run, as the
                // exports centre them; a full-width box starts an overflow
                // at its left edge instead.
                position: 'absolute',
                left: '50%',
                transform: 'translateX(-50%)',
                top: px(caption.yMm - primitive.frame.yMm, scale),
                textAlign: 'center',
                fontFamily: getFont(caption.fontToken).cssStack,
                fontSize: caption.sizePt * (96 / 72) * scale,
                lineHeight: CAPTION_LINE_HEIGHT,
                color: primitive.color,
                letterSpacing: `${CAPTION_TRACKING_EM}em`,
                // One line, as the exports draw it, however long the value.
                whiteSpace: 'pre',
              }}
            >
              {caption.text}
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}

export function imageStyle(primitive: ResolvedImagePrimitive, scale: number): CSSProperties {
  const style = frameStyle(primitive, scale);
  const adjust = primitive.adjust;
  if (!adjust) return style;
  const flips: string[] = [];
  if (adjust.flipH) flips.push('scaleX(-1)');
  if (adjust.flipV) flips.push('scaleY(-1)');
  if (flips.length > 0) {
    style.transform = [style.transform, ...flips].filter(Boolean).join(' ');
    style.transformOrigin = 'center center';
  }
  style.filter = cssFilterFor(adjust);
  return style;
}

/** The mm dash lengths SVG and PDF export draw outlines and rules with. */
export function strokeDash(stroke: Stroke | undefined, scale: number): string | undefined {
  if (stroke?.dash === 'dashed') return `${px(1.5, scale)} ${px(1, scale)}`;
  if (stroke?.dash === 'dotted') return `${px(0.4, scale)} ${px(0.8, scale)}`;
  return undefined;
}

export function polygonPath(
  points: Array<{ xMm: number; yMm: number }>,
  frame: Frame,
  scale: number,
): string {
  return points
    .map(
      (point, index) =>
        `${index === 0 ? 'M' : 'L'}${px(point.xMm - frame.xMm, scale).toFixed(2)},${px(
          point.yMm - frame.yMm,
          scale,
        ).toFixed(2)}`,
    )
    .join(' ')
    .concat(' Z');
}

// The exports read "none" as no fill; backgroundColor rejects it, so a live
// change to "none" would keep the previous colour on the canvas.
export function cssFill(fill: string | undefined): string | undefined {
  return fill === 'none' ? 'transparent' : fill;
}
