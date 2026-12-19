import type { LucideIcon } from 'lucide-react';
import { cn } from '@linearbits/sdk/ui';

export interface CrossfadeIconProps {
  readonly active: boolean;
  readonly activeIcon: LucideIcon;
  readonly inactiveIcon: LucideIcon;
  readonly size?: number | undefined;
  readonly className?: string | undefined;
}

/**
 * CrossfadeIcon — layered opacity/scale transition between two icons
 * (Copy↔Check, Play↔Pause, Eye↔EyeOff, Lock↔Unlock), reduced-motion-safe.
 *
 * Adapted from Supabase
 * `packages/ui/src/components/CrossfadeIcon/CrossfadeIcon.tsx` (Apache-2.0).
 */
export function CrossfadeIcon({
  active,
  activeIcon: ActiveIcon,
  inactiveIcon: InactiveIcon,
  size = 14,
  className,
}: CrossfadeIconProps) {
  const iconCls = (shown: boolean) =>
    cn(
      'absolute inset-0 m-auto transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none',
      shown ? 'scale-100 opacity-100' : 'scale-50 opacity-0',
    );

  return (
    <span
      aria-hidden="true"
      className={cn('relative inline-block shrink-0', className)}
      style={{ width: size, height: size }}
    >
      <ActiveIcon size={size} className={iconCls(active)} />
      <InactiveIcon size={size} className={iconCls(!active)} />
    </span>
  );
}
