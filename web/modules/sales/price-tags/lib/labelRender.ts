import type {
  LabelData,
  LabelElement,
  Product,
  ProjectSettings,
  ResolvedLabel,
  ResolvedPrimitive,
} from '../types';
import { elementDisplayName, shortName } from './elementNames';
import { chargedPrice, isMarkedDown } from './pricing';
import { defaultMeasurer, type TextMeasurer } from './textMeasure';
import { isRuleHidden } from './visibility';
import { resolveBarcodeElement, resolveQrElement } from './render/codeRender';
import { resolvePriceElement } from './render/priceRender';
import {
  resolveImageElement,
  resolveLineElement,
  resolveShapeElement,
} from './render/shapeGeometry';
import { resolveTextElement, type ResolveContext } from './render/textPrimitives';

export { codeSourceValue } from './codeSource';
export { drawnTextLayout, elementPrintedText } from './render/priceRender';
export { shapeOutlinePoints } from './render/shapeGeometry';
export { barcodeCaptionSize, MIN_CAPTION_PT } from './render/codeRender';

export interface RenderOptions {
  settings: ProjectSettings;
  measurer?: TextMeasurer | undefined;
  /** Substitute sample values for tokens that resolve empty (template gallery). */
  preview?: boolean | undefined;
  /**
   * Editor canvas only: still resolve elements a showWhen rule hides so they
   * can be ghosted. Exports never set this.
   */
  keepRuleHidden?: boolean | undefined;
  /** The day date tokens are resolved for; defaults to now. */
  today?: Date | undefined;
}

/** Ink for the editor's stand-in box; the ghost layer fades both to a wash. */
const GHOST_OUTLINE = '#6c7789';
const GHOST_FILL = '#aeb8c6';

/**
 * A rule-hidden element often prints nothing for the bound product — an empty
 * was price, a date the product lacks — and would leave the canvas with no
 * ghost to see or grab. This washed, dashed box stands in for it in edit mode
 * only: exports never ask to keep rule-hidden elements.
 */
function ghostPlaceholder(element: LabelElement): ResolvedPrimitive {
  return {
    kind: 'rect',
    elementId: element.id,
    frame: element.frame,
    radiusMm: 0.6,
    opacity: 1,
    fill: GHOST_FILL,
    stroke: { color: GHOST_OUTLINE, widthMm: 0.25, dash: 'dashed' },
  };
}

function resolveElement(
  element: LabelElement,
  ctx: ResolveContext,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  if (element.hidden) return [];
  switch (element.type) {
    case 'text':
      return resolveTextElement(element, ctx, measurer);
    case 'price':
      return resolvePriceElement(element, ctx, measurer);
    case 'shape':
      return resolveShapeElement(element);
    case 'line':
      return resolveLineElement(element);
    case 'image':
      return resolveImageElement(element, ctx.product);
    case 'barcode':
      return resolveBarcodeElement(element, ctx.product, ctx.preview, measurer);
    case 'qrcode':
      return resolveQrElement(element, ctx.product, ctx.preview);
    default:
      return [];
  }
}

export function resolveLabel(
  label: LabelData,
  product: Product | null,
  options: RenderOptions,
): ResolvedLabel {
  const measurer = options.measurer ?? defaultMeasurer();
  const ctx: ResolveContext = {
    product,
    settings: options.settings,
    preview: options.preview ?? false,
    today: options.today,
  };
  const primitives: ResolvedPrimitive[] = [];
  const warnings: string[] = [];
  const ruleHiddenIds: string[] = [];

  for (const element of label.elements) {
    const ruleHidden = isRuleHidden(element, product, options.settings, ctx.preview);
    if (ruleHidden) {
      ruleHiddenIds.push(element.id);
      if (!options.keepRuleHidden) continue;
    }
    const resolved = resolveElement(element, ctx, measurer);
    if (ruleHidden && resolved.length === 0 && !element.hidden) {
      primitives.push(ghostPlaceholder(element));
      continue;
    }
    for (const primitive of resolved) {
      if (primitive.kind === 'modules' && primitive.error && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: ${primitive.error}`);
      }
      if (primitive.kind === 'modules' && primitive.captionHidden && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: Digits don’t fit under the barcode`);
      }
      if (primitive.kind === 'text' && primitive.overflow && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: Text doesn’t fit its box`);
      }
      primitives.push(primitive);
    }
  }

  if (
    product &&
    product.oldPrice !== undefined &&
    !isMarkedDown(product.oldPrice, chargedPrice(product, options.settings))
  ) {
    warnings.push(
      `${shortName(product.name) || 'Untitled product'}: the was price is not higher than the price.`,
    );
  }

  return {
    widthMm: label.size.widthMm,
    heightMm: label.size.heightMm,
    background: label.background,
    primitives,
    punchHole: label.punchHole,
    foldLine: label.foldLine,
    warnings,
    ...(ruleHiddenIds.length > 0 ? { ruleHiddenIds } : {}),
  };
}
