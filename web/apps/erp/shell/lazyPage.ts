import { lazy, type ComponentType, type LazyExoticComponent } from 'react';
import type { ModulePage } from '@linearbits/sdk';

const lazyPages = new WeakMap<ModulePage, LazyExoticComponent<ComponentType>>();

/**
 * The page's lazy component, made once per page. React keeps a lazy
 * component's failed import for good, so a chunk that failed to load (a
 * dropped connection) is forgotten: the next render after the route's error
 * boundary resets imports it again instead of failing forever.
 */
export function lazyPage(page: ModulePage): LazyExoticComponent<ComponentType> {
  let component = lazyPages.get(page);
  if (!component) {
    const load = page.load;
    if (!load) {
      throw new Error(`Module page "${page.path}" cannot render without load()`);
    }
    component = lazy(() =>
      load().catch((error: unknown) => {
        if (lazyPages.get(page) === component) lazyPages.delete(page);
        throw error;
      }),
    );
    lazyPages.set(page, component);
  }
  return component;
}
