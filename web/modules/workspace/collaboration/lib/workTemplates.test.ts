import { describe, expect, it } from 'vitest';
import {
  renderTemplatePayload,
  templateProblems,
  templateVariables,
} from '@linearbits/shared/templates';
import { PROJECT_TEMPLATES } from './projectTemplates';
import { TASK_TEMPLATES } from './taskTemplates';
import { PROJECT_TEMPLATE_CATEGORIES, TASK_TEMPLATE_CATEGORIES } from './templateSpec';
import { FINISH_KEY, START_KEY } from './templatePayloads';

const TEMPLATE_MAX_CHARS = 24_000;
const ALL = [...TASK_TEMPLATES, ...PROJECT_TEMPLATES];
const strings = (value: unknown): string[] =>
  typeof value === 'string'
    ? [value]
    : Array.isArray(value)
      ? value.flatMap(strings)
      : typeof value === 'object' && value !== null
        ? Object.values(value).flatMap(strings)
        : [];
const count = (items: readonly string[]) => new Set(items.map((item) => item.toLowerCase())).size;

describe('the ready task and project templates', () => {
  it('cover the departments and the plans', () => {
    expect(TASK_TEMPLATES.length).toBeGreaterThanOrEqual(28);
    expect(PROJECT_TEMPLATES.length).toBeGreaterThanOrEqual(8);
    expect(new Set(TASK_TEMPLATES.map((item) => item.category))).toEqual(
      new Set(TASK_TEMPLATE_CATEGORIES.map((item) => item.id)),
    );
    expect(new Set(PROJECT_TEMPLATES.map((item) => item.category))).toEqual(
      new Set(PROJECT_TEMPLATE_CATEGORIES.map((item) => item.id)),
    );
  });

  it('have their own ids and names', () => {
    expect(count(ALL.map((item) => item.id))).toBe(ALL.length);
    expect(count(ALL.map((item) => item.title))).toBe(ALL.length);
  });

  it.each(ALL.map((item) => [item.title, item] as const))('%s reads and fills well', (_, item) => {
    expect(templateProblems(item)).toEqual([]);
    expect(item.when).toBeTruthy();

    const described = new Set((item.variables ?? []).map((variable) => variable.key));
    const used = templateVariables({ payload: item.payload, variables: [] }).map(
      (variable) => variable.key,
    );
    const known = new Set([...described, START_KEY, FINISH_KEY, 'company', 'sender']);
    expect(used.filter((key) => !known.has(key))).toEqual([]);
    expect([...described].filter((key) => !used.includes(key))).toEqual([]);

    const copy = strings([item.title, item.when, item.payload, item.variables]).join('\n');
    expect(copy).not.toMatch(/[—–]|\p{Extended_Pictographic}/u);
    expect(copy).not.toMatch(/\b(?:TBD|lorem|foo|test test)\b/i);

    for (const variable of item.variables ?? []) {
      const example = variable.example ?? '';
      expect(example.toLowerCase(), variable.key).not.toBe(variable.label.toLowerCase());
    }
  });

  it('render without a blank once every field is answered', () => {
    for (const item of ALL) {
      const values = Object.fromEntries(
        templateVariables({ payload: item.payload, variables: item.variables }).map((variable) => [
          variable.key,
          variable.type === 'date'
            ? '2026-10-05'
            : variable.type === 'time'
              ? '10:30'
              : (variable.options?.[0]?.value ?? '12'),
        ]),
      );
      const out = renderTemplatePayload(item.payload, values, { variables: item.variables ?? [] });
      expect(
        strings(out).filter((text) => /\[\[|\{\{/.test(text)),
        item.title,
      ).toEqual([]);
    }
  });

  it('name nothing after a blank that may stay empty, and fit in a saved copy', () => {
    for (const item of ALL) {
      const { payload } = item;
      const named =
        'tasks' in payload
          ? [payload.name, payload.tasks.map((task) => [task.title, task.checklist])]
          : [payload.title, payload.checklist];
      const blanks = templateVariables({ payload: named, variables: item.variables });
      expect(
        blanks.filter((variable) => variable.optional),
        item.title,
      ).toEqual([]);
      expect(JSON.stringify(item).length, item.title).toBeLessThan(TEMPLATE_MAX_CHARS - 1000);
    }
  });

  it('give every task something to tick and a sensible size', () => {
    for (const item of TASK_TEMPLATES) {
      expect(count(item.payload.checklist), item.title).toBe(item.payload.checklist.length);
      expect(item.payload.checklist.length, item.title).toBeGreaterThanOrEqual(3);
      expect(item.payload.hours, item.title).toBeGreaterThan(0);
    }
  });

  it('plan projects in order, ending on or after the finish they name', () => {
    for (const { title, payload } of PROJECT_TEMPLATES) {
      const days = payload.tasks.map((task) => task.day ?? -1);
      expect(payload.tasks.length, title).toBeGreaterThanOrEqual(8);
      expect(count(payload.tasks.map((task) => task.title)), title).toBe(payload.tasks.length);
      expect(days, title).toEqual([...days].sort((a, b) => a - b));
      expect(Math.min(...days), title).toBeGreaterThanOrEqual(0);
      if (payload.finish) expect(days, title).toContain(payload.finish.day);
    }
  });
});
