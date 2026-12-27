import {
  plainTemplateValues,
  renderTemplatePayload,
  resolveTemplateValues,
  templateProblems,
  templateVariables,
  type TemplateDefinition,
  type TemplateVariable,
} from '@linearbits/shared/templates';

const SAMPLE: Readonly<Record<string, string>> = {
  date: '2027-01-12',
  money: '1200',
  number: '14',
  percent: '15',
  time: '09:00',
  toggle: 'true',
};

function sample(variable: TemplateVariable, pick: 'first' | 'last'): string {
  if (variable.type === 'choice')
    return variable.options?.at(pick === 'first' ? 0 : -1)?.value ?? '';
  return SAMPLE[variable.type ?? 'text'] ?? variable.placeholder ?? '';
}

/**
 * What is wrong with a pack of built-in templates, one sentence each; empty when
 * every template is ready. For the packs' own tests. `openBlanks`: a `[[blank]]`
 * nobody described is meant to be written in the editor.
 */
export function checkTemplatePack(
  templates: readonly TemplateDefinition[],
  { openBlanks = false }: { readonly openBlanks?: boolean } = {},
): string[] {
  const found: string[] = [];
  const ids = new Set<string>();
  const titles = new Set<string>();
  for (const template of templates) {
    const say = (what: string) => found.push(`${template.id}: ${what}`);
    if (ids.has(template.id)) say('the id is used twice');
    if (titles.has(template.title)) say('the title is used twice');
    ids.add(template.id);
    titles.add(template.title);
    if (!template.when && !template.description) say('says nothing about when to use it');
    if (JSON.stringify(template).includes('\u2014')) say('has an em dash');
    for (const problem of templateProblems(template.payload)) say(problem.message);

    const declared = new Set((template.variables ?? []).map((variable) => variable.key));
    const used = templateVariables(template).filter(
      (variable) => !openBlanks || declared.has(variable.key),
    );
    for (const variable of used) {
      if (!declared.has(variable.key)) say(`${variable.key} has no description`);
      const example =
        variable.placeholder ?? SAMPLE[variable.type ?? ''] ?? variable.options?.length;
      if (!example) say(`${variable.key} has no example`);
      // Used only in a condition, a choice counts as optional unless it says so itself.
      if (variable.type === 'choice' && variable.optional) say(`${variable.key} can be left empty`);
    }
    const keys = new Set(used.map((variable) => variable.key));
    for (const key of declared) if (!keys.has(key)) say(`${key} is described but not used`);

    for (const pick of ['first', 'last', 'required'] as const) {
      const asked = pick === 'required' ? used.filter((item) => !item.optional) : used;
      const typed = Object.fromEntries(
        asked.map((item) => [item.key, sample(item, pick === 'last' ? 'last' : 'first')]),
      );
      const values = plainTemplateValues(resolveTemplateValues({ variables: used, typed }));
      const out = JSON.stringify(
        renderTemplatePayload(template.payload, values, { variables: used }),
      );
      if (/\{\{/.test(out) || (!openBlanks && /\[\[/.test(out)))
        say(`leaves a blank (${pick} answers)`);
      if (/\\n\\n\\n/.test(out)) say(`leaves a gap of empty lines (${pick} answers)`);
    }
  }
  return found;
}
