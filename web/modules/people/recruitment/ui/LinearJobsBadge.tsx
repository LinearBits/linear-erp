import { BriefcaseBusiness } from 'lucide-react';
import { Chip, cn, focusRing } from '@linearbits/sdk/ui';
import { AppLink } from './AppLink';

/**
 * Marks an application mirrored from Linear Jobs. With `href` (a same-origin
 * `/jobs/` path) it opens the applicant there; without one it is a plain label,
 * for rows that are already links.
 */
export function LinearJobsBadge({ href }: { readonly href: string | null }) {
  const chip = (
    <Chip tone="accent" icon={<BriefcaseBusiness aria-hidden="true" className="size-3" />}>
      From Linear Jobs
    </Chip>
  );
  if (!href) return chip;
  return (
    <AppLink
      href={href}
      title="Open this applicant in Linear Jobs"
      className={cn(focusRing, 'inline-flex self-start rounded-full hover:opacity-80')}
    >
      {chip}
    </AppLink>
  );
}
