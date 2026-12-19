import type { ReactNode } from 'react';
import { cn } from '@linearbits/sdk/ui';

export interface FormSectionCollapseProps {
  readonly open: boolean;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

/**
 * FormSectionCollapse — smooth reduced-motion-safe CSS grid-row collapse
 * container for conditional form sections (zero JS height thrash).
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/FormSectionCollapse.tsx` (Apache-2.0).
 */
export function FormSectionCollapse({ open, className, children }: FormSectionCollapseProps) {
  return (
    <div
      aria-hidden={!open}
      className={cn(
        'grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none',
        open ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
        className,
      )}
    >
      <div className={cn('min-h-0', open ? 'overflow-visible' : 'overflow-hidden')}>
        {open ? children : null}
      </div>
    </div>
  );
}
