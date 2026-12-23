import { lazy, type ComponentType, type LazyExoticComponent } from 'react';
import type { ModulePage } from '@linearbits/sdk';

const LAZY_COMPONENT = Symbol('erp.lazyPage');

type CachedPage = ModulePage & { [LAZY_COMPONENT]?: LazyExoticComponent<ComponentType> };

/**
 * The page's lazy component, made once per page. React keeps a lazy
 * component's failed import for good, so a chunk that failed to load (a
 * dropped connection) is forgotten: the next render after the route's error
 * boundary resets imports it again instead of failing forever.
 */
export function lazyPage(page: ModulePage): LazyExoticComponent<ComponentType> {
  const cachedPage = page as CachedPage;
  let component = cachedPage[LAZY_COMPONENT];
  if (!component) {
    const load = page.load;
    if (!load) {
      throw new Error(`Module page "${page.path}" cannot render without load()`);
    }
    component = lazy(() =>
      load().catch((error: unknown) => {
        if (cachedPage[LAZY_COMPONENT] === component) delete cachedPage[LAZY_COMPONENT];
        throw error;
      }),
    );
    Object.defineProperty(cachedPage, LAZY_COMPONENT, {
      value: component,
      configurable: true,
      enumerable: false,
      writable: true,
    });
  }
  return component;
}
