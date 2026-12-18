import type { LucideIcon } from 'lucide-react';
import type { PublicCategoryKey } from '../categories';
import type { PublicScreenKey } from '../screens';

export type FeatureStage = 'ga' | 'beta' | 'planned';

export interface PublicFeatureSection {
  title: string;
  description: string;
  bullets?: string[];
}

export interface PublicFeatureDefinition {
  slug: string;
  title: string;
  summary: string;
  body: string;
  category: PublicCategoryKey;
  icon: LucideIcon;
  modules: string[];
  relatedSlugs?: string[];
  stage: FeatureStage;
  /** Real screenshot of the app this feature lives in. */
  screen?: PublicScreenKey;
  sections?: PublicFeatureSection[];
}
