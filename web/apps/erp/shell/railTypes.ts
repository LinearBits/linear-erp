import type { LucideIcon } from 'lucide-react';

export interface TrackNavItem {
  readonly id: string;
  /** Letter pressed after `g` to open this item; unique within a product's rail. */
  readonly chord: string;
  readonly label: string;
  readonly href: string;
  readonly icon: LucideIcon;
  readonly hue: string;
  readonly exact?: boolean | undefined;
  readonly alias?: string | undefined;
  readonly aliases?: readonly string[] | undefined;
  readonly isActive?: ((pathname: string, search: string) => boolean) | undefined;
}
