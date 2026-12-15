import type { ComponentPropsWithoutRef } from 'react';
import { Link } from 'react-router-dom';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { isErpOnlyHref } from './screens';

export function ErpScreenLink({
  href,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<'a'>, 'href' | 'onClick'> & { readonly href: string }) {
  if (isErpOnlyHref(href))
    return (
      <Link to={href} {...props}>
        {children}
      </Link>
    );
  return (
    <a
      href={href}
      {...props}
      onClick={(event) => {
        if (
          event.button !== 0 ||
          event.metaKey ||
          event.ctrlKey ||
          event.shiftKey ||
          event.altKey ||
          props.target === '_blank'
        )
          return;
        event.preventDefault();
        navigateToAppUrl(href);
      }}
    >
      {children}
    </a>
  );
}
