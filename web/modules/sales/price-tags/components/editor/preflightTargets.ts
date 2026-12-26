import type { LabelNodeShape, PriceField, Product } from '../../lib/types';
import type { PreflightTarget } from '../../lib/preflight';
import { designDisplayName } from '../canvas/canvasChrome';
import { elementDisplayName } from '../inspector/inspectorMath';

const PRICE_FIELD_NAMES: Record<PriceField, string> = {
  price: 'Price',
  oldPrice: 'Was price',
  unitPrice: 'Unit price',
  saveAmount: 'You save',
  pricePerPack: 'Price per pack',
  multiBuyPrice: 'Multi-buy deal',
  multiBuyUnit: 'Multi-buy unit price',
  priceExVat: 'Price before VAT',
  vatAmount: 'VAT amount',
};

export interface PreflightJump {
  target: PreflightTarget;
  /** Visible button text. */
  label: string;
  /** Spoken name, saying what the button opens. */
  description: string;
}

/**
 * Button copy for each target that still exists, so a design or product
 * removed since the report was built never offers a dead jump.
 */
export function preflightJumps(
  targets: readonly PreflightTarget[] | undefined,
  nodes: readonly LabelNodeShape[],
  products: Readonly<Record<string, Product>>,
): PreflightJump[] {
  return (targets ?? []).flatMap((target): PreflightJump[] => {
    if (target.kind === 'brand') {
      return [{ target, label: 'Brand kit', description: 'Open the Brand kit' }];
    }
    if (target.kind === 'product') {
      const product = products[target.productId];
      if (!product) return [];
      const name = product.name.trim() || 'Untitled product';
      return [
        {
          target,
          label: name,
          description: `Open product ${name}`,
        },
      ];
    }
    const node = nodes.find((candidate) => candidate.id === target.nodeId);
    if (!node) return [];
    const product = node.data.productId ? products[node.data.productId] : undefined;
    const designName = designDisplayName(node.data, product).trim() || 'Untitled design';
    const element = target.elementId
      ? node.data.elements.find((candidate) => candidate.id === target.elementId)
      : undefined;
    if (!element) {
      return [
        {
          target: { kind: 'design', nodeId: node.id },
          label: designName,
          description: `Select design ${designName}`,
        },
      ];
    }
    const elementName =
      element.type === 'price' && !element.name?.trim()
        ? PRICE_FIELD_NAMES[element.field]
        : elementDisplayName(element);
    return [
      {
        target,
        label: `${designName} · ${elementName}`,
        description: `Select ${elementName} on design ${designName}`,
      },
    ];
  });
}

export const PREFLIGHT_JUMP_LIMIT = 4;

export function splitJumps<T>(
  jumps: readonly T[],
  expanded: boolean,
  limit = PREFLIGHT_JUMP_LIMIT,
): { shown: T[]; hidden: number } {
  if (expanded || jumps.length <= limit) {
    return { shown: [...jumps], hidden: 0 };
  }
  return { shown: jumps.slice(0, limit), hidden: jumps.length - limit };
}
