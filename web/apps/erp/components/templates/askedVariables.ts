import {
  parseTemplate,
  templateStrings,
  type TemplateNode,
  type TemplateVariable,
} from '@linearbits/shared/templates';

const OFF = new Set(['', 'false', 'no', 'off', '0']);

/**
 * The variables worth asking for with the answers given so far. One that only
 * shows inside `{{#if stage is "ends"}}` is left out until that is the answer,
 * so a template with several versions asks each question once it matters.
 */
export function askedVariables(
  payload: unknown,
  variables: readonly TemplateVariable[],
  values: Readonly<Record<string, string>>,
): readonly TemplateVariable[] {
  const types = new Map(variables.map((variable) => [variable.key, variable.type]));
  const asked = new Set<string>();
  const walk = (nodes: readonly TemplateNode[]) => {
    for (const node of nodes) {
      if (node.kind === 'variable') asked.add(node.key);
      if (node.kind !== 'if') continue;
      const { key, equals, negate } = node.condition;
      const value = (values[key] ?? '').trim().toLowerCase();
      asked.add(key);
      const holds =
        equals !== undefined
          ? value === equals.trim().toLowerCase()
          : types.get(key) === 'toggle'
            ? !OFF.has(value)
            : value !== '';
      walk(holds !== negate ? node.then : node.otherwise);
    }
  };
  for (const text of templateStrings(payload)) walk(parseTemplate(text).nodes);
  return variables.filter((variable) => asked.has(variable.key));
}
