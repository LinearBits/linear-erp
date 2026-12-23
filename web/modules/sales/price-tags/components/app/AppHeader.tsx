import { createContext, useContext } from 'react';
import type { JSX, MouseEvent, ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { PlusIcon } from 'lucide-react';
import { isPlainClick, navigateTo, routeHref } from './appNavigation';
import type { AppPage } from './appNavigation';
import { tooltipProps } from './useTooltip';
import './appHeader.css';

/**
 * Where a page's header actions render: the ERP page header's action slot,
 * or null while that slot mounts. Undefined outside a studio frame (tests),
 * where the actions render in place.
 */
export const HeaderSlotContext = createContext<HTMLElement | null | undefined>(undefined);

export function BrandMark({
  size = 28,
  className,
}: {
  size?: number | undefined;
  className?: string | undefined;
}): JSX.Element {
  return (
    <svg
      className={className ? `brand-mark ${className}` : 'brand-mark'}
      width={size}
      height={size}
      viewBox="0 0 64 64"
      aria-hidden="true"
      focusable="false"
    >
      <rect className="brand-mark__bg" width="64" height="64" rx="14" />
      <g transform="rotate(45 32 32)">
        <rect className="brand-mark__tag" x="14" y="22" width="36" height="20" rx="4" />
        <circle className="brand-mark__ink" cx="21" cy="32" r="3" />
        <rect className="brand-mark__ink" x="28" y="28" width="16" height="3" rx="1.5" />
        <rect className="brand-mark__soft" x="28" y="34" width="10" height="3" rx="1.5" />
      </g>
    </svg>
  );
}

function follow(page: AppPage, search?: string) {
  return (event: MouseEvent<HTMLAnchorElement>) => {
    if (!isPlainClick(event)) return;
    event.preventDefault();
    navigateTo(page, search);
  };
}

/**
 * A page's header actions and the "New design" call to action. The ERP rail
 * is the studio's navigation, so these render into the ERP page header.
 */
export function AppHeader({
  actions,
}: {
  current: AppPage;
  actions?: ReactNode | undefined;
}): JSX.Element | null {
  const slot = useContext(HeaderSlotContext);
  const content = (
    <div className="app-header__actions">
      {actions}
      <a
        href={routeHref('templates')}
        className="button button--primary app-header__cta"
        {...tooltipProps('New design — start from a template')}
        onClick={follow('templates')}
      >
        <PlusIcon size={16} aria-hidden="true" />
        <span className="app-header__cta-label">New design</span>
      </a>
    </div>
  );
  if (slot === undefined) return <div className="app-header">{content}</div>;
  if (slot === null) return null;
  return createPortal(<div className="erp-price-tags pt-actions">{content}</div>, slot);
}
