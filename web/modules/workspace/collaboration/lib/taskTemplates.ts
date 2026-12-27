import type { TaskTemplate } from './templatePayloads';
import { OFFICE_TASK_TEMPLATES } from './taskTemplatesOffice';
import { OPERATIONS_TASK_TEMPLATES } from './taskTemplatesOperations';
import { TEAM_TASK_TEMPLATES } from './taskTemplatesTeam';

/**
 * The ready task templates. Their seeded rows in `erp.task_templates` carry the
 * same ids and words (`taskTemplateSeed.test.ts` compares them), so a company
 * whose database has older rows still gets these.
 */
export const TASK_TEMPLATES: readonly TaskTemplate[] = [
  ...TEAM_TASK_TEMPLATES,
  ...OFFICE_TASK_TEMPLATES,
  ...OPERATIONS_TASK_TEMPLATES,
];
