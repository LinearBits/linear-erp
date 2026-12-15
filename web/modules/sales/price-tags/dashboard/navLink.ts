import type { MouseEvent } from 'react';
import { navigateTo, routeHref, type AppPage } from '../components/app/appNavigation';
import { isPlainLeftClick } from './dashboardData';

/** Real hrefs keep middle-click and "open in new tab" working. */
export function appLink(
  page: AppPage,
  search = '',
): { href: string; onClick(event: MouseEvent<HTMLAnchorElement>): void } {
  return {
    href: routeHref(page, search),
    onClick(event) {
      if (!isPlainLeftClick(event)) return;
      event.preventDefault();
      navigateTo(page, search);
    },
  };
}
