import { BUSINESS_PROJECT_TEMPLATES } from './projectTemplatesBusiness';
import { OPENING_PROJECT_TEMPLATES } from './projectTemplatesOpenings';
import type { ProjectTemplate } from './templatePayloads';

/** The ready project plans. Dates are days after the start, so they move with it. */
export const PROJECT_TEMPLATES: readonly ProjectTemplate[] = [
  ...OPENING_PROJECT_TEMPLATES,
  ...BUSINESS_PROJECT_TEMPLATES,
];
