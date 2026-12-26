import type { LabelTemplate } from '@linearbits/label-templates';
import type { CurrencyCode, LabelData, Mm, Product } from '../lib/types';
import { shiftMinorUnits } from '../lib/pricing';
import { stockExtras } from '../lib/refit';

/** The template's sample product, with its money re-expressed in `currency`. */
export function templateSampleProduct(
  template: LabelTemplate,
  currency: CurrencyCode,
): Omit<Product, 'id'> | null {
  if (!template.defaults) return null;
  return shiftMinorUnits({ ...template.defaults.product }, template.defaults.currency, currency);
}

/**
 * The product "Use this template" adds and binds: the sample of a template
 * that seeds one, and of any template with a sample when the project has no
 * products of its own, so the design opens as the gallery previewed it.
 */
export function templateSeedProduct(
  template: LabelTemplate,
  currency: CurrencyCode,
  projectProductCount: number,
): Omit<Product, 'id'> | null {
  if (!template.seedProduct && projectProductCount > 0) return null;
  return templateSampleProduct(template, currency);
}

export interface InstantiateOptions {
  template: LabelTemplate;
  themeId?: string | undefined;
  size: { widthMm: Mm; heightMm: Mm; sizeId: string | null };
  name?: string | undefined;
}

export function instantiateTemplate(options: InstantiateOptions): LabelData {
  const theme =
    options.template.themes.find((candidate) => candidate.id === options.themeId) ??
    options.template.themes[0];
  const built = options.template.build(
    { widthMm: options.size.widthMm, heightMm: options.size.heightMm },
    theme!,
  );
  return {
    name: options.name ?? options.template.name,
    templateId: `${options.template.id}:${theme!.id}`,
    size: options.size,
    productId: null,
    background: built.background,
    elements: built.elements,
    ...stockExtras(options.size.sizeId, built),
  };
}
