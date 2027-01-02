import { code128SvgMarkup } from '@erp/kit/code128';

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

export function buildPosProductCardHtml(input: {
  readonly name: string;
  readonly sku: string;
  readonly barcode: string;
  readonly priceLabel: string;
  readonly unit: string;
  readonly description: string;
}): string {
  const code = input.barcode || input.sku;
  const barcodeSvg = code ? code128SvgMarkup(code, { height: 48, maxWidth: '280px' }) : '';
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>${escapeHtml(input.name)} · Product card</title>
<style>
  body { font-family: ui-sans-serif, system-ui, -apple-system, sans-serif; margin: 0; padding: 20px; background: #fff; color: #111; }
  .card { max-width: 340px; margin: 0 auto; border: 1px solid #d4d4d8; border-radius: 10px; padding: 18px; }
  h1 { margin: 0 0 4px; font-size: 17px; }
  .sku { margin: 0 0 12px; font-family: ui-monospace, monospace; font-size: 12px; color: #52525b; }
  .price { font-size: 24px; font-weight: 700; color: #059669; margin: 10px 0; font-variant-numeric: tabular-nums; }
  .desc { font-size: 12px; color: #52525b; margin: 0 0 14px; line-height: 1.45; }
  .code { border-top: 1px dashed #d4d4d8; padding-top: 12px; text-align: center; }
  .code-text { font-family: ui-monospace, monospace; font-size: 11px; letter-spacing: 0.08em; margin-top: 4px; color: #27272a; }
  @media print { body { padding: 0; } .card { border: 1px solid #ccc; } }
</style>
</head>
<body>
  <div class="card">
    <h1>${escapeHtml(input.name)}</h1>
    ${input.sku ? `<p class="sku">SKU: ${escapeHtml(input.sku)}</p>` : ''}
    <div class="price">${escapeHtml(input.priceLabel)}${input.unit ? `<span style="font-size:13px;font-weight:500;color:#71717a">/${escapeHtml(input.unit)}</span>` : ''}</div>
    ${input.description ? `<p class="desc">${escapeHtml(input.description)}</p>` : ''}
    ${barcodeSvg ? `<div class="code">${barcodeSvg}<div class="code-text">${escapeHtml(code)}</div></div>` : ''}
  </div>
</body>
</html>`;
}
