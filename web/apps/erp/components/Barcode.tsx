import { useMemo, type CSSProperties } from 'react';
import {
  code128Bars,
  code128Modules,
  CODE128_QUIET,
  isCode128Encodable,
} from '@erp/kit/code128';

/**
 * A Code 128 barcode as SVG: one rect per bar on a white quiet zone, drawn
 * in black whatever the theme (it is read by a scanner, on paper or screen).
 */
export function Barcode({
  value,
  className,
  style,
  title,
  showText = false,
  height = 40,
}: {
  readonly value: string;
  readonly className?: string | undefined;
  readonly style?: CSSProperties | undefined;
  readonly title?: string | undefined;
  readonly showText?: boolean | undefined;
  readonly height?: number | undefined;
}) {
  const trimmed = value.trim();
  const drawn = useMemo(() => {
    if (!isCode128Encodable(trimmed)) return null;
    const modules = code128Modules(trimmed);
    return { width: modules.length + CODE128_QUIET * 2, bars: code128Bars(modules) };
  }, [trimmed]);
  if (!drawn) return null;
  const svg = (
    <svg
      viewBox={`0 0 ${drawn.width} ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={title ?? `Barcode ${trimmed}`}
      className={className}
      style={style}
      shapeRendering="crispEdges"
    >
      <rect width={drawn.width} height={height} fill="#fff" />
      {drawn.bars.map((bar) => (
        <rect
          key={bar.x}
          x={bar.x + CODE128_QUIET}
          width={bar.width}
          height={height}
          fill="#000"
        />
      ))}
    </svg>
  );
  if (!showText) return svg;
  return (
    <figure className="m-0 inline-flex flex-col items-center gap-1 rounded-[var(--radius)] border border-edge bg-white px-2.5 py-2 shadow-sm">
      {svg}
      <figcaption className="font-mono text-[12px] font-medium tracking-wider text-neutral-800 select-all">
        {trimmed}
      </figcaption>
    </figure>
  );
}
