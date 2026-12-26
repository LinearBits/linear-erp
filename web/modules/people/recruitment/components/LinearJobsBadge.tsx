import { BriefcaseBusinessIcon } from 'lucide-react';
import { Chip } from '@linearbits/sdk/ui';

/**
 * Static provenance tag for an application mirrored from Linear Jobs.
 * Kept non-interactive so ERP recruitment views stay within ERP mode.
 */
export function LinearJobsBadge({ href: _href }: { readonly href?: string | null }) {
  return (
    <Chip tone="accent" icon={<BriefcaseBusinessIcon aria-hidden="true" className="size-3" />}>
      From Linear Jobs
    </Chip>
  );
}
