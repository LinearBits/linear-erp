import { describe, expect, it } from 'vitest';
import { TASK_TEMPLATES } from './taskTemplates';
import { companyTemplateIds, sharedTaskTemplates, taskTemplateFromRow } from './taskTemplateRows';

const OLD_ROW = {
  id: 'row-1',
  name: '👥 Team Meeting',
  category: 'meeting',
  title_template: '[Team] Meeting - [Topic]',
  description_template:
    '## Details\n\n**Date:** [TBD]\n**Place:** [Zoom/Office]\n\n## Prep\n\n- [ ] Read the notes\n- [x] Book the room\n\n## Links\n\n[Agenda](https://example.com)',
  default_priority: 'high',
  default_checklist: [],
  estimated_hours: '1.5',
  is_active: true,
};

describe('taskTemplateFromRow', () => {
  it('fills the bracketed blanks older rows were written with', () => {
    const template = taskTemplateFromRow(OLD_ROW);
    expect(template?.title).toBe('Team Meeting');
    expect(template?.payload.title).toBe('{{team}} Meeting - {{topic}}');
    expect(template?.variables?.map((variable) => variable.key)).toEqual(
      expect.arrayContaining(['team', 'topic', 'due_date', 'priority']),
    );
    expect(template?.payload.hours).toBe(1.5);
    expect(template?.variables?.find((item) => item.key === 'priority')?.defaultValue).toBe('high');
  });

  it('turns checkbox lines into steps and drops the heading they leave empty', () => {
    const { payload } = taskTemplateFromRow(OLD_ROW) ?? {};
    expect(payload?.checklist).toEqual(['Read the notes', 'Book the room']);
    expect(payload?.description).not.toContain('Prep');
    expect(payload?.description).toContain('[Agenda](https://example.com)');
  });

  it('keeps the stored checklist over the description', () => {
    const template = taskTemplateFromRow({
      ...OLD_ROW,
      default_checklist: ['Call [Client]', { title: 'Send the quote' }, 4, ''],
    });
    expect(template?.payload.checklist).toEqual(['Call {{client}}', 'Send the quote']);
  });

  it('leaves out a row without a name', () => {
    expect(taskTemplateFromRow({ id: 'x', name: '' })).toBeNull();
  });
});

describe('sharedTaskTemplates', () => {
  it('works without any row', () => {
    expect(sharedTaskTemplates([])).toBe(TASK_TEMPLATES);
  });

  it('lists a ready template once, whatever its row says', () => {
    const [first] = TASK_TEMPLATES;
    const templates = sharedTaskTemplates([{ ...OLD_ROW, id: first?.id }]);
    expect(templates).toHaveLength(TASK_TEMPLATES.length);
  });

  it('adds the company rows, without the retired and switched-off ones', () => {
    const templates = sharedTaskTemplates([
      OLD_ROW,
      { ...OLD_ROW, id: 'off', is_active: false },
      { id: 'ffd12fdc-5646-5bb4-8cbd-081b78f74b95', name: 'test', is_active: true },
    ]);
    expect(templates).toHaveLength(TASK_TEMPLATES.length + 1);
    expect([...companyTemplateIds(templates)]).toEqual(['row-1']);
  });
});
