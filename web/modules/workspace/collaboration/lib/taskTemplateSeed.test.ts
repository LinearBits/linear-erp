import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { TASK_TEMPLATES } from './taskTemplates';
import { taskTemplateFromRow } from './taskTemplateRows';
import type { TaskTemplate } from './templatePayloads';

/**
 * The seeded rows are the ready templates, row for row. After a change to a
 * template, write the two files again with `vitest run <this file> -u`.
 */
const SEED_FILES = ['development', 'production'].map((profile) =>
  fileURLToPath(
    new URL(`../../../../../backend/db/seed/data/${profile}/task_templates.json`, import.meta.url),
  ),
);

const defaultPriority = (template: TaskTemplate) =>
  template.variables?.find((variable) => variable.key === 'priority')?.defaultValue ?? 'medium';

function seedRow(template: TaskTemplate) {
  return {
    id: template.id,
    tenant_id: null,
    company_id: null,
    name: template.title,
    raw_payload: {},
    created_at: '2025-11-16T19:00:05.133-06:00',
    updated_at: '2026-12-26T00:00:00.000Z',
    deleted_at: null,
    created_by_id: '971bbbde-ee6a-5918-8b41-1f93ee54fcc5',
    created_by: null,
    description: template.when ?? '',
    category: template.category,
    icon: null,
    title_template: template.payload.title,
    description_template: template.payload.description,
    default_priority: defaultPriority(template),
    default_status: 'todo',
    default_tags: [],
    default_checklist: template.payload.checklist,
    estimated_hours: template.payload.hours,
    is_active: true,
    usage_count: 0,
    version: 2,
    is_system: true,
    archived: false,
    archived_at: null,
    archived_by_id: null,
    archive_reason: null,
  };
}

const rows = TASK_TEMPLATES.map(seedRow);

describe('the seeded task templates', () => {
  it.each(SEED_FILES)('%s holds the ready templates', async (file) => {
    await expect(`${JSON.stringify(rows, null, 2)}\n`).toMatchFileSnapshot(file);
  });

  it('ship no test row, no empty checklist and no bracketed blank', () => {
    for (const row of rows) {
      expect(row.name.toLowerCase()).not.toBe('test');
      expect(row.default_checklist.length, row.name).toBeGreaterThanOrEqual(3);
      expect(`${row.title_template}\n${row.description_template}`, row.name).not.toMatch(
        /\[[A-Za-z]/,
      );
    }
  });

  it('read back as the same words', () => {
    for (const template of TASK_TEMPLATES) {
      const read = taskTemplateFromRow(seedRow(template));
      expect(read?.payload.title).toBe(template.payload.title);
      expect(read?.payload.description).toBe(template.payload.description.trim());
      expect(read?.payload.checklist).toEqual(template.payload.checklist);
      expect(read?.category).toBe(template.category);
    }
  });
});
