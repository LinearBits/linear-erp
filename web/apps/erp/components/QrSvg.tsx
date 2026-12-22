import { useMemo } from 'react';
import QRCode from 'qrcode';

/**
 * Crisp inline SVG QR code powered by `qrcode` (already resolved by
 * `tsconfig.erp.json` and used in PriceTag Studio).
 */
export function QrSvg({
  value,
  size = 168,
  level = 'M',
  label,
}: {
  readonly value: string;
  readonly size?: number | undefined;
  readonly level?: 'L' | 'M' | 'Q' | 'H' | undefined;
  readonly label?: string | undefined;
}) {
  const path = useMemo(() => {
    if (!value) return null;
    try {
      const created = QRCode.create(value, { errorCorrectionLevel: level });
      const { size: n, data } = created.modules;
      const parts: string[] = [];
      for (let r = 0; r < n; r++) {
        let c = 0;
        while (c < n) {
          if (!data[r * n + c]) {
            c++;
            continue;
          }
          let end = c + 1;
          while (end < n && data[r * n + end]) end++;
          parts.push(`M${c},${r}h${end - c}v1h-${end - c}z`);
          c = end;
        }
      }
      return { modules: n, d: parts.join('') };
    } catch {
      return null;
    }
  }, [value, level]);

  if (!path) return null;
  const viewBox = `0 0 ${path.modules} ${path.modules}`;

  return (
    <svg
      role="img"
      aria-label={label ?? 'QR code'}
      width={size}
      height={size}
      viewBox={viewBox}
      shapeRendering="crispEdges"
      className="block"
    >
      <rect width={path.modules} height={path.modules} fill="#ffffff" />
      <path d={path.d} fill="#0a0a0a" />
    </svg>
  );
}
