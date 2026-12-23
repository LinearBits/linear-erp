import type { LucideIcon } from 'lucide-react';
import type { PublicCategoryKey } from './categories';
import type { PublicScreenKey } from './screens';

export interface PublicModuleDefinition {
  id: string;
  slug: string;
  pageName: string;
  label: string;
  icon: LucideIcon;
  category: PublicCategoryKey;
  tagline: string;
  description: string;
  /** Real screenshot shown on the app page. */
  screen: PublicScreenKey;
  relatedModuleIds: string[];
  highlights: string[];
  featured?: boolean;
  sections: Array<{
    title: string;
    description: string;
    bullets: string[];
  }>;
}

export interface PublicModuleCategoryGroup {
  key: PublicCategoryKey;
  label: string;
  blurb: string;
  modules: PublicModuleDefinition[];
}
