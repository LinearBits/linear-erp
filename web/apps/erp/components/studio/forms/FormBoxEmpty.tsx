import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';

export interface FormBoxEmptyProps {
  readonly icon: ReactNode;
  readonly text: ReactNode;
  readonly className?: string | undefined;
}

/**
 * FormBoxEmpty — compact inline empty-state strip inside form panels and line
 * item tables (e.g., "No tax rules configured yet").
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/FormBoxEmpty.tsx`
 * (Apache-2.0).
 */
export function FormBoxEmpty({ icon, text, className }: FormBoxEmptyProps) {
  return (
    <div className={cn('flex items-center justify-center gap-2.5 px-4 py-4', className)}>
      <span
        aria-hidden="true"
        className="flex size-6 shrink-0 items-center justify-center rounded-full bg-surface-100 text-ink3"
      >
        {icon}
      </span>
      <p className={cn(chromeText.sm, 'text-ink2')}>{text}</p>
    </div>
  );
}
