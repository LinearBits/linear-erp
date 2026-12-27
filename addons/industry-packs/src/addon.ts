import { defineAddon } from '@linearbits/sdk/addon';
import { bundles } from './bundles.js';
import { packs } from './packs.js';
import type { Catalog } from './types.js';

export const version = '1.1.0';
export const catalog: Catalog = { version, packs, bundles };

export const addon = defineAddon({
  id: 'industry-packs',
  kind: 'industry-preset',
  targetModule: 'erp',
  version,
  title: 'ERP Industry Starter Packs',
  description:
    'Starter packs for retail, cafe/F&B, wholesale, e-commerce, and services setups with receipt templates and rules.',
  payload: catalog,
});

export default addon;
