import { describe, expect, it } from 'vitest';
import { PROJECT_TEMPLATES } from './projectTemplates';
import { TASK_TEMPLATES } from './taskTemplates';
import { readProjectPayload, readTaskPayload } from './templatePayloads';
import { keptVariables, planFromText, PROJECT_CODEC, TASK_CODEC } from './templateText';

describe('the template text', () => {
  it('comes back the same when nothing was changed', () => {
    for (const { title, payload } of TASK_TEMPLATES) {
      expect(TASK_CODEC.fromText(TASK_CODEC.toText(payload), payload), title).toEqual(payload);
    }
    for (const { title, payload } of PROJECT_TEMPLATES) {
      expect(PROJECT_CODEC.fromText(PROJECT_CODEC.toText(payload), payload), title).toEqual(
        payload,
      );
    }
  });

  it('survives being stored', () => {
    for (const { payload } of TASK_TEMPLATES) {
      expect(readTaskPayload(JSON.parse(JSON.stringify(payload)))).toEqual(payload);
    }
    for (const { payload } of PROJECT_TEMPLATES) {
      expect(readProjectPayload(JSON.parse(JSON.stringify(payload)))).toEqual(payload);
    }
    expect(readProjectPayload(null).tasks).toEqual([]);
    expect(readTaskPayload({ checklist: 'x' }).checklist).toEqual([]);
  });

  it('reads days, steps and tasks without a day', () => {
    expect(
      planFromText(
        'Day 1: Agree the goal\n- Write it\n* [ ] Name an owner\n\nday 5. Book it\nTell people',
      ),
    ).toEqual([
      expect.objectContaining({
        title: 'Agree the goal',
        day: 0,
        checklist: ['Write it', 'Name an owner'],
      }),
      expect.objectContaining({ title: 'Book it', day: 4, checklist: [] }),
      expect.objectContaining({ title: 'Tell people', day: null }),
    ]);
  });

  it('keeps hours and priority for a task that only moved', () => {
    const [task] = planFromText('Day 9: Paint', [
      {
        title: 'Paint',
        description: 'Two coats',
        checklist: [],
        day: 2,
        priority: 'high',
        hours: 6,
      },
    ]);
    expect(task).toMatchObject({ day: 8, description: 'Two coats', priority: 'high', hours: 6 });
  });

  it('moves the finish with its task', () => {
    const template = PROJECT_TEMPLATES.find((item) => item.payload.finish);
    const { payload } = template ?? {};
    if (!payload?.finish) throw new Error('A ready plan with a finish is expected.');
    const text = PROJECT_CODEC.toText(payload);
    const day = payload.finish.day;
    const moved = PROJECT_CODEC.fromText(
      { ...text, tasks: (text['tasks'] ?? '').replaceAll(`Day ${day + 1}:`, `Day ${day + 11}:`) },
      payload,
    );
    expect(moved.finish).toEqual({ ...payload.finish, day: day + 10 });
  });

  it('says why an empty template cannot be kept', () => {
    expect(TASK_CODEC.problem(TASK_CODEC.blank.payload)).toMatch(/Write the task/);
    expect(PROJECT_CODEC.problem(PROJECT_CODEC.blank.payload)).toMatch(/Name the project/);
    expect(PROJECT_CODEC.problem({ ...PROJECT_CODEC.blank.payload, name: 'Move' })).toMatch(
      /at least one task/,
    );
  });

  it('keeps the settings the text does not show and drops unused fields', () => {
    const kept = keptVariables(
      { ...TASK_CODEC.blank.payload, title: 'Call {{client}}' },
      [{ key: 'client', label: 'Client' }],
      [...(TASK_CODEC.blank.variables ?? []), { key: 'gone', label: 'Gone' }],
    );
    expect(kept.map((variable) => variable.key).sort()).toEqual(['client', 'due_date', 'priority']);
  });
});
