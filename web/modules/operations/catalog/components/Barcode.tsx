import { useMemo, type CSSProperties } from 'react';
import { code128Bars, code128Modules, CODE128_QUIET, isCode128Encodable } from '../lib/code128';

/**
 * A Code 128 barcode as SVG: one rect per bar on a white quiet zone, drawn
 * in black whatever the theme (it is read by a scanner, on paper).
 */
export function Barcode({
  value,
  className,
  style,
  title,
}: {
  readonly value: string;
  readonly className?: string | undefined;
  readonly style?: CSSProperties | undefined;
  readonly title?: string | undefined;
}) {
  const drawn = useMemo(() => {
    if (!isCode128Encodable(value)) return null;
    const modules = code128Modules(value);
    return { width: modules.length + CODE128_QUIET * 2, bars: code128Bars(modules) };
  }, [value]);
  if (!drawn) return null;
  return (
    <svg
      viewBox={`0 0 ${drawn.width} 40`}
      preserveAspectRatio="none"
      role="img"
      aria-label={title ?? `Barcode ${value}`}
      className={className}
      style={style}
      shapeRendering="crispEdges"
    >
      <rect width={drawn.width} height="40" fill="#fff" />
      {drawn.bars.map((bar) => (
        <rect key={bar.x} x={bar.x + CODE128_QUIET} width={bar.width} height="40" fill="#000" />
      ))}
    </svg>
  );
}
