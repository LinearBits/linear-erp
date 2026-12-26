import { type CSSProperties, memo, useId, useMemo } from 'react';
import { ImagePlusIcon } from 'lucide-react';
import type { Frame, ResolvedLabel, ResolvedPrimitive } from '../../lib/types';
import { containsArabic } from '../../lib/fonts';
import { cssGradient, cssGradientOver, gradientVector } from '../../lib/gradient';
import { bleedArtworkFrame, hasBleed, NO_BLEED, type LabelBleed } from '../../lib/sheetMath';
import type { JSX } from 'react';
import {
  cssFill,
  dropShadowFilter,
  frameStyle,
  imageStyle,
  ModulesPrimitive,
  polygonPath,
  px,
  strokeDash,
  TextPrimitive,
} from './labelCanvasPrimitives';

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
            <ImagePlusIcon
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
