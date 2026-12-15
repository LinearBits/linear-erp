import { Children, type ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import './overviewLinks.css';

export function OverviewLinks({
  label,
  children,
  compact = false,
  className,
}: {
  label: string;
  children: ReactNode;
  compact?: boolean;
  className?: string;
}) {
  const links = Children.toArray(children);
  if (!links.length)
    return (
      <p className={cn(chromeText.sm, 'p-3 text-ink3')}>
        No shortcuts are available for your role.
      </p>
    );
  return (
    <nav aria-label={label} className={className}>
      <ul className="erp-overview-links" data-compact={compact || undefined}>
        {Children.map(links, (child) => (
          <li>{child}</li>
        ))}
      </ul>
    </nav>
  );
}
