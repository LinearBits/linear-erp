import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';

export interface VariantAxis {
  readonly name: string;
  readonly values: readonly string[];
}

export interface VariantOptionMap {
  readonly variantId: string;
  readonly variant: ErpRecord;
  readonly attrs: Readonly<Record<string, string>>;
}

export interface VariantMatrix {
  readonly axes: readonly VariantAxis[];
  readonly entries: readonly VariantOptionMap[];
}

function normalizeString(value: unknown): string {
  return typeof value === 'string' ? value.trim() : typeof value === 'number' ? String(value) : '';
}

function readStructuredAttributes(variant: ErpRecord): Record<string, string> | null {
  for (const key of ['attributes', 'option_values', 'options'] as const) {
    const raw = variant[key];
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) continue;
    const out: Record<string, string> = {};
    for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
      const label = k.trim();
      const val = normalizeString(v);
      if (label && val) out[label] = val;
    }
    if (Object.keys(out).length > 0) return out;
  }
  return null;
}

/**
 * Strips a leading product prefix from a variant label (e.g. "Suit 6013 - Black / M" → "Black / M")
 * and splits slash/bullet/pipe delimited segments into positional option axes.
 */
function parseLabelAxes(productLabel: string, variantLabel: string): string[] {
  let clean = variantLabel.trim();
  const base = productLabel.trim();
  if (base && clean.toLocaleLowerCase().startsWith(base.toLocaleLowerCase())) {
    clean = clean
      .slice(base.length)
      .replace(/^[\s\-–—:·/|]+/, '')
      .trim();
  }
  if (!clean) return [];
  const parts = clean
    .split(/\s*(?:\/|·|\||,)\s*|\s+[-–—]\s+/)
    .map((p) => p.trim())
    .filter(Boolean);
  return parts;
}

function inferAxisLabel(values: readonly string[], index: number): string {
  const sizes = new Set(['xxs', 'xs', 's', 'm', 'l', 'xl', 'xxl', '2xl', '3xl', '4xl']);
  const numericCount = values.filter((v) => /^\d+(\.\d+)?$/.test(v)).length;
  const sizeCount = values.filter((v) => sizes.has(v.toLowerCase())).length;
  if (sizeCount >= Math.max(2, Math.ceil(values.length / 2))) return 'Size';
  if (numericCount === values.length && values.length >= 2) return 'Size';
  return index === 0 ? 'Option 1' : `Option ${index + 1}`;
}

/**
 * Detects structured option axes (e.g. Color × Size) from a product's variants.
 * Returns null when variants are better shown as a flat searchable card grid
 * (fewer than 2 variants, single axis with unique labels only, or inconsistent structure).
 */
export function buildVariantMatrix(
  product: ErpRecord,
  variants: readonly ErpRecord[],
): VariantMatrix | null {
  if (variants.length < 2) return null;
  const productLabel = pickRecordLabel(product);

  // 1. Prefer explicit structured attribute maps if every variant carries them.
  const structured = variants.map((v) => ({
    variantId: String(v.id ?? ''),
    variant: v,
    attrs: readStructuredAttributes(v),
  }));
  if (structured.every((row) => row.attrs !== null)) {
    const axisNames = [...new Set(structured.flatMap((row) => Object.keys(row.attrs!)))].slice(
      0,
      3,
    );
    const axes: VariantAxis[] = axisNames
      .map((name) => ({
        name,
        values: [...new Set(structured.map((row) => row.attrs![name] ?? '').filter(Boolean))],
      }))
      .filter((axis) => axis.values.length >= 2);
    if (axes.length >= 1) {
      return {
        axes,
        entries: structured.map((row) => ({
          variantId: row.variantId,
          variant: row.variant,
          attrs: row.attrs!,
        })),
      };
    }
  }

  // 2. Fallback: parse consistent multi-part labels like "Black / 4", "Black / 5".
  const parsed = variants.map((v) => ({
    variantId: String(v.id ?? ''),
    variant: v,
    parts: parseLabelAxes(productLabel, pickRecordLabel(v)),
  }));
  const expectedLen = parsed[0]?.parts.length ?? 0;
  if (expectedLen < 2 || expectedLen > 3) return null;
  if (!parsed.every((row) => row.parts.length === expectedLen)) return null;

  const axisColumns = Array.from({ length: expectedLen }, (_, col) => {
    const values = [...new Set(parsed.map((row) => row.parts[col] ?? '').filter(Boolean))];
    return { name: inferAxisLabel(values, col), values };
  });
  const activeAxes = axisColumns.filter((a) => a.values.length >= 1);
  if (!activeAxes.some((a) => a.values.length >= 2)) return null;

  const entries: VariantOptionMap[] = parsed.map((row) => {
    const attrs: Record<string, string> = {};
    axisColumns.forEach((axis, col) => {
      attrs[axis.name] = row.parts[col] ?? '';
    });
    return { variantId: row.variantId, variant: row.variant, attrs };
  });
  return { axes: activeAxes, entries };
}

export function variantDeltaText(
  variantPrice: number | null,
  basePrice: number | null,
  format: (n: number) => string,
): string {
  if (variantPrice === null || basePrice === null) return '';
  const delta = Math.round((variantPrice - basePrice) * 100) / 100;
  if (delta === 0) return '';
  return delta > 0 ? `+${format(delta)}` : `−${format(Math.abs(delta))}`;
}
