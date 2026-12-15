import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { formatMoney } from '@erp/kit/format';
import { labelCode, type LabelItem, type LabelPreset } from '../lib/labels';
import { Barcode } from './Barcode';

const MM = 96 / 25.4;

export interface FaceOptions {
  readonly showPrice: boolean;
  readonly showSku: boolean;
  readonly currency: string | undefined;
}

/** One label as printed: name, variant, price, barcode with its digits. */
function LabelFace({
  item,
  preset,
  options,
}: {
  readonly item: LabelItem;
  readonly preset: LabelPreset;
  readonly options: FaceOptions;
}) {
  const scale = Math.min(1.4, Math.max(0.55, preset.height / 38));
  const code = labelCode(item);
  const pt = (size: number) => `${(size * scale).toFixed(2)}pt`;
  const clamp = (lines: number): CSSProperties => ({
    display: '-webkit-box',
    WebkitLineClamp: lines,
    WebkitBoxOrient: 'vertical',
    overflow: 'hidden',
  });
  return (
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        height: '100%',
        padding: `${(1.6 * scale).toFixed(2)}mm`,
        boxSizing: 'border-box',
        overflow: 'hidden',
        color: '#000',
        fontFamily: 'system-ui, -apple-system, "Segoe UI", sans-serif',
      }}
    >
      <div style={{ display: 'flex', alignItems: 'flex-start', gap: '1mm' }}>
        <div style={{ flex: 1, minWidth: 0 }}>
          <div
            style={{
              fontSize: pt(8.5),
              fontWeight: 600,
              lineHeight: 1.15,
              ...clamp(preset.height < 25 ? 1 : 2),
            }}
          >
            {item.name}
          </div>
          {item.variantName && (
            <div style={{ fontSize: pt(7), lineHeight: 1.2, ...clamp(1) }}>{item.variantName}</div>
          )}
        </div>
        {options.showPrice && (
          <div style={{ fontSize: pt(11), fontWeight: 700, whiteSpace: 'nowrap', lineHeight: 1.1 }}>
            {formatMoney(item.price, options.currency)}
          </div>
        )}
      </div>
      <div style={{ marginTop: 'auto' }}>
        {code ? (
          <>
            <Barcode
              value={code}
              className="block w-full"
              title={`Barcode ${code}`}
              style={{ height: `${(preset.height * 0.34).toFixed(2)}mm` }}
            />
            <div
              style={{
                fontSize: pt(6.5),
                fontFamily: 'ui-monospace, "SF Mono", Menlo, monospace',
                textAlign: 'center',
                letterSpacing: '0.04em',
                lineHeight: 1.2,
              }}
            >
              {code}
            </div>
          </>
        ) : null}
        {options.showSku && item.sku && item.sku !== code && (
          <div style={{ fontSize: pt(6.5), lineHeight: 1.2, ...clamp(1) }}>{`SKU ${item.sku}`}</div>
        )}
      </div>
    </div>
  );
}

/** A sheet at its real size in millimetres; `outline` dashes the cells (preview only). */
export function LabelSheet({
  cells,
  preset,
  options,
  outline = false,
}: {
  readonly cells: readonly (LabelItem | null)[];
  readonly preset: LabelPreset;
  readonly options: FaceOptions;
  readonly outline?: boolean;
}) {
  return (
    <div
      className="erp-label-sheet"
      style={{
        position: 'relative',
        width: `${preset.pageWidth}mm`,
        height: `${preset.pageHeight}mm`,
        background: '#fff',
        overflow: 'hidden',
      }}
    >
      {cells.map((cell, i) => {
        const col = i % preset.columns;
        const row = Math.floor(i / preset.columns);
        return (
          <div
            key={i}
            style={{
              position: 'absolute',
              left: `${preset.marginLeft + col * (preset.width + preset.gapX)}mm`,
              top: `${preset.marginTop + row * (preset.height + preset.gapY)}mm`,
              width: `${preset.width}mm`,
              height: `${preset.height}mm`,
              outline: outline ? '1px dashed #c8c8c8' : undefined,
              outlineOffset: '-1px',
              borderRadius: outline ? '1.5mm' : undefined,
            }}
          >
            {cell && <LabelFace item={cell} preset={preset} options={options} />}
          </div>
        );
      })}
    </div>
  );
}

/** The sheet scaled to fit its panel. */
export function ScaledPreview({
  preset,
  children,
}: {
  readonly preset: LabelPreset;
  readonly children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(([entry]) => setWidth(entry?.contentRect.width ?? 0));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  const px = preset.pageWidth * MM;
  const scale = width > 0 ? Math.min(3, width / px) : 0.5;
  return (
    <div ref={ref} className="w-full">
      <div
        className="relative mx-auto overflow-hidden rounded-sm shadow-sm ring-1 ring-edge2"
        style={{ width: px * scale, height: preset.pageHeight * MM * scale }}
      >
        <div
          style={{
            position: 'absolute',
            top: 0,
            left: 0,
            transform: `scale(${scale})`,
            transformOrigin: 'top left',
            width: px,
          }}
        >
          {children}
        </div>
      </div>
    </div>
  );
}

/** Print only the label sheets, at the stock's page size with no margins. */
export const printCss = (preset: LabelPreset) => `
@media screen { .erp-label-print { display: none !important; } }
@media print {
  @page { size: ${preset.pageWidth}mm ${preset.pageHeight}mm; margin: 0; }
  html, body { height: auto !important; overflow: visible !important; background: #fff !important; }
  body > *:not(.erp-label-print) { display: none !important; }
  .erp-label-print { display: block !important; }
  .erp-label-print .erp-label-sheet { break-after: page; page-break-after: always; }
  .erp-label-print .erp-label-sheet:last-child { break-after: auto; page-break-after: auto; }
}`;
