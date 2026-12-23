import type { ComponentType, LazyExoticComponent } from 'react';
import type { ModulePage } from '@linearbits/sdk';
import { lazyOnce } from '@erp/components/lazyOnce';

/** The page's lazy component, made once per page. */
export function lazyPage(page: ModulePage): LazyExoticComponent<ComponentType> {
  const load = page.load;
  if (!load) {
    throw new Error(`Module page "${page.path}" cannot render without load()`);
  }
  return lazyOnce(page, load);
}
