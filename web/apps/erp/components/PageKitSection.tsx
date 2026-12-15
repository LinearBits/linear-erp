/** Moved to `@linearbits/sdk/ui`; kept so ERP screens keep their import path. */
import '@erp/hooks/pageKitHost';
export {
  createSectionRegistry,
  sectionFoldValue,
  SectionRegistryProvider,
  useRegisteredSections,
  sectionPrefKey,
  sectionIdFrom,
  focusSectionHeading,
  PageSection as ErpSection,
  useExpandSection,
} from '@linearbits/sdk/ui';
export type {
  RegisteredSection,
  SectionRegistry,
  DataAttributes,
  PageSectionProps as ErpSectionProps,
} from '@linearbits/sdk/ui';
