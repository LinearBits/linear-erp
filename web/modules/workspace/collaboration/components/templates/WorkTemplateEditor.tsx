import type { TemplateDefinition } from '@linearbits/shared/templates';
import { TemplateEditorDialog } from '@linearbits/shared/templates/ui';
import { useToast } from '@linearbits/sdk/ui';
import { templateLibrary } from '@/lib/templates';
import { keptVariables, type TemplateCodec } from '../../lib/templateText';

export type TemplateSeed<TPayload> = Partial<TemplateDefinition<TPayload>>;

/** Write a task or project template as plain text: new, changed, or made from a record. */
export function WorkTemplateEditor<TPayload>({
  codec,
  seed,
  known,
  onClose,
}: {
  readonly codec: TemplateCodec<TPayload>;
  /** With an id it is a saved template being changed. */
  readonly seed: TemplateSeed<TPayload>;
  readonly known?: Readonly<Record<string, string>> | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const base = seed.payload ?? codec.blank.payload;
  const variables = seed.variables ?? codec.blank.variables;
  return (
    <TemplateEditorDialog
      open
      onClose={onClose}
      parts={codec.parts}
      categories={codec.categories}
      suggestedVariables={codec.suggested}
      known={known}
      initial={{
        ...(seed.id ? { id: seed.id } : {}),
        ...(seed.title ? { title: seed.title } : {}),
        description: seed.description,
        category: seed.category,
        variables,
        payload: codec.toText(base),
      }}
      heading={
        seed.id ? 'Edit template' : seed.payload ? 'Save as template' : `New ${codec.noun} template`
      }
      onSave={(result) => {
        const payload = codec.fromText(result.payload, base);
        const problem = codec.problem(payload);
        if (problem) throw new Error(problem);
        const saved = templateLibrary('erp', codec.surface).save<TPayload>({
          ...seed,
          title: result.title,
          category: result.category,
          payload,
          variables: keptVariables(payload, result.variables, variables),
        });
        toast.push(
          seed.id ? `Changed “${saved.title}”` : `Saved “${saved.title}” to your templates`,
          'success',
        );
      }}
    />
  );
}
