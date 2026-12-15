import { defineAddon } from '@linearbits/sdk/addon';
import { ALL_TEMPLATES, LABEL_CATEGORIES, LABEL_TEMPLATES, TEMPLATE_CATEGORIES } from './catalog.js';
import { STOCK_SIZES, defaultSize } from './stock.js';

export const addon = defineAddon({
  id: 'label-templates',
  kind: 'templates',
  targetModule: 'price-tags',
  version: '1.1.1',
  title: 'PriceTag & Retail Label Templates',
  description: 'Built-in label, price tag, shelf strip, promo sign, and retail ad templates.',
  payload: {
    templates: ALL_TEMPLATES,
    labelTemplates: LABEL_TEMPLATES,
    categories: TEMPLATE_CATEGORIES,
    labelCategories: LABEL_CATEGORIES,
    stockSizes: STOCK_SIZES,
    defaultSize,
  },
});

export default addon;
