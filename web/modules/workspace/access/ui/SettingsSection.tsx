import type { ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import { Skeleton } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';

/** A titled, foldable settings block: icon, a status chip beside the title, and a padded body. */
export function SettingsSection({
  title,
  icon,
  description,
  badge,
  children,
}: {
  readonly title: string;
  readonly icon: LucideIcon;
  readonly description?: ReactNode;
  readonly badge?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      icon={icon}
      description={description}
      actions={badge || undefined}
      padded
      landmark
      stack="tight"
    >
      {children}
    </ErpSection>
  );
}

/** The placeholder a settings block shows while its saved values load. */
export function SettingsSkeleton() {
  return (
    <div className="flex flex-col gap-2" role="status" aria-label="Loading saved settings">
      <Skeleton className="h-14 w-full" />
      <Skeleton className="h-8 w-40" />
    </div>
  );
}
