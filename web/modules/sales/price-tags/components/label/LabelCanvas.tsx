import { type CSSProperties, memo, useId, useMemo } from 'react';
import { ImagePlus } from 'lucide-react';
import type {
  DropShadow,
  Frame,
  ResolvedImagePrimitive,
  ResolvedLabel,
  ResolvedModulesPrimitive,
  ResolvedPrimitive,
  ResolvedTextPrimitive,
  Stroke,
} from '../../types';
import { containsArabic, getFont } from '../../lib/fonts';
import { cssGradient, cssGradientOver, gradientVector } from '../../lib/gradient';
import { cssFilterFor } from '../../lib/imageAdjust';
import { visualRuns } from '../../lib/runOrder';
import { bleedArtworkFrame, hasBleed, NO_BLEED, type LabelBleed } from '../../lib/sheetMath';
import { CAPTION_LINE_HEIGHT, CAPTION_TRACKING_EM } from '../../lib/textLayout';
import { MM_TO_PX } from '../../lib/units';
import type { JSX } from 'react';

interface LabelCanvasProps {
  resolved: ResolvedLabel;
  /** Extra scale on top of the fixed 96dpi mm scale (template thumbnails). */
  scale?: number | undefined;
  className?: string | undefined;
  showGuides?: boolean | undefined;
  showImagePlaceholders?: boolean | undefined;
  /**
   * The red box a barcode or QR code shows when its value is empty or can't
   * be encoded. Export previews leave it out, as every export does.
   */
  showCodeErrors?: boolean | undefined;
  /**
   * Sheet preview only: carry the background and artwork past the trim by
   * this much, as the sheet PDF prints them into its bleed.
   */
  bleed?: LabelBleed | undefined;
}

const px = (mm: number, scale: number) => mm * MM_TO_PX * scale;

function shadowCss(shadow: DropShadow | undefined, scale: number): string | undefined {
  if (!shadow) return undefined;
  return (
    `${px(shadow.dxMm, scale)}px ${px(shadow.dyMm, scale)}px ` +
    `${px(Math.max(0, shadow.blurMm), scale)}px ${shadow.color}`
  );
}

function dropShadowFilter(shadow: DropShadow | undefined, scale: number): string | undefined {
  const value = shadowCss(shadow, scale);
  return value ? `drop-shadow(${value})` : undefined;
}

function frameStyle(primitive: { frame: Frame }, scale: number): CSSProperties {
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

function TextPrimitive({ primitive, scale }: { primitive: ResolvedTextPrimitive; scale: number }) {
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

function ModulesPrimitive({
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

function imageStyle(primitive: ResolvedImagePrimitive, scale: number): CSSProperties {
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
function strokeDash(stroke: Stroke | undefined, scale: number): string | undefined {
  if (stroke?.dash === 'dashed') return `${px(1.5, scale)} ${px(1, scale)}`;
  if (stroke?.dash === 'dotted') return `${px(0.4, scale)} ${px(0.8, scale)}`;
  return undefined;
}

function polygonPath(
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
function cssFill(fill: string | undefined): string | undefined {
  return fill === 'none' ? 'transparent' : fill;
}

function Primitive({
  primitive,
  scale,
  arabicImagePlaceholder,
  gradientFrame,
}: {
  primitive: ResolvedPrimitive;
  scale: number;
  arabicImagePlaceholder: boolean;
  /** Where a shape's gradient is laid out, when it is drawn past that frame. */
  gradientFrame?: Frame | undefined;
}) {
  const gradientId = `pt-grad-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`;
  switch (primitive.kind) {
    case 'text':
      return <TextPrimitive primitive={primitive} scale={scale} />;
    case 'rect':
    case 'ellipse':
    case 'polygon': {
      const { frame } = primitive;
      const axis = primitive.gradient
        ? gradientVector(primitive.gradient, gradientFrame ?? frame)
        : null;
      const width = px(frame.wMm, scale);
      const height = px(frame.hMm, scale);
      const paint = {
        fill: primitive.gradient ? `url(#${gradientId})` : (primitive.fill ?? 'none'),
        stroke: primitive.stroke?.color,
        strokeWidth: primitive.stroke
          ? Math.max(0.5, px(primitive.stroke.widthMm, scale))
          : undefined,
        strokeDasharray: strokeDash(primitive.stroke, scale),
      };
      // SVG strokes centre on the outline and dash in mm, as every export does;
      // a CSS border would sit inside the frame with the browser's own dashes.
      let shape;
      if (primitive.kind === 'rect') {
        const radius = Math.max(0, Math.min(primitive.radiusMm, frame.wMm / 2, frame.hMm / 2));
        shape = (
          <rect
            x={0}
            y={0}
            width={width}
            height={height}
            rx={radius > 0.01 ? px(radius, scale) : undefined}
            {...paint}
          />
        );
      } else if (primitive.kind === 'ellipse') {
        shape = (
          <ellipse cx={width / 2} cy={height / 2} rx={width / 2} ry={height / 2} {...paint} />
        );
      } else {
        shape = <path d={polygonPath(primitive.points, frame, scale)} {...paint} />;
      }
      return (
        <svg
          style={{
            ...frameStyle(primitive, scale),
            overflow: 'visible',
            pointerEvents: 'none',
            filter: dropShadowFilter(primitive.shadow, scale),
            // The shape fades as one group after its shadow is cast, so the
            // shadow stays hidden behind the fill, as every export draws it.
            opacity: primitive.opacity,
          }}
        >
          {primitive.gradient && axis ? (
            <defs>
              <linearGradient
                id={gradientId}
                gradientUnits="userSpaceOnUse"
                x1={px(axis.x1 - frame.xMm, scale)}
                y1={px(axis.y1 - frame.yMm, scale)}
                x2={px(axis.x2 - frame.xMm, scale)}
                y2={px(axis.y2 - frame.yMm, scale)}
              >
                <stop offset="0" stopColor={primitive.gradient.from} />
                <stop offset="1" stopColor={primitive.gradient.to} />
              </linearGradient>
            </defs>
          ) : null}
          {shape}
        </svg>
      );
    }
    case 'line': {
      const minX = Math.min(primitive.x1Mm, primitive.x2Mm);
      const minY = Math.min(primitive.y1Mm, primitive.y2Mm);
      const rotationDeg = primitive.frame.rotationDeg;
      // The box clamps its degenerate axis to 1px, so the pivot is spelled out
      // rather than left to `center center`, which would drift half a pixel.
      const originX = px((primitive.x1Mm + primitive.x2Mm) / 2 - minX, scale);
      const originY = px((primitive.y1Mm + primitive.y2Mm) / 2 - minY, scale);
      return (
        <svg
          style={{
            position: 'absolute',
            left: px(minX, scale),
            top: px(minY, scale),
            width: Math.max(1, px(Math.abs(primitive.x2Mm - primitive.x1Mm), scale)),
            height: Math.max(1, px(Math.abs(primitive.y2Mm - primitive.y1Mm), scale)),
            overflow: 'visible',
            pointerEvents: 'none',
            ...(rotationDeg
              ? {
                  transform: `rotate(${rotationDeg}deg)`,
                  transformOrigin: `${originX}px ${originY}px`,
                }
              : {}),
          }}
        >
          <line
            x1={px(primitive.x1Mm - minX, scale)}
            y1={px(primitive.y1Mm - minY, scale)}
            x2={px(primitive.x2Mm - minX, scale)}
            y2={px(primitive.y2Mm - minY, scale)}
            stroke={primitive.stroke.color}
            strokeWidth={Math.max(0.5, px(primitive.stroke.widthMm, scale))}
            strokeDasharray={strokeDash(primitive.stroke, scale)}
            opacity={primitive.opacity}
          />
        </svg>
      );
    }
    case 'image':
      if (primitive.src === '') {
        return (
          <div
            className="label-canvas__image-placeholder"
            style={{
              ...frameStyle(primitive, scale),
              borderRadius: px(primitive.radiusMm, scale),
              opacity: primitive.opacity,
              direction: arabicImagePlaceholder ? 'rtl' : 'ltr',
              fontFamily: arabicImagePlaceholder ? 'Cairo, var(--pt-font-ui)' : undefined,
            }}
            lang={arabicImagePlaceholder ? 'ar' : undefined}
          >
            <ImagePlus
              size={Math.max(
                12,
                Math.min(30, px(Math.min(primitive.frame.wMm, primitive.frame.hMm) * 0.13, scale)),
              )}
              strokeWidth={1.7}
            />
            <strong>{arabicImagePlaceholder ? 'أضف صورة المنتج' : 'Drop product photo'}</strong>
            <span>
              {arabicImagePlaceholder
                ? 'أو ارفعها من لوحة الإنشاء'
                : 'or upload from the Create panel'}
            </span>
          </div>
        );
      }
      return (
        <img
          src={primitive.src}
          alt=""
          draggable={false}
          style={{
            ...imageStyle(primitive, scale),
            objectFit: primitive.fit === 'fill' ? 'fill' : primitive.fit,
            borderRadius: px(primitive.radiusMm, scale),
            opacity: primitive.opacity,
            pointerEvents: 'none',
          }}
        />
      );
    case 'modules':
      return <ModulesPrimitive primitive={primitive} scale={scale} />;
    default:
      return null;
  }
}

export const LabelCanvas = memo(function LabelCanvas({
  resolved,
  scale = 1,
  className,
  showGuides = false,
  showImagePlaceholders = true,
  showCodeErrors = true,
  bleed = NO_BLEED,
}: LabelCanvasProps) {
  const { background } = resolved;
  const ghostIds = useMemo(() => new Set(resolved.ruleHiddenIds), [resolved.ruleHiddenIds]);
  const arabicImagePlaceholder = resolved.primitives.some(
    (primitive) =>
      primitive.kind === 'text' &&
      primitive.lines.some((line) => line.runs.some((run) => containsArabic(run.text))),
  );
  const bled = hasBleed(bleed);
  const paint: CSSProperties = {
    backgroundColor: cssFill(background.fill),
    backgroundImage: background.gradient ? cssGradient(background.gradient) : undefined,
  };
  const style: CSSProperties = {
    position: 'relative',
    width: px(resolved.widthMm, scale),
    height: px(resolved.heightMm, scale),
    ...(bled ? {} : paint),
    borderRadius: background.radiusMm ? px(background.radiusMm, scale) : undefined,
    overflow: 'hidden',
  };
  let bleedLayer: JSX.Element | null = null;
  if (bled) {
    // One background under the trim and the bleed alike, so no seam shows
    // where they meet; the artwork is clipped at the bleed's edge instead.
    const box = {
      xMm: -bleed.left,
      yMm: -bleed.top,
      wMm: resolved.widthMm + bleed.left + bleed.right,
      hMm: resolved.heightMm + bleed.top + bleed.bottom,
    };
    style.overflow = 'visible';
    style.clipPath =
      `inset(${-px(bleed.top, scale)}px ${-px(bleed.right, scale)}px ` +
      `${-px(bleed.bottom, scale)}px ${-px(bleed.left, scale)}px)`;
    bleedLayer = (
      <div
        aria-hidden="true"
        className="label-canvas__bleed"
        style={{
          position: 'absolute',
          left: px(box.xMm, scale),
          top: px(box.yMm, scale),
          width: px(box.wMm, scale),
          height: px(box.hMm, scale),
          ...paint,
          backgroundImage: background.gradient
            ? cssGradientOver(
                background.gradient,
                {
                  xMm: 0,
                  yMm: 0,
                  wMm: resolved.widthMm,
                  hMm: resolved.heightMm,
                },
                box,
              )
            : undefined,
          pointerEvents: 'none',
        }}
      />
    );
  }

  return (
    <div className={className ? `label-canvas ${className}` : 'label-canvas'} style={style}>
      {bleedLayer}
      {background.borderColor ? (
        // The exports stroke the border centred on the label edge, under the
        // artwork, so only its inner half shows. An inset shadow keeps that
        // half's fractional width, which a CSS border would snap to whole pixels.
        <div
          aria-hidden="true"
          style={{
            position: 'absolute',
            inset: 0,
            borderRadius: 'inherit',
            boxShadow: `inset 0 0 0 ${px(Math.max(0.05, background.borderWidthMm ?? 0.3), scale) / 2}px ${background.borderColor}`,
            pointerEvents: 'none',
          }}
        />
      ) : null}
      {resolved.primitives.map((primitive, index) => {
        if (primitive.kind === 'image' && primitive.src === '' && !showImagePlaceholders)
          return null;
        if (primitive.kind === 'modules' && primitive.error && !showCodeErrors) return null;
        // Full-bleed bands carry on into the sheet bleed, as the PDF prints them.
        const grown = bled ? bleedArtworkFrame(primitive, resolved, bleed) : null;
        const drawn = (
          <Primitive
            key={`${primitive.elementId}-${index}`}
            primitive={grown ? { ...primitive, frame: grown } : primitive}
            gradientFrame={grown ? primitive.frame : undefined}
            scale={scale}
            arabicImagePlaceholder={arabicImagePlaceholder}
          />
        );
        return ghostIds.has(primitive.elementId) ? (
          <div
            key={`${primitive.elementId}-${index}`}
            className="label-canvas__ghost"
            data-rule-hidden={primitive.elementId}
          >
            {drawn}
          </div>
        ) : (
          drawn
        );
      })}
      {resolved.punchHole ? (
        <div
          className="label-canvas__punch"
          style={{
            position: 'absolute',
            width: px(resolved.punchHole.diameterMm, scale),
            height: px(resolved.punchHole.diameterMm, scale),
            top: px(resolved.punchHole.offsetMm - resolved.punchHole.diameterMm / 2, scale),
            left:
              resolved.punchHole.align === 'left'
                ? px(4, scale)
                : resolved.punchHole.align === 'right'
                  ? undefined
                  : `calc(50% - ${px(resolved.punchHole.diameterMm / 2, scale)}px)`,
            right: resolved.punchHole.align === 'right' ? px(4, scale) : undefined,
            borderRadius: '50%',
            border: '1px dashed rgba(17, 20, 24, 0.45)',
            background: 'rgba(255,255,255,0.7)',
            pointerEvents: 'none',
          }}
        />
      ) : null}
      {resolved.foldLine ? (
        <div
          style={{
            position: 'absolute',
            left: '50%',
            top: 0,
            bottom: 0,
            borderLeft: '1px dashed rgba(17, 20, 24, 0.35)',
            pointerEvents: 'none',
          }}
        />
      ) : null}
      {showGuides ? <div className="label-canvas__guides" /> : null}
    </div>
  );
});
