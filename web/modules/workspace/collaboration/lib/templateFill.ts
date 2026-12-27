import { templateVariables } from '@linearbits/shared/templates';
import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';
import { FINISH_KEY, START_KEY, tidyText } from './templatePayloads';

const GAP = /\[\[[^\][]+\]\]/;

/**
 * The template's blanks, with only the ones `must` prints as required. A blank
 * used just in the description can stay empty: {@link withoutGaps} drops its line.
 */
export function relaxVariables(
  template: Pick<TemplateDefinition, 'payload' | 'variables'>,
  must: unknown,
): readonly TemplateVariable[] {
  const needed = new Set(
    templateVariables({ payload: must, variables: template.variables })
      .filter((variable) => !variable.optional)
      .map((variable) => variable.key),
  );
  return templateVariables(template).map((variable) =>
    needed.has(variable.key) ? variable : { ...variable, optional: true },
  );
}

/** A description without the sentences and lines whose blank was left empty. */
export function withoutGaps(text: string): string {
  if (!GAP.test(text)) return tidyText(text);
  return tidyText(
    text
      .split('\n')
      .flatMap((line) => {
        if (!GAP.test(line)) return [line];
        const rest = line
          .split(/(?<=[.!?])\s+/)
          .filter((sentence) => !GAP.test(sentence))
          .join(' ');
        return rest ? [rest] : [];
      })
      .join('\n'),
  );
}

/** The fields to show: the plan's own dates have their inputs at the top. */
export const askedFor = (variables: readonly TemplateVariable[]): readonly TemplateVariable[] =>
  variables.filter((variable) => variable.key !== START_KEY && variable.key !== FINISH_KEY);

/** Answers to offer next time: only those a variable asks to keep. */
export function answersToKeep(
  variables: readonly TemplateVariable[],
  values: Readonly<Record<string, string>>,
): Readonly<Record<string, string>> {
  return Object.fromEntries(
    variables
      .filter((variable) => variable.remember)
      .map((variable) => [variable.key, values[variable.key] ?? '']),
  );
}
